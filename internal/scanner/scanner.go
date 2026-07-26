// Package scanner recursively walks a directory tree, resolving each
// folder's date/coordinates and each file's proposed date per the priority
// rules in docs/IMPLEMENTATION.md (docs/ARCHITECTURE.md "Scanner").
package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/coordinates"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
)

// FolderContext is everything resolved for one folder: its own date/GPS
// hint (own or inherited) and every supported file inside it.
type FolderContext struct {
	Path                 string
	FolderDate           *dateresolver.ResolvedDate
	FolderDateInherited  bool
	Coordinates          *coordinates.GPSCoordinate
	CoordinatesInherited bool
	Files                []FileEntry
	Warnings             []dateresolver.Warning
	// Stats is set whenever this folder has no date of its own (own or
	// inherited) but at least one file does (docs/IMPLEMENTATION.md
	// UC-11/UC-12) — the min/max/avg/cluster breakdown to show the user
	// before prompting, regardless of whether any file actually needed
	// the average fallback.
	Stats *dateresolver.FolderStats
	// Err is set when the folder itself couldn't be read (e.g. permission
	// denied); Files/Coordinates are unset in that case and the walk does
	// not recurse into it, but continues with siblings.
	Err error
}

// FileEntry is one supported file with its resolved proposed date.
type FileEntry struct {
	Path         string
	ExistingEXIF *exif.EXIFData
	FileNameDate *dateresolver.ResolvedDate
	ProposedDate *dateresolver.ResolvedDate // nil if no date could be resolved from any source
	Warnings     []dateresolver.Warning
}

type inheritedContext struct {
	FolderDate  *dateresolver.ResolvedDate
	Coordinates *coordinates.GPSCoordinate
}

// Scanner walks a directory tree and resolves dates/coordinates per file.
type Scanner struct {
	cfg      *config.Config
	patterns []dateresolver.CompiledPattern
	loc      *time.Location
	reader   *exif.Reader
	// folderFilter, when non-nil, restricts which folders are emitted on
	// Walk's output channel to those whose full path matches (partial
	// match, like date_patterns). The walk still recurses into every
	// subfolder regardless of match, so folder-date/coordinate inheritance
	// down to a matching folder keeps working even when its ancestors
	// don't match and are never shown to the caller.
	folderFilter *regexp.Regexp
}

func New(cfg *config.Config, patterns []dateresolver.CompiledPattern, loc *time.Location, reader *exif.Reader, folderFilter *regexp.Regexp) *Scanner {
	return &Scanner{cfg: cfg, patterns: patterns, loc: loc, reader: reader, folderFilter: folderFilter}
}

// Walk starts a background walk of root and streams one FolderContext per
// folder (depth-first, parent before children — required so inheritance
// can thread a resolved date/coordinate down to subfolders). The channel
// is closed when the walk completes.
func (s *Scanner) Walk(root string) (<-chan FolderContext, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}

	out := make(chan FolderContext)
	go func() {
		defer close(out)
		s.walkDir(root, inheritedContext{}, out)
	}()
	return out, nil
}

func (s *Scanner) walkDir(dirPath string, parent inheritedContext, out chan<- FolderContext) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if s.matchesFolderFilter(dirPath) {
			out <- FolderContext{Path: dirPath, Err: err}
		}
		return
	}

	folderName := filepath.Base(dirPath)
	folderDate, folderWarnings := dateresolver.ResolveFolderName(folderName, s.patterns, s.cfg, s.loc)

	folderDateInherited := false
	if folderDate == nil && s.cfg.Inheritance.FolderDate && parent.FolderDate != nil {
		inherited := *parent.FolderDate
		inherited.Source = dateresolver.SourceFolderInherited
		folderDate = &inherited
		folderDateInherited = true
	}

	coord, coordWarn, coordErr := coordinates.Load(dirPath)
	if coordErr != nil {
		folderWarnings = append(folderWarnings, dateresolver.Warning{Message: coordErr.Error()})
	}
	if coordWarn != nil {
		folderWarnings = append(folderWarnings, dateresolver.Warning{Message: coordWarn.Message})
	}
	coordInherited := false
	if coord == nil && s.cfg.Inheritance.Coordinates && parent.Coordinates != nil {
		c := *parent.Coordinates
		coord = &c
		coordInherited = true
	}

	var fileNames, subdirNames []string
	for _, e := range entries {
		if e.IsDir() {
			subdirNames = append(subdirNames, e.Name())
			continue
		}
		if s.isSupportedExtension(e.Name()) {
			fileNames = append(fileNames, e.Name())
		}
	}
	sort.Strings(fileNames)
	sort.Strings(subdirNames)

	files, stats := s.resolveFiles(dirPath, fileNames, folderDate, folderDateInherited)

	if s.matchesFolderFilter(dirPath) {
		out <- FolderContext{
			Path:                 dirPath,
			FolderDate:           folderDate,
			FolderDateInherited:  folderDateInherited,
			Coordinates:          coord,
			CoordinatesInherited: coordInherited,
			Files:                files,
			Warnings:             folderWarnings,
			Stats:                stats,
		}
	}

	newParent := inheritedContext{FolderDate: folderDate, Coordinates: coord}
	for _, name := range subdirNames {
		s.walkDir(filepath.Join(dirPath, name), newParent, out)
	}
}

