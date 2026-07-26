package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/coordinates"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/logging"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/scanner"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/ui"
)

type fakeRunner struct {
	calls [][]string
}

func (f *fakeRunner) Run(args []string) ([]byte, error) {
	f.calls = append(f.calls, args)
	return []byte("[]"), nil
}

func testPipeline(t *testing.T, mutate func(*config.Config)) (*pipeline, *fakeRunner, *bytes.Buffer) {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(cfg)
	}
	fr := &fakeRunner{}
	writer := exif.NewWriter(fr)
	var logBuf bytes.Buffer
	logger := logging.NewWithWriter(&logBuf, "debug")
	loc, _ := time.LoadLocation(cfg.Timezone)
	uiIO := ui.New(bytes.NewReader(nil), &bytes.Buffer{})
	p := newPipeline(cfg, writer, logger, uiIO, loc, false, true, false)
	return p, fr, &logBuf
}

func fileWithProposed(path string, src dateresolver.DateSource, t time.Time) scanner.FileEntry {
	return scanner.FileEntry{
		Path:         path,
		ProposedDate: &dateresolver.ResolvedDate{Time: t, Source: src},
	}
}

func TestApplyBatch_SkipsExistingEXIFByDefault(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := fileWithProposed("photo.jpg", dateresolver.SourceEXIF, dt)

	if err := p.applyBatch(scanner.FolderContext{Path: "folder"}, []scanner.FileEntry{f}, false); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifSkipped)) {
		t.Errorf("expected exif_skipped log entry, got: %s", logBuf.String())
	}
}

func TestApplyBatch_SkippedFileStillGetsPendingCoordinates(t *testing.T) {
	// Regression: a file that already has an EXIF date-taken previously
	// got action=skip, which returned before ever writing anything —
	// meaning a folder's coordinate-hint.yaml never reached any file that
	// already had a date, which is the common case for real photos.
	p, fr, logBuf := testPipeline(t, nil)
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := fileWithProposed("photo.jpg", dateresolver.SourceEXIF, dt)
	fc := scanner.FolderContext{Path: "folder", Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321}}

	if err := p.applyBatch(fc, []scanner.FileEntry{f}, false); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call (coordinates only), got %d", len(fr.calls))
	}
	for _, a := range fr.calls[0] {
		if strings.HasPrefix(a, "-DateTimeOriginal=") {
			t.Errorf("expected no date tag to be touched, got args: %v", fr.calls[0])
		}
	}
	foundLat, foundLon := false, false
	for _, a := range fr.calls[0] {
		if a == "-GPSLatitude=12.345600" {
			foundLat = true
		}
		if a == "-GPSLongitude=65.432100" {
			foundLon = true
		}
	}
	if !foundLat || !foundLon {
		t.Errorf("expected GPS tags to be written, got args: %v", fr.calls[0])
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventCoordinatesWritten)) {
		t.Errorf("expected %s log entry, got: %s", logging.EventCoordinatesWritten, logBuf.String())
	}
}

func TestApplyBatch_SkippedFileNoCoordinatesWriteWhenWriteModeIsDate(t *testing.T) {
	p, fr, _ := testPipeline(t, func(c *config.Config) { c.WriteMode = config.WriteModeDate })
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := fileWithProposed("photo.jpg", dateresolver.SourceEXIF, dt)
	fc := scanner.FolderContext{Path: "folder", Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321}}

	if err := p.applyBatch(fc, []scanner.FileEntry{f}, false); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when write_mode is date-only, got %d", len(fr.calls))
	}
}

func TestApplyBatch_SkippedFileNoCoordinatesWriteWhenNoneResolved(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := fileWithProposed("photo.jpg", dateresolver.SourceEXIF, dt)

	if err := p.applyBatch(scanner.FolderContext{Path: "folder"}, []scanner.FileEntry{f}, false); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when the folder has no resolved coordinates, got %d", len(fr.calls))
	}
}

