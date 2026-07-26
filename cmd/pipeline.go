package cmd

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/logging"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/scanner"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/ui"
)

// errQuit signals the user chose [Q]uit; run() treats it as a clean stop,
// not a failure.
var errQuit = errors.New("user requested quit")

// errSkipFolder signals the user chose [X]Skip folder at any prompt: stop
// processing the current folder (remaining batches/files), but continue
// the walk with the next folder.
var errSkipFolder = errors.New("user requested skip folder")

type fileAction int

const (
	actSkip fileAction = iota
	actSet
	actOverride
)

// pipeline turns a stream of scanner.FolderContext into exiftool writes
// (or dry-run previews) and log entries, either automatically
// (non-interactive) or by driving the ui package's prompts.
type pipeline struct {
	cfg            *config.Config
	writer         *exif.Writer
	logger         *slog.Logger
	ui             *ui.UI
	loc            *time.Location
	dryRun         bool
	nonInteractive bool
	safeAutoMode   bool
	// gpsHandledThisFolder is set by applySafeAutoMode when it has already
	// written GPS coordinates (or previewed them, in dry-run) to every
	// file in the current folder, so writeResolvedDate/writeCoordinatesOnly
	// don't redundantly write them again as the rest of processFolder
	// processes the same files afterward. Reset at the start of each
	// processFolder call.
	gpsHandledThisFolder bool
}

func newPipeline(cfg *config.Config, writer *exif.Writer, logger *slog.Logger, uiIO *ui.UI, loc *time.Location, dryRun, nonInteractive, safeAutoMode bool) *pipeline {
	return &pipeline{cfg: cfg, writer: writer, logger: logger, ui: uiIO, loc: loc, dryRun: dryRun, nonInteractive: nonInteractive, safeAutoMode: safeAutoMode}
}

func (p *pipeline) run(folders <-chan scanner.FolderContext) error {
	for fc := range folders {
		if err := p.processFolder(fc); err != nil {
			return err
		}
	}
	return nil
}

func (p *pipeline) processFolder(fc scanner.FolderContext) error {
	if fc.Err != nil {
		p.logger.Error("folder_read_error", "folder", fc.Path, "error", fc.Err.Error())
		return nil
	}
	if len(fc.Files) == 0 {
		p.logger.Debug("empty_folder", "folder", fc.Path)
		return nil
	}

	p.gpsHandledThisFolder = false
	if p.safeAutoMode {
		fc = p.applySafeAutoMode(fc)
	}

	if p.cfg.SkipCompleteExifFolders && allFilesHaveExifDate(fc.Files) {
		drift, driftOK := folderDateDriftDays(fc)
		withinTolerance := !driftOK || drift <= p.cfg.DateDriftToleranceDays
		pendingCoords := folderHasPendingCoordinates(p.cfg, fc) && !p.gpsHandledThisFolder

		if withinTolerance && !pendingCoords {
			p.logger.Info("folder_already_tagged", "folder", fc.Path, "file_count", len(fc.Files))
			p.ui.Printf("Folder: %s - skipped (all %d files already have a date-taken)\n", fc.Path, len(fc.Files))
			return nil
		}

		// Something still needs attention despite every file already
		// having a date-taken — don't silently bypass the folder. Warn,
		// then fall through to normal processing below (interactive
		// prompts, or the non-interactive apply path) instead of
		// returning.
		if !withinTolerance {
			msg := folderDateDriftMessage(fc, drift, p.cfg.DateDriftToleranceDays)
			p.logger.Warn(logging.EventFolderDateOutOfRange, "folder", fc.Path, "warning", msg)
			p.ui.Printf("Folder: %s - NOT auto-skipped despite every file already having a date-taken: %s\n", fc.Path, msg)
		}
		if pendingCoords {
			p.logger.Warn(logging.EventFolderPendingCoordinates, "folder", fc.Path)
			p.ui.Printf("Folder: %s - NOT auto-skipped: has a coordinate-hint.yaml that may still need writing\n", fc.Path)
		}
	}

	for _, w := range fc.Warnings {
		p.logger.Warn(warningEvent(w.Kind), "folder", fc.Path, "warning", w.Message)
	}
	for _, f := range fc.Files {
		for _, w := range f.Warnings {
			p.logger.Warn(warningEvent(w.Kind), "file", filepath.Base(f.Path), "folder", fc.Path, "warning", w.Message)
		}
	}

	if fc.Stats != nil {
		p.logger.Info(logging.EventFolderStatistics, "folder", fc.Path,
			"min", fc.Stats.Min.Format("2006-01-02"), "max", fc.Stats.Max.Format("2006-01-02"),
			"span_days", fc.Stats.SpanDays, "offset_days", fc.Stats.OffsetDays,
			"avg", fc.Stats.Avg.Format("2006-01-02"))
	}

	if p.nonInteractive {
		return p.applyBatch(fc, fc.Files, false)
	}

	err := p.runInteractive(fc)
	if err == errSkipFolder {
		p.logger.Info("folder_skipped", "folder", fc.Path, "reason", "user skipped remainder of folder")
		return nil
	}
	return err
}