// resolveFiles applies the documented priority to every file in one
// folder: EXIF > sibling match > filename (strong patterns) > folder
// name/inherited > neighbor interpolation > filename (year-only) >
// average (docs/IMPLEMENTATION.md "Date Resolution Priority"). It runs as
// several passes over the same file list rather than one switch per file,
// since sibling matching and neighbor interpolation both need to see
// other files' already-resolved dates.
func (s *Scanner) resolveFiles(dirPath string, fileNames []string, folderDate *dateresolver.ResolvedDate, folderDateInherited bool) ([]FileEntry, *dateresolver.FolderStats) {
	if len(fileNames) == 0 {
		return nil, nil
	}

	existing, err := s.reader.ReadFolder(dirPath)
	if err != nil {
		existing = map[string]exif.EXIFData{}
	}

	files := make([]FileEntry, len(fileNames))
	strongDates := make([]*dateresolver.ResolvedDate, len(fileNames))
	weakDates := make([]*dateresolver.ResolvedDate, len(fileNames))
	weakWarnings := make([][]dateresolver.Warning, len(fileNames))

	// Pass 1: own EXIF. Also precompute each file's own filename-derived
	// dates for later passes: the strong patterns/Unix timestamp, and the
	// held-back year-only fallback (tried last, in pass 6). FileNameDate
	// keeps its existing meaning — whatever a plain filename lookup would
	// produce — for cmd/pipeline.go's Override/[D]folder-date paths,
	// independent of this function's own pass ordering below.
	for i, name := range fileNames {
		entry := FileEntry{Path: filepath.Join(dirPath, name)}

		if data, ok := existing[name]; ok {
			d := data
			entry.ExistingEXIF = &d
		}

		strongDate, strongWarnings := dateresolver.ResolveFileNameStrong(name, s.patterns, s.cfg, s.loc)
		weakDate, weakWarn := dateresolver.ResolveFileNameYearOnly(name, s.patterns, s.cfg, s.loc)
		strongDates[i] = strongDate
		weakDates[i] = weakDate
		weakWarnings[i] = weakWarn
		entry.Warnings = append(entry.Warnings, strongWarnings...)

		if strongDate != nil {
			entry.FileNameDate = strongDate
		} else {
			entry.FileNameDate = weakDate
		}

		if entry.ExistingEXIF != nil && entry.ExistingEXIF.HasDate() {
			existingTime := *entry.ExistingEXIF.DateTimeOriginal
			entry.ProposedDate = &dateresolver.ResolvedDate{Time: existingTime, Source: dateresolver.SourceEXIF}
			if strongDate != nil && !sameCalendarDate(strongDate.Time, existingTime) {
				entry.Warnings = append(entry.Warnings, dateresolver.Warning{
					Kind:    dateresolver.WarnDateConflict,
					Message: fmt.Sprintf("file %s: filename date %s differs from existing EXIF date %s (EXIF kept)", name, strongDate.Time.Format("2006-01-02"), existingTime.Format("2006-01-02")),
				})
			}
		}

		files[i] = entry
	}

	// Pass 2: sibling match. Files sharing the same leading name prefix
	// (e.g. "IMG_2038" from both "IMG_2038.tif" and
	// "IMG_2038_bearbeitet-1.JPG") are almost always the same photo in a
	// different derivative/export/scan — reuse a sibling's own EXIF date
	// (the only signal resolved so far) rather than guess independently
	// from this file's own name.
	siblingGroups := make(map[string][]int)
	for i, name := range fileNames {
		if key := siblingBaseID(name); key != "" {
			siblingGroups[key] = append(siblingGroups[key], i)
		}
	}
	for _, group := range siblingGroups {
		if len(group) < 2 {
			continue
		}
		for _, i := range group {
			if files[i].ProposedDate != nil {
				continue
			}
			for _, j := range group {
				if j != i && files[j].ProposedDate != nil {
					files[i].ProposedDate = &dateresolver.ResolvedDate{Time: files[j].ProposedDate.Time, Source: dateresolver.SourceSibling}
					break
				}
			}
		}
	}

	// Pass 3: own strong filename pattern (or Unix timestamp), computed
	// back in pass 1.
	for i, name := range fileNames {
		if files[i].ProposedDate != nil {
			continue
		}
		strongDate := strongDates[i]
		if strongDate == nil {
			continue
		}
		files[i].ProposedDate = strongDate
		if folderDate != nil && !sameCalendarDate(strongDate.Time, folderDate.Time) {
			files[i].Warnings = append(files[i].Warnings, dateresolver.Warning{
				Kind: dateresolver.WarnDateConflict,
				Message: fmt.Sprintf("file %s date %s differs from folder date %s (%d days)",
					name, strongDate.Time.Format("2006-01-02"), folderDate.Time.Format("2006-01-02"), daysApart(strongDate.Time, folderDate.Time)),
			})
		}
	}

	// Pass 4: folder name/inherited.
	if folderDate != nil {
		src := dateresolver.SourceFolderName
		if folderDateInherited {
			src = dateresolver.SourceFolderInherited
		}
		for i := range fileNames {
			if files[i].ProposedDate != nil {
				continue
			}
			files[i].ProposedDate = &dateresolver.ResolvedDate{Time: folderDate.Time, Source: src, Approximated: folderDate.Approximated}
		}
	}

	// Pass 5: neighbor interpolation. Only ever applies when the folder
	// has no date of its own (pass 4 already filled every gap otherwise).
	// Requires a resolved date on BOTH sides — genuine interpolation
	// between two bracketing files, not a one-sided guess — since files
	// with unrelated naming schemes can otherwise sort next to each other
	// with no real temporal relationship (see UC-11: a plain "IMG_1502"
	// sorting after a dated file it has nothing to do with must still
	// fall through to the whole-folder average below, not clone that
	// file's date).
	before := make([]*dateresolver.ResolvedDate, len(fileNames))
	after := make([]*dateresolver.ResolvedDate, len(fileNames))
	var lastSeen *dateresolver.ResolvedDate
	for i := range fileNames {
		before[i] = lastSeen
		if files[i].ProposedDate != nil {
			lastSeen = files[i].ProposedDate
		}
	}
	lastSeen = nil
	for i := len(fileNames) - 1; i >= 0; i-- {
		after[i] = lastSeen
		if files[i].ProposedDate != nil {
			lastSeen = files[i].ProposedDate
		}
	}
	for i := range fileNames {
		if files[i].ProposedDate != nil {
			continue
		}
		b, a := before[i], after[i]
		if b == nil || a == nil {
			continue
		}
		mid := b.Time.Add(a.Time.Sub(b.Time) / 2)
		files[i].ProposedDate = &dateresolver.ResolvedDate{Time: mid, Source: dateresolver.SourceNeighbor, Approximated: true}
	}

	// Pass 6: weak filename fallback (year-only), computed back in pass 1.
	for i := range fileNames {
		if files[i].ProposedDate != nil {
			continue
		}
		if weakDates[i] == nil {
			continue
		}
		files[i].ProposedDate = weakDates[i]
		files[i].Warnings = append(files[i].Warnings, weakWarnings[i]...)
	}

	// Pass 7 (UC-11/UC-12): folder has no date of its own (own or
	// inherited) but at least one file does -> compute stats for display,
	// and give any still-undated files the average as their proposal.
	var stats *dateresolver.FolderStats
	if folderDate == nil {
		var dated []time.Time
		var undated []int
		for i, f := range files {
			if f.ProposedDate != nil {
				dated = append(dated, f.ProposedDate.Time)
			} else {
				undated = append(undated, i)
			}
		}
		if len(dated) > 0 {
			computed := dateresolver.ComputeFolderStats(dated, s.cfg.FolderStatsOffsetPercent)
			stats = &computed
			for _, idx := range undated {
				files[idx].ProposedDate = &dateresolver.ResolvedDate{Time: computed.Avg, Source: dateresolver.SourceAverage}
			}
		}
	}

	return files, stats
}