func TestWriteCoordinatesOnly_DryRunSkipsWriter(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.dryRun = true
	fc := scanner.FolderContext{Path: "folder", Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321}}
	f := scanner.FileEntry{Path: "photo.jpg"}

	if err := p.writeCoordinatesOnly(fc, f); err != nil {
		t.Fatalf("writeCoordinatesOnly() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls in dry-run, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventDryRunPreview)) {
		t.Errorf("expected a dry-run preview log entry, got: %s", logBuf.String())
	}
}

func TestApplyBatch_SetsFileNameSourcedDate(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := fileWithProposed("photo.jpg", dateresolver.SourceFileName, dt)

	if err := p.applyBatch(scanner.FolderContext{Path: "folder"}, []scanner.FileEntry{f}, false); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifWritten)) {
		t.Errorf("expected exif_written log entry, got: %s", logBuf.String())
	}
}

func TestApplyBatch_OverrideAllUsesAlternativeDate(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	exifTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	altTime := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)

	f := scanner.FileEntry{
		Path:         "photo.jpg",
		ProposedDate: &dateresolver.ResolvedDate{Time: exifTime, Source: dateresolver.SourceEXIF},
		FileNameDate: &dateresolver.ResolvedDate{Time: altTime, Source: dateresolver.SourceFileName},
	}

	if err := p.applyBatch(scanner.FolderContext{Path: "folder"}, []scanner.FileEntry{f}, true); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	found := false
	for _, a := range fr.calls[0] {
		if a == "-DateTimeOriginal=2020:06:15 00:00:00" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected override to use the filename date, got args: %v", fr.calls[0])
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifOverride)) {
		t.Errorf("expected exif_override log entry, got: %s", logBuf.String())
	}
}

func TestApplyBatch_OverrideAllSkipsWhenNoAlternative(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	f := scanner.FileEntry{
		Path:         "photo.jpg",
		ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceEXIF},
	}
	if err := p.applyBatch(scanner.FolderContext{Path: "folder"}, []scanner.FileEntry{f}, true); err != nil {
		t.Fatalf("applyBatch() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when there's no alternative date, got %d", len(fr.calls))
	}
}

func TestApplyFolderDateBatch_UsesFolderDateForEveryFile(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	fileTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}
	files := []scanner.FileEntry{
		fileWithProposed("2008-08-05_1.jpg", dateresolver.SourceFileName, fileTime),
		fileWithProposed("2008-08-05_2.jpg", dateresolver.SourceFileName, fileTime),
	}

	if err := p.applyFolderDateBatch(fc, files); err != nil {
		t.Fatalf("applyFolderDateBatch() error = %v", err)
	}
	if len(fr.calls) != 2 {
		t.Fatalf("expected 2 writer calls, got %d", len(fr.calls))
	}
	for _, call := range fr.calls {
		found := false
		for _, a := range call {
			if a == "-DateTimeOriginal=1982:02:01 00:00:00" {
				found = true
			}
		}
		if !found {
			t.Errorf("expected folder date to be used instead of the filename date, got args: %v", call)
		}
	}
	if bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifOverride)) {
		t.Errorf("expected exif_written (not override) when no file had existing EXIF, got: %s", logBuf.String())
	}
}

func TestApplyFolderDateBatch_OverridesFilesWithExistingEXIF(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	exifTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}
	f := scanner.FileEntry{
		Path:         "photo.jpg",
		ProposedDate: &dateresolver.ResolvedDate{Time: exifTime, Source: dateresolver.SourceEXIF},
		ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifTime},
	}

	if err := p.applyFolderDateBatch(fc, []scanner.FileEntry{f}); err != nil {
		t.Fatalf("applyFolderDateBatch() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifOverride)) {
		t.Errorf("expected exif_override log entry for a file that already had EXIF, got: %s", logBuf.String())
	}
}