// applySafeAutoMode runs once per folder, before any prompt/apply flow —
// hence "auto": it needs no user interaction. It automatically writes GPS
// coordinates to every file (regardless of date status) and, for files
// with no existing EXIF, the folder's own date — but only when that date
// is a genuine, non-guessed, day-precision date (DayPrecision &&
// !Approximated; e.g. a folder named "2019-03-01 Lakeside", never a
// year-only or year-month folder name like "1981_11"). It always uses the
// folder's own date specifically, not whatever a file's own name or a
// sibling might suggest — --safe-auto-mode is deliberately blunt: nothing
// beyond these two rules is auto-applied. Files that already have EXIF
// only ever get their GPS tags touched here; anything this doesn't handle
// (any file when the folder has no full date) falls through to the
// normal interactive/non-interactive flow unchanged, with
// p.gpsHandledThisFolder preventing that flow from redundantly
// re-writing GPS this function already applied.
func (p *pipeline) applySafeAutoMode(fc scanner.FolderContext) scanner.FolderContext {
	hasCoords := folderHasPendingCoordinates(p.cfg, fc)
	folderDate := fc.FolderDate
	fullFolderDate := folderDate != nil && folderDate.DayPrecision && !folderDate.Approximated

	if !hasCoords && !fullFolderDate {
		return fc
	}

	resolvedFolderDate := folderDateAsResolved(fc)
	gpsCount, dateCount := 0, 0

	for i, f := range fc.Files {
		hasExif := f.ExistingEXIF != nil && f.ExistingEXIF.HasDate()

		if fullFolderDate && !hasExif {
			if err := p.writeResolvedDate(fc, f, resolvedFolderDate, false); err == nil {
				dateCount++
				if hasCoords {
					gpsCount++
				}
				t := resolvedFolderDate.Time
				fc.Files[i].ExistingEXIF = &exif.EXIFData{DateTimeOriginal: &t}
				fc.Files[i].ProposedDate = &dateresolver.ResolvedDate{Time: t, Source: dateresolver.SourceEXIF}
			}
			continue
		}

		if hasCoords {
			if err := p.writeCoordinatesOnly(fc, f); err == nil {
				gpsCount++
			}
		}
	}

	if hasCoords {
		p.gpsHandledThisFolder = true
	}

	if gpsCount > 0 || dateCount > 0 {
		suffix := ""
		if p.dryRun {
			suffix = " (dry run)"
		}
		p.ui.Printf("Folder: %s - safe-auto-mode: set date on %d file(s), wrote GPS to %d file(s)%s\n", fc.Path, dateCount, gpsCount, suffix)
	}

	return fc
}