// siblingBaseIDPattern captures a filename's leading non-digit-then-digit
// run, e.g. "IMG_2038" out of "IMG_2038_bearbeitet-1.tif" — see
// siblingBaseID.
var siblingBaseIDPattern = regexp.MustCompile(`^\D*\d+`)

// siblingBaseID returns name's grouping key for sibling-date matching
// (see resolveFiles pass 2): its leading name prefix up to and including
// the first run of digits, ignoring everything after (suffixes like
// "_bearbeitet-1", and the extension). Returns "" for a name with no
// leading digit run — such names are never grouped.
func siblingBaseID(name string) string {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	return siblingBaseIDPattern.FindString(stem)
}

// matchesFolderFilter reports whether dirPath should be emitted to the
// caller: true when there's no filter configured, or the filter matches.
func (s *Scanner) matchesFolderFilter(dirPath string) bool {
	return s.folderFilter == nil || s.folderFilter.MatchString(dirPath)
}

func (s *Scanner) isSupportedExtension(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return false
	}
	for _, e := range s.cfg.SupportedExtensions.Images {
		if strings.ToLower(e) == ext {
			return true
		}
	}
	for _, e := range s.cfg.SupportedExtensions.Video {
		if strings.ToLower(e) == ext {
			return true
		}
	}
	return false
}

func sameCalendarDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func daysApart(a, b time.Time) int {
	d := int(b.Sub(a).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}