func TestApplyFolderDateBatch_NoFolderDatePrintsMessageAndSkips(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	var out bytes.Buffer
	p.ui = ui.New(bytes.NewReader(nil), &out)

	fc := scanner.FolderContext{Path: "folder"}
	f := fileWithProposed("photo.jpg", dateresolver.SourceFileName, time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC))

	if err := p.applyFolderDateBatch(fc, []scanner.FileEntry{f}); err != nil {
		t.Fatalf("applyFolderDateBatch() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when the folder has no date, got %d", len(fr.calls))
	}
	if !strings.Contains(out.String(), "No folder date available") {
		t.Errorf("expected a message about the missing folder date, got: %s", out.String())
	}
}

func TestProcessFolder_FolderDateBatchAtBatchMenu(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.nonInteractive = false
	p.ui = ui.New(strings.NewReader("d\n"), &bytes.Buffer{})

	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	fileTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
		Files:      []scanner.FileEntry{fileWithProposed("2008-08-05_1.jpg", dateresolver.SourceFileName, fileTime)},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	found := false
	for _, a := range fr.calls[0] {
		if a == "-DateTimeOriginal=1982:02:01 00:00:00" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected [D]folder date batch to use the folder's date, got args: %v", fr.calls[0])
	}
}

func TestWriteResolvedDate_DryRunSkipsWriter(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.dryRun = true
	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	date := &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceFileName}

	if err := p.writeResolvedDate(scanner.FolderContext{Path: "folder"}, scanner.FileEntry{Path: "photo.jpg"}, date, false); err != nil {
		t.Fatalf("writeResolvedDate() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls in dry-run, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventDryRunPreview)) {
		t.Errorf("expected dry_run_preview log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_EmptyFolderSkipped(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	if err := p.processFolder(scanner.FolderContext{Path: "folder"}); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls for an empty folder, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("empty_folder")) {
		t.Errorf("expected empty_folder log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_FolderErrorLoggedAndSkipped(t *testing.T) {
	p, _, logBuf := testPipeline(t, nil)
	if err := p.processFolder(scanner.FolderContext{Path: "folder", Err: errQuit}); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_read_error")) {
		t.Errorf("expected folder_read_error log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipFolderAtBatchMenu(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.nonInteractive = false
	p.ui = ui.New(strings.NewReader("x\n"), &bytes.Buffer{})

	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:  "folder",
		Files: []scanner.FileEntry{fileWithProposed("photo.jpg", dateresolver.SourceFileName, dt)},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v, want nil (skip-folder must not propagate as an error)", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when folder is skipped, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_skipped")) {
		t.Errorf("expected folder_skipped log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipFolderMidFileByFile(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.nonInteractive = false
	// "f" enters file-by-file mode, then "x" skips the folder on the first file.
	p.ui = ui.New(strings.NewReader("f\nx\n"), &bytes.Buffer{})

	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path: "folder",
		Files: []scanner.FileEntry{
			fileWithProposed("a.jpg", dateresolver.SourceFileName, dt),
			fileWithProposed("b.jpg", dateresolver.SourceFileName, dt),
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v, want nil", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_skipped")) {
		t.Errorf("expected folder_skipped log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_QuitStillPropagates(t *testing.T) {
	p, _, _ := testPipeline(t, nil)
	p.nonInteractive = false
	p.ui = ui.New(strings.NewReader("q\n"), &bytes.Buffer{})

	dt := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:  "folder",
		Files: []scanner.FileEntry{fileWithProposed("photo.jpg", dateresolver.SourceFileName, dt)},
	}

	if err := p.processFolder(fc); err != errQuit {
		t.Errorf("processFolder() error = %v, want errQuit", err)
	}
}

func TestAlternativeDate_FallsBackToFolderDate(t *testing.T) {
	folderTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}
	f := scanner.FileEntry{Path: "photo.jpg"}

	alt := alternativeDate(fc, f)
	if alt == nil || !alt.Time.Equal(folderTime) {
		t.Errorf("alternativeDate() = %v, want folder date %v", alt, folderTime)
	}
}

func TestPromptOneFile_UseFolderDate_NoExistingEXIF(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.nonInteractive = false
	p.ui = ui.New(strings.NewReader("d\n"), &bytes.Buffer{})

	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	fileTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}
	f := scanner.FileEntry{
		Path:         "2008-08-05_1.jpg",
		FileNameDate: &dateresolver.ResolvedDate{Time: fileTime, Source: dateresolver.SourceFileName},
		ProposedDate: &dateresolver.ResolvedDate{Time: fileTime, Source: dateresolver.SourceFileName},
	}

	if err := p.promptOneFile(fc, f); err != nil {
		t.Fatalf("promptOneFile() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	found := false
	for _, a := range fr.calls[0] {
		if a == "-DateTimeOriginal=1982:02:01 00:00:00" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected [D]folder date to use the folder's date, got args: %v", fr.calls[0])
	}
}

func TestPromptOneFile_UseFolderDate_RepromptsWhenNoFolderDate(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.nonInteractive = false
	// First "d" has no folder date to use -> re-prompt in place; then "n" skips.
	p.ui = ui.New(strings.NewReader("d\nn\n"), &bytes.Buffer{})

	fc := scanner.FolderContext{Path: "folder"} // no FolderDate
	f := scanner.FileEntry{
		Path:         "photo.jpg",
		ProposedDate: &dateresolver.ResolvedDate{Time: time.Now(), Source: dateresolver.SourceFileName},
	}

	if err := p.promptOneFile(fc, f); err != nil {
		t.Fatalf("promptOneFile() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls (skipped after re-prompt), got %d", len(fr.calls))
	}
}

func TestPromptOneFile_UseFolderDate_ExistingEXIF(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.nonInteractive = false
	p.ui = ui.New(strings.NewReader("d\n"), &bytes.Buffer{})

	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	existingTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}
	f := scanner.FileEntry{
		Path:         "photo.jpg",
		ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &existingTime},
	}

	if err := p.promptOneFile(fc, f); err != nil {
		t.Fatalf("promptOneFile() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 writer call, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifOverride)) {
		t.Errorf("expected exif_override log entry (overriding existing EXIF), got: %s", logBuf.String())
	}
}

func TestAllFilesHaveExifDate(t *testing.T) {
	withExif := scanner.FileEntry{ExistingEXIF: &exif.EXIFData{DateTimeOriginal: ptrTime(time.Now())}}
	withoutExif := scanner.FileEntry{}

	if !allFilesHaveExifDate([]scanner.FileEntry{withExif, withExif}) {
		t.Error("expected true when every file has EXIF")
	}
	if allFilesHaveExifDate([]scanner.FileEntry{withExif, withoutExif}) {
		t.Error("expected false when at least one file lacks EXIF")
	}
	if !allFilesHaveExifDate(nil) {
		t.Error("expected true (vacuously) for an empty file list")
	}
}

func TestProcessFolder_SkipCompleteExifFolders(t *testing.T) {
	p, fr, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	dt := time.Now()
	fc := scanner.FolderContext{
		Path: "folder",
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}},
			{Path: "b.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls, got %d", len(fr.calls))
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Errorf("expected folder_already_tagged log entry, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipCompleteExifFolders_DisabledByDefault(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil) // SkipCompleteExifFolders defaults to false
	dt := time.Now()
	fc := scanner.FolderContext{
		Path: "folder",
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}, ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceEXIF}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls, got %d", len(fr.calls))
	}
	// Non-interactive + all-EXIF files still means nothing gets written
	// (EXIF already wins priority), but the folder must NOT be silently
	// bypassed by the skip-complete-exif-folders shortcut when it's off —
	// it should still go through the normal per-file exif_skipped path.
	if bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("folder_already_tagged should not fire when SkipCompleteExifFolders is disabled")
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifSkipped)) {
		t.Errorf("expected the normal exif_skipped path, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipCompleteExifFolders_NotAllTagged(t *testing.T) {
	p, fr, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	dt := time.Now()
	fc := scanner.FolderContext{
		Path: "folder",
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}},
			fileWithProposed("b.jpg", dateresolver.SourceFileName, dt),
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Errorf("expected 1 writer call for the untagged file, got %d", len(fr.calls))
	}
	if bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("should not skip the folder when not every file is tagged")
	}
}