func (p *pipeline) runInteractive(fc scanner.FolderContext) error {
	p.ui.Printf("%s\n", ui.FormatFolderHeader(fc))
	if statsText := ui.FormatFolderStats(fc); statsText != "" {
		p.ui.Printf("%s\n", statsText)
	}

	batchSize := p.cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 10
	}

	gpsWillWrite := folderHasPendingCoordinates(p.cfg, fc) && !p.gpsHandledThisFolder
	for start := 0; start < len(fc.Files); start += batchSize {
		end := min(start+batchSize, len(fc.Files))
		batch := fc.Files[start:end]

		p.ui.Printf("%s\n", ui.FormatBatchTable(batch, start, gpsWillWrite))

		action, err := p.ui.PromptBatchAction()
		if err != nil {
			return err
		}

		switch action {
		case ui.ActionAcceptBatch:
			if err := p.applyBatch(fc, batch, false); err != nil {
				return err
			}
		case ui.ActionSkipBatch:
			for _, f := range batch {
				p.logger.Info(logging.EventExifSkipped, "file", filepath.Base(f.Path), "folder", fc.Path, "reason", "user skip batch")
			}
		case ui.ActionOverrideBatch:
			if err := p.applyBatch(fc, batch, true); err != nil {
				return err
			}
		case ui.ActionFolderDateBatch:
			if err := p.applyFolderDateBatch(fc, batch); err != nil {
				return err
			}
		case ui.ActionFileByFile:
			if err := p.runFileByFile(fc, batch, start); err != nil {
				return err
			}
		case ui.ActionSkipFolder:
			return errSkipFolder
		case ui.ActionQuit:
			return errQuit
		}
	}
	return nil
}

func (p *pipeline) runFileByFile(fc scanner.FolderContext, batch []scanner.FileEntry, startIndex int) error {
	for i, f := range batch {
		p.ui.Printf("%s", ui.FormatFilePrompt(startIndex+i+1, len(fc.Files), f))
		if err := p.promptOneFile(fc, f); err != nil {
			return err
		}
	}
	return nil
}

// promptOneFile prompts for a single file until a terminal decision is
// made. [D]folder date re-prompts the SAME file in place (rather than
// falling through to the next one) when the folder has no date to use.
func (p *pipeline) promptOneFile(fc scanner.FolderContext, f scanner.FileEntry) error {
	folderDate := folderDateAsResolved(fc)

	for {
		if f.ExistingEXIF != nil && f.ExistingEXIF.HasDate() {
			decision, err := p.ui.PromptExistingFileDecision()
			if err != nil {
				return err
			}
			switch decision {
			case ui.ExistingKeep:
				return p.applyFile(fc, f, actSkip)
			case ui.ExistingOverride:
				return p.applyFile(fc, f, actOverride)
			case ui.ExistingUseFolderDate:
				if folderDate == nil {
					p.ui.Printf("No folder date available for this folder.\n")
					continue
				}
				return p.writeResolvedDate(fc, f, folderDate, true)
			case ui.ExistingEdit:
				return p.manualEdit(fc, f)
			case ui.ExistingSkipFolder:
				return errSkipFolder
			case ui.ExistingQuit:
				return errQuit
			}
			continue
		}

		decision, err := p.ui.PromptFileDecision()
		if err != nil {
			return err
		}
		switch decision {
		case ui.FileYes:
			return p.applyFile(fc, f, actSet)
		case ui.FileNo:
			return p.applyFile(fc, f, actSkip)
		case ui.FileUseFolderDate:
			if folderDate == nil {
				p.ui.Printf("No folder date available for this folder.\n")
				continue
			}
			return p.writeResolvedDate(fc, f, folderDate, false)
		case ui.FileEdit:
			return p.manualEdit(fc, f)
		case ui.FileSkipFolder:
			return errSkipFolder
		case ui.FileQuit:
			return errQuit
		}
	}
}

func (p *pipeline) manualEdit(fc scanner.FolderContext, f scanner.FileEntry) error {
	t, err := p.ui.PromptManualDate(p.loc)
	if err != nil {
		return err
	}
	manual := &dateresolver.ResolvedDate{Time: t, Source: dateresolver.SourceManual}
	return p.writeResolvedDate(fc, f, manual, true)
}