func TestProcessFolder_SkipCompleteExifFolders_DriftBeyondToleranceNotAutoSkipped(t *testing.T) {
	p, fr, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	exifTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "1982_02_01 Countryside",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
		Files: []scanner.FileEntry{
			{Path: "2008-08-05_1.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifTime}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls, got %d", len(fr.calls))
	}
	if bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("expected the folder NOT to be silently auto-skipped when drift exceeds tolerance")
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventFolderDateOutOfRange)) {
		t.Errorf("expected %s log entry, got: %s", logging.EventFolderDateOutOfRange, logBuf.String())
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(`--folder-filter`)) {
		t.Errorf("expected the log entry to include a --folder-filter suggestion, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipCompleteExifFolders_WithinToleranceStillAutoSkipped(t *testing.T) {
	p, _, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	folderTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	exifStart := time.Date(2008, 8, 1, 0, 0, 0, 0, time.UTC)
	exifEnd := time.Date(2008, 8, 10, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
		Files: []scanner.FileEntry{
			{Path: "2008-08-01_1.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifStart}},
			{Path: "2008-08-10_1.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifEnd}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("expected the folder to still be silently auto-skipped when the folder date is within the EXIF range")
	}
	if bytes.Contains(logBuf.Bytes(), []byte(logging.EventFolderDateOutOfRange)) {
		t.Errorf("expected no out-of-range warning when the folder date is within the file EXIF range, got: %s", logBuf.String())
	}
}

func TestProcessFolder_SkipCompleteExifFolders_DriftWithinCustomToleranceStillSkipped(t *testing.T) {
	p, _, logBuf := testPipeline(t, func(c *config.Config) {
		c.SkipCompleteExifFolders = true
		c.DateDriftToleranceDays = 3
	})
	folderTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	exifTime := time.Date(2008, 8, 7, 0, 0, 0, 0, time.UTC) // 2 days drift, tolerance is 3
	fc := scanner.FolderContext{
		Path:       "folder",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifTime}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("expected the folder to be auto-skipped when drift is within the configured tolerance")
	}
}

func TestProcessFolder_SkipCompleteExifFolders_PendingCoordinatesNotAutoSkipped(t *testing.T) {
	p, fr, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	dt := time.Now()
	fc := scanner.FolderContext{
		Path:        "folder",
		Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Error("expected the folder NOT to be silently auto-skipped while it has a pending coordinate hint")
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventFolderPendingCoordinates)) {
		t.Errorf("expected %s log entry, got: %s", logging.EventFolderPendingCoordinates, logBuf.String())
	}
	// The coordinates should actually get written now that the folder
	// falls through to normal (non-interactive) processing.
	found := false
	for _, call := range fr.calls {
		for _, a := range call {
			if strings.HasPrefix(a, "-GPSLatitude=") {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("expected a GPS write, got calls: %v", fr.calls)
	}
}

func TestFolderDateDriftMessage_SuggestsAnchoredFolderFilter(t *testing.T) {
	folderTime := time.Date(1982, 2, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       `D:\Photos\1982_02_01 Countryside`,
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
	}

	msg := folderDateDriftMessage(fc, 9682, 1)
	wantFilter := `--folder-filter "^D:\\Photos\\1982_02_01 Countryside$"`
	if !strings.Contains(msg, wantFilter) {
		t.Errorf("message = %q, want it to contain %q", msg, wantFilter)
	}
}

func TestFolderDateDriftDays_SameCalendarDayDifferentTimeOfDayIsZero(t *testing.T) {
	// Regression: a folder date resolved from its name (e.g. "1964
	// Tanzschule") is always midnight, but real EXIF timestamps carry an
	// actual time-of-day. Comparing exact instants made the folder date
	// "before" almost any photo taken later the same day, flagging nearly
	// every folder even when min/max EXIF and the folder date are all on
	// the identical calendar day.
	folderTime := time.Date(1964, 1, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "1964 Tanzschule",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName},
		Files: []scanner.FileEntry{
			{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: ptrTime(time.Date(1964, 1, 1, 14, 23, 0, 0, time.UTC))}},
			{Path: "b.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: ptrTime(time.Date(1964, 1, 1, 16, 0, 0, 0, time.UTC))}},
		},
	}
	days, ok := folderDateDriftDays(fc)
	if !ok {
		t.Fatal("expected ok = true (there are dated files to compare against)")
	}
	if days != 0 {
		t.Errorf("days = %d, want 0 when the folder date and all EXIF dates share the same calendar day", days)
	}
}

func TestFolderDateDriftDays_NoFolderDate(t *testing.T) {
	exifTime := time.Date(2008, 8, 5, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:  "folder",
		Files: []scanner.FileEntry{{Path: "a.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &exifTime}}},
	}
	if _, ok := folderDateDriftDays(fc); ok {
		t.Error("expected ok = false without a folder date")
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestApplySafeAutoMode_SetsFolderDateAndGPSOnUndatedFiles(t *testing.T) {
	p, fr, logBuf := testPipeline(t, nil)
	p.safeAutoMode = true
	folderTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:        "2019-03-01 Lakeside",
		FolderDate:  &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName, DayPrecision: true},
		Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
		Files: []scanner.FileEntry{
			{Path: "photo.jpg"},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected exactly 1 writer call (combined date+GPS), got %d: %v", len(fr.calls), fr.calls)
	}
	foundDate, foundGPS := false, false
	for _, a := range fr.calls[0] {
		if a == "-DateTimeOriginal=2019:03:01 00:00:00" {
			foundDate = true
		}
		if strings.HasPrefix(a, "-GPSLatitude=") {
			foundGPS = true
		}
	}
	if !foundDate || !foundGPS {
		t.Errorf("expected a combined date+GPS write, got args: %v", fr.calls[0])
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(logging.EventExifWritten)) {
		t.Errorf("expected an exif_written log entry, got: %s", logBuf.String())
	}
}

func TestApplySafeAutoMode_NeverOverridesExistingEXIF(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.safeAutoMode = true
	folderTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	existing := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "2019-03-01 Lakeside",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName, DayPrecision: true},
		Files: []scanner.FileEntry{
			{Path: "photo.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &existing}, ProposedDate: &dateresolver.ResolvedDate{Time: existing, Source: dateresolver.SourceEXIF}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls (no coordinates, existing EXIF kept), got %d: %v", len(fr.calls), fr.calls)
	}
}

func TestApplySafeAutoMode_SkipsWhenFolderDateNotFullPrecision(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.safeAutoMode = true
	folderTime := time.Date(1981, 11, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:       "1981_11 Farmhouse",
		FolderDate: &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName, DayPrecision: false},
		Files: []scanner.FileEntry{
			{Path: "photo.jpg"},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected safe-auto-mode to leave a year-month-only folder alone, got %d writer calls: %v", len(fr.calls), fr.calls)
	}
}

func TestApplySafeAutoMode_WritesGPSEvenWithoutFullFolderDate(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.safeAutoMode = true
	dt := time.Now()
	fc := scanner.FolderContext{
		Path:        "misc",
		Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
		Files: []scanner.FileEntry{
			{Path: "photo.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt}, ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceEXIF}},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 GPS-only writer call, got %d: %v", len(fr.calls), fr.calls)
	}
	for _, a := range fr.calls[0] {
		if strings.HasPrefix(a, "-DateTimeOriginal=") {
			t.Errorf("expected no date tag touched, got args: %v", fr.calls[0])
		}
	}
}

func TestApplySafeAutoMode_NoDoubleGPSWriteInSubsequentNormalFlow(t *testing.T) {
	// Regression: GPS must only be written ONCE per file even though
	// safe-auto-mode's pre-pass and the normal downstream flow (here,
	// non-interactive) both would otherwise try to write it.
	p, fr, _ := testPipeline(t, nil)
	p.safeAutoMode = true
	folderTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	existing := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:        "2019-03-01 Lakeside",
		FolderDate:  &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName, DayPrecision: true},
		Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
		Files: []scanner.FileEntry{
			// Already has EXIF: safe-auto-mode writes GPS-only for it, then
			// the normal non-interactive flow below must not write GPS again.
			{Path: "existing.jpg", ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &existing}, ProposedDate: &dateresolver.ResolvedDate{Time: existing, Source: dateresolver.SourceEXIF}},
			// Undated: safe-auto-mode writes date+GPS combined, then the
			// normal flow (now seeing it as EXIF-sourced) must skip it.
			{Path: "undated.jpg"},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 2 {
		t.Fatalf("expected exactly 2 writer calls total (one per file, no duplicates), got %d: %v", len(fr.calls), fr.calls)
	}
	for _, call := range fr.calls {
		gpsCount := 0
		for _, a := range call {
			if strings.HasPrefix(a, "-GPSLatitude=") {
				gpsCount++
			}
		}
		if gpsCount > 1 {
			t.Errorf("GPS tag written more than once in a single call: %v", call)
		}
	}
}

func TestApplySafeAutoMode_UnlocksSilentSkipCompleteExifFolders(t *testing.T) {
	// Synergy: once safe-auto-mode has filled in the undated file and
	// written the pending GPS coordinate, skip_complete_exif_folders
	// should be able to silently bypass the folder on the same run,
	// since there's genuinely nothing left needing a human's attention.
	p, fr, logBuf := testPipeline(t, func(c *config.Config) { c.SkipCompleteExifFolders = true })
	p.safeAutoMode = true
	folderTime := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:        "2019-03-01 Lakeside",
		FolderDate:  &dateresolver.ResolvedDate{Time: folderTime, Source: dateresolver.SourceFolderName, DayPrecision: true},
		Coordinates: &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
		Files: []scanner.FileEntry{
			{Path: "photo.jpg"},
		},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected exactly 1 writer call (safe-auto-mode's combined date+GPS write), got %d: %v", len(fr.calls), fr.calls)
	}
	if !bytes.Contains(logBuf.Bytes(), []byte("folder_already_tagged")) {
		t.Errorf("expected the folder to be silently auto-skipped after safe-auto-mode resolved it, got: %s", logBuf.String())
	}
	if bytes.Contains(logBuf.Bytes(), []byte(logging.EventFolderPendingCoordinates)) {
		t.Errorf("expected no pending-coordinates veto once safe-auto-mode already wrote GPS, got: %s", logBuf.String())
	}
}

func TestApplySafeAutoMode_NoOpWhenNothingQualifies(t *testing.T) {
	p, fr, _ := testPipeline(t, nil)
	p.safeAutoMode = true
	fc := scanner.FolderContext{
		Path:  "misc",
		Files: []scanner.FileEntry{{Path: "photo.jpg"}},
	}

	if err := p.processFolder(fc); err != nil {
		t.Fatalf("processFolder() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no writer calls when there's no coordinate and no folder date, got %d", len(fr.calls))
	}
}