// allFilesHaveExifDate reports whether every file already has an existing
// DateTimeOriginal — used by SkipCompleteExifFolders to bypass a folder
// entirely when there's nothing left to do in it.
func allFilesHaveExifDate(files []scanner.FileEntry) bool {
	for _, f := range files {
		if f.ExistingEXIF == nil || !f.ExistingEXIF.HasDate() {
			return false
		}
	}
	return true
}

// folderDateDriftDays computes how many days a folder's own resolved date
// (own or inherited) falls outside the range of its files' existing EXIF
// dates — 0 when it falls within that range (inclusive). ok is false when
// there's no folder date or no file has an existing EXIF date, meaning
// there's nothing to compare (callers should treat that as "within
// tolerance", since there's no evidence of a mismatch).
//
// Comparison is by calendar date, not exact instant: a folder date
// resolved from its name is always midnight, but real EXIF timestamps
// carry an actual time-of-day — a photo taken later that same day must
// still count as day-zero drift, not be flagged just because its clock
// time is after 00:00.
func folderDateDriftDays(fc scanner.FolderContext) (days int, ok bool) {
	if fc.FolderDate == nil {
		return 0, false
	}

	var min, max time.Time
	found := false
	for _, f := range fc.Files {
		if f.ExistingEXIF == nil || f.ExistingEXIF.DateTimeOriginal == nil {
			continue
		}
		t := *f.ExistingEXIF.DateTimeOriginal
		if !found || t.Before(min) {
			min = t
		}
		if !found || t.After(max) {
			max = t
		}
		found = true
	}
	if !found {
		return 0, false
	}

	folderDay := truncateToDate(fc.FolderDate.Time)
	minDay := truncateToDate(min)
	maxDay := truncateToDate(max)

	switch {
	case folderDay.Before(minDay):
		return int(minDay.Sub(folderDay).Hours() / 24), true
	case folderDay.After(maxDay):
		return int(folderDay.Sub(maxDay).Hours() / 24), true
	default:
		return 0, true
	}
}

// folderDateDriftMessage builds the WARNING text for a folder whose own
// resolved date drifts more than toleranceDays from its files' existing
// EXIF dates — printed when SkipCompleteExifFolders refuses to bypass the
// folder despite every file already having a date-taken, so the user
// notices and can look into it. Ends with a ready-to-use --folder-filter
// value scoped to exactly this folder, for a rerun that takes a closer
// look in isolation.
func folderDateDriftMessage(fc scanner.FolderContext, driftDays, toleranceDays int) string {
	filterValue := "^" + regexp.QuoteMeta(fc.Path) + "$"
	return fmt.Sprintf(
		"folder date %s differs from its files' existing EXIF dates by %d day(s) (tolerance: %d) — rerun scoped to just this folder with: --folder-filter \"%s\"",
		fc.FolderDate.Time.Format("2006-01-02"), driftDays, toleranceDays, filterValue,
	)
}

// folderHasPendingCoordinates reports whether fc has a resolved
// coordinate (own or inherited coordinate-hint.yaml) that write_mode says
// should be written — equivalently, whether this run will write GPS to
// every file in the folder regardless of each file's date decision. Used
// both to veto SkipCompleteExifFolders (must not bypass such a folder
// just because every file already has a date — the EXIF reader doesn't
// currently read back existing GPS tags, so there's no cheap way to tell
// whether the coordinate has already reached every file) and to drive the
// batch table's GPS column.
func folderHasPendingCoordinates(cfg *config.Config, fc scanner.FolderContext) bool {
	if fc.Coordinates == nil {
		return false
	}
	return cfg.WriteMode == config.WriteModeCoordinates || cfg.WriteMode == config.WriteModeBoth
}

func truncateToDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// applyBatch applies the "Accept all" (overrideAll=false) or "Override
// all" (overrideAll=true) batch action to every file: files whose
// proposed date already came from EXIF are skipped unless overriding.
func (p *pipeline) applyBatch(fc scanner.FolderContext, files []scanner.FileEntry, overrideAll bool) error {
	for _, f := range files {
		action := actSet
		switch {
		case f.ProposedDate == nil:
			action = actSkip
		case f.ProposedDate.Source == dateresolver.SourceEXIF:
			if overrideAll {
				action = actOverride
			} else {
				action = actSkip
			}
		}
		if err := p.applyFile(fc, f, action); err != nil {
			return err
		}
	}
	return nil
}

func (p *pipeline) applyFile(fc scanner.FolderContext, f scanner.FileEntry, action fileAction) error {
	name := filepath.Base(f.Path)
	switch action {
	case actSkip:
		if f.ProposedDate == nil {
			p.logger.Debug(logging.EventNoDateFound, "file", name, "folder", fc.Path)
		} else {
			p.logger.Info(logging.EventExifSkipped, "file", name, "folder", fc.Path, "source", f.ProposedDate.Source.String())
		}
		return p.writeCoordinatesOnly(fc, f)

	case actSet:
		if f.ProposedDate == nil {
			p.logger.Debug(logging.EventNoDateFound, "file", name, "folder", fc.Path)
			return p.writeCoordinatesOnly(fc, f)
		}
		return p.writeResolvedDate(fc, f, f.ProposedDate, false)

	case actOverride:
		alt := alternativeDate(fc, f)
		if alt == nil {
			p.logger.Info(logging.EventExifSkipped, "file", name, "folder", fc.Path, "reason", "no alternative date to override with")
			return p.writeCoordinatesOnly(fc, f)
		}
		return p.writeResolvedDate(fc, f, alt, true)
	}
	return nil
}

// writeCoordinatesOnly writes just the folder's resolved GPS coordinates
// to f, touching no date tag at all — used whenever a file's date is
// being left alone (actSkip, actSet/actOverride with nothing to write)
// but the folder still has a coordinate-hint.yaml (own or inherited) that
// needs to reach it. Without this, GPS coordinates were only ever written
// alongside a date write, so any file that already had a DateTimeOriginal
// — the common case for real photos — never got its coordinates written
// at all, even with write_mode: coordinates or both. A no-op when there's
// no coordinate to write or write_mode excludes coordinates.
func (p *pipeline) writeCoordinatesOnly(fc scanner.FolderContext, f scanner.FileEntry) error {
	if fc.Coordinates == nil || p.gpsHandledThisFolder {
		return nil
	}
	if p.cfg.WriteMode != config.WriteModeCoordinates && p.cfg.WriteMode != config.WriteModeBoth {
		return nil
	}

	name := filepath.Base(f.Path)
	lat, lon := fc.Coordinates.Latitude, fc.Coordinates.Longitude
	tags := exif.TagSet{GPSLatitude: &lat, GPSLongitude: &lon}

	if p.dryRun {
		p.logger.Info(logging.EventDryRunPreview, "file", name, "folder", fc.Path, "gps_lat", lat, "gps_lon", lon, "dry_run", true)
		return nil
	}

	if err := p.writer.Apply(f.Path, tags, p.cfg.PersistMode, p.cfg.WriteMode, false); err != nil {
		p.logger.Error(logging.EventExifError, "file", name, "folder", fc.Path, "error", err.Error())
		return nil
	}

	p.logger.Info(logging.EventCoordinatesWritten, "file", name, "folder", fc.Path, "gps_lat", lat, "gps_lon", lon, "dry_run", false)

	if p.cfg.PersistMode == config.PersistModeSidecar || p.cfg.PersistMode == config.PersistModeBoth {
		p.logger.Info(logging.EventSidecarWritten, "file", name, "folder", fc.Path, "sidecar_file", filepath.Base(exif.SidecarPath(f.Path)))
	}

	return nil
}

// applyFolderDateBatch writes the folder's own resolved date to every file
// in the batch — the batch-level equivalent of [D]folder date in the
// file-by-file menu, for switching an entire batch from "filename date" to
// "folder date" in one keystroke instead of going file-by-file. Applies
// regardless of each file's current ProposedDate source, including files
// that already have EXIF (logged as an override in that case). Skips
// entirely, with a message, if the folder has no resolved date to use.
func (p *pipeline) applyFolderDateBatch(fc scanner.FolderContext, files []scanner.FileEntry) error {
	folderDate := folderDateAsResolved(fc)
	if folderDate == nil {
		p.ui.Printf("No folder date available for this folder.\n")
		return nil
	}
	for _, f := range files {
		hadExif := f.ExistingEXIF != nil && f.ExistingEXIF.HasDate()
		if err := p.writeResolvedDate(fc, f, folderDate, hadExif); err != nil {
			return err
		}
	}
	return nil
}

// alternativeDate is what "Override batch" writes for a file whose
// ProposedDate already came from its own existing EXIF: the filename date
// if one was found, else the folder's date. For a shortcut that always
// uses the folder's date specifically regardless of the filename, see
// folderDateAsResolved (used by [D]folder date).
func alternativeDate(fc scanner.FolderContext, f scanner.FileEntry) *dateresolver.ResolvedDate {
	if f.FileNameDate != nil {
		return f.FileNameDate
	}
	return folderDateAsResolved(fc)
}

// folderDateAsResolved returns the folder's own resolved date (own or
// inherited) as a ResolvedDate, or nil if the folder has none.
func folderDateAsResolved(fc scanner.FolderContext) *dateresolver.ResolvedDate {
	if fc.FolderDate == nil {
		return nil
	}
	src := dateresolver.SourceFolderName
	if fc.FolderDateInherited {
		src = dateresolver.SourceFolderInherited
	}
	return &dateresolver.ResolvedDate{Time: fc.FolderDate.Time, Source: src, Approximated: fc.FolderDate.Approximated}
}

func (p *pipeline) writeResolvedDate(fc scanner.FolderContext, f scanner.FileEntry, date *dateresolver.ResolvedDate, isOverride bool) error {
	name := filepath.Base(f.Path)

	tags := exif.TagSet{DateTimeOriginal: &date.Time, CreateDate: &date.Time, ModifyDate: &date.Time}
	if fc.Coordinates != nil && !p.gpsHandledThisFolder {
		lat, lon := fc.Coordinates.Latitude, fc.Coordinates.Longitude
		tags.GPSLatitude = &lat
		tags.GPSLongitude = &lon
	}

	if p.dryRun {
		p.logger.Info(logging.EventDryRunPreview, "file", name, "folder", fc.Path, "source", date.Source.String(),
			"proposed_date", date.Time.Format(time.RFC3339), "dry_run", true)
		return nil
	}

	if err := p.writer.Apply(f.Path, tags, p.cfg.PersistMode, p.cfg.WriteMode, false); err != nil {
		p.logger.Error(logging.EventExifError, "file", name, "folder", fc.Path, "error", err.Error())
		return nil
	}

	event := logging.EventExifWritten
	if isOverride {
		event = logging.EventExifOverride
	}
	p.logger.Info(event, "file", name, "folder", fc.Path, "source", date.Source.String(),
		"proposed_date", date.Time.Format(time.RFC3339), "dry_run", false)

	if p.cfg.PersistMode == config.PersistModeSidecar || p.cfg.PersistMode == config.PersistModeBoth {
		p.logger.Info(logging.EventSidecarWritten, "file", name, "folder", fc.Path, "sidecar_file", filepath.Base(exif.SidecarPath(f.Path)))
	}

	return nil
}

func warningEvent(k dateresolver.WarningKind) string {
	switch k {
	case dateresolver.WarnAmbiguousDate:
		return "ambiguous_date"
	case dateresolver.WarnTwoDigitYearApproximated:
		return logging.EventYearApproximated
	case dateresolver.WarnYearOnly:
		return logging.EventYearOnly
	case dateresolver.WarnDateConflict:
		return logging.EventDateConflict
	default:
		return "warning"
	}
}
