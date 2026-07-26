package scanner

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
)

type fakeRunner struct {
	fn func(args []string) ([]byte, error)
}

func (f *fakeRunner) Run(args []string) ([]byte, error) {
	if f.fn != nil {
		return f.fn(args)
	}
	return []byte("[]"), nil
}

func emptyReader() *exif.Reader {
	return exif.NewReader(&fakeRunner{})
}

func testScanner(t *testing.T, mutate func(*config.Config), reader *exif.Reader) *Scanner {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(cfg)
	}
	patterns, err := dateresolver.CompilePatterns(cfg.DatePatterns)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	if reader == nil {
		reader = emptyReader()
	}
	var folderFilter *regexp.Regexp
	if cfg.FolderFilter != "" {
		folderFilter, err = regexp.Compile(cfg.FolderFilter)
		if err != nil {
			t.Fatal(err)
		}
	}
	return New(cfg, patterns, loc, reader, folderFilter)
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
}

func collect(t *testing.T, s *Scanner, root string) []FolderContext {
	t.Helper()
	ch, err := s.Walk(root)
	if err != nil {
		t.Fatalf("Walk() error = %v", err)
	}
	var out []FolderContext
	for fc := range ch {
		out = append(out, fc)
	}
	return out
}

func findFolder(folders []FolderContext, path string) *FolderContext {
	for i := range folders {
		if filepath.Clean(folders[i].Path) == filepath.Clean(path) {
			return &folders[i]
		}
	}
	return nil
}

func findFile(files []FileEntry, name string) *FileEntry {
	for i := range files {
		if filepath.Base(files[i].Path) == name {
			return &files[i]
		}
	}
	return nil
}

func TestWalk_FolderDateAppliesToUndatedFile(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "2019-03-01 Lakeside")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "photo.jpg"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)

	fc := findFolder(folders, folder)
	if fc == nil {
		t.Fatal("folder not found in results")
	}
	f := findFile(fc.Files, "photo.jpg")
	if f == nil || f.ProposedDate == nil {
		t.Fatalf("photo.jpg ProposedDate = %v, want folder date", f)
	}
	if f.ProposedDate.Source != dateresolver.SourceFolderName {
		t.Errorf("Source = %v, want SourceFolderName", f.ProposedDate.Source)
	}
	want := time.Date(2019, 3, 1, 0, 0, 0, 0, f.ProposedDate.Time.Location())
	if !f.ProposedDate.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", f.ProposedDate.Time, want)
	}
}

func TestWalk_FileNameDateBeatsFolderDate(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "2019-03-01 Lakeside")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "VID_20190301_192045.mp4"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)

	fc := findFolder(folders, folder)
	f := findFile(fc.Files, "VID_20190301_192045.mp4")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected a proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceFileName {
		t.Errorf("Source = %v, want SourceFileName", f.ProposedDate.Source)
	}
}

func TestWalk_ExistingEXIFWinsOverFileName(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "somefolder")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "VID_20190301_192045.mp4"))

	reader := exif.NewReader(&fakeRunner{fn: func(args []string) ([]byte, error) {
		return []byte(`[{"SourceFile":"VID_20190301_192045.mp4","DateTimeOriginal":"2020:01:01 00:00:00"}]`), nil
	}})

	s := testScanner(t, nil, reader)
	folders := collect(t, s, root)

	fc := findFolder(folders, folder)
	f := findFile(fc.Files, "VID_20190301_192045.mp4")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected a proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceEXIF {
		t.Errorf("Source = %v, want SourceEXIF", f.ProposedDate.Source)
	}
	want := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if !f.ProposedDate.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", f.ProposedDate.Time, want)
	}
	conflictFound := false
	for _, w := range f.Warnings {
		if w.Kind == dateresolver.WarnDateConflict {
			conflictFound = true
		}
	}
	if !conflictFound {
		t.Error("expected a WarnDateConflict since filename date differs from EXIF date")
	}
}

func TestWalk_InheritanceOff_NoCascadeToSubfolder(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "2020-05-01 Trip")
	child := filepath.Join(parent, "raw")
	mkdir(t, child)
	touch(t, filepath.Join(child, "photo.jpg"))

	s := testScanner(t, func(c *config.Config) { c.Inheritance.FolderDate = false }, nil)
	folders := collect(t, s, root)

	fc := findFolder(folders, child)
	if fc == nil {
		t.Fatal("child folder not found")
	}
	if fc.FolderDateInherited {
		t.Error("FolderDateInherited should be false when inheritance is disabled")
	}
	f := findFile(fc.Files, "photo.jpg")
	if f == nil {
		t.Fatal("photo.jpg not found")
	}
	if f.ProposedDate != nil {
		t.Errorf("ProposedDate = %v, want nil (no date, no inheritance, no siblings with dates)", f.ProposedDate)
	}
}

func TestWalk_InheritanceOn_CascadesToSubfolder(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "2020-05-01 Trip")
	child := filepath.Join(parent, "raw")
	mkdir(t, child)
	touch(t, filepath.Join(child, "photo.jpg"))

	s := testScanner(t, func(c *config.Config) { c.Inheritance.FolderDate = true }, nil)
	folders := collect(t, s, root)

	fc := findFolder(folders, child)
	if fc == nil {
		t.Fatal("child folder not found")
	}
	if !fc.FolderDateInherited {
		t.Error("FolderDateInherited should be true when inheritance is enabled")
	}
	if fc.FolderDate == nil {
		t.Fatal("expected an inherited FolderDate")
	}
	want := time.Date(2020, 5, 1, 0, 0, 0, 0, fc.FolderDate.Time.Location())
	if !fc.FolderDate.Time.Equal(want) {
		t.Errorf("FolderDate = %v, want %v", fc.FolderDate.Time, want)
	}

	f := findFile(fc.Files, "photo.jpg")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected an inherited proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceFolderInherited {
		t.Errorf("Source = %v, want SourceFolderInherited", f.ProposedDate.Source)
	}
}

func TestWalk_CoordinatesInheritance(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "trip")
	child := filepath.Join(parent, "day1")
	mkdir(t, child)
	if err := os.WriteFile(filepath.Join(parent, "coordinate-hint.yaml"), []byte("latitude: 12.3456\nlongitude: 65.4321\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(child, "photo.jpg"))

	t.Run("disabled by default", func(t *testing.T) {
		s := testScanner(t, nil, nil)
		folders := collect(t, s, root)
		fc := findFolder(folders, child)
		if fc.Coordinates != nil {
			t.Errorf("Coordinates = %v, want nil (inheritance disabled)", fc.Coordinates)
		}
	})

	t.Run("enabled cascades", func(t *testing.T) {
		s := testScanner(t, func(c *config.Config) { c.Inheritance.Coordinates = true }, nil)
		folders := collect(t, s, root)
		fc := findFolder(folders, child)
		if fc.Coordinates == nil {
			t.Fatal("expected inherited coordinates")
		}
		if !fc.CoordinatesInherited {
			t.Error("CoordinatesInherited should be true")
		}
		if fc.Coordinates.Latitude != 12.3456 {
			t.Errorf("Latitude = %v, want 12.3456", fc.Coordinates.Latitude)
		}
	})
}

func TestWalk_SiblingMatch_DerivativeInheritsSiblingEXIF(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "1982_02_01 Countryside")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "IMG_2038.tif"))
	touch(t, filepath.Join(folder, "IMG_2038_bearbeitet-1.JPG"))
	touch(t, filepath.Join(folder, "IMG_2038_bearbeitet-1.tif"))

	reader := exif.NewReader(&fakeRunner{fn: func(args []string) ([]byte, error) {
		return []byte(`[{"SourceFile":"IMG_2038_bearbeitet-1.JPG","DateTimeOriginal":"2004:12:30 11:34:39"}]`), nil
	}})

	s := testScanner(t, nil, reader)
	folders := collect(t, s, root)
	fc := findFolder(folders, folder)

	want := time.Date(2004, 12, 30, 11, 34, 39, 0, time.UTC)
	for _, name := range []string{"IMG_2038.tif", "IMG_2038_bearbeitet-1.tif"} {
		f := findFile(fc.Files, name)
		if f == nil || f.ProposedDate == nil {
			t.Fatalf("%s: expected a proposed date", name)
		}
		if f.ProposedDate.Source != dateresolver.SourceSibling {
			t.Errorf("%s: Source = %v, want SourceSibling", name, f.ProposedDate.Source)
		}
		if !f.ProposedDate.Time.Equal(want) {
			t.Errorf("%s: Time = %v, want %v (the sibling's EXIF date, not a year-only guess from \"2038\")", name, f.ProposedDate.Time, want)
		}
	}
}

func TestWalk_SiblingMatch_OwnEXIFNotOverridden(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "IMG_2038.JPG"))
	touch(t, filepath.Join(folder, "IMG_2038.tif"))

	reader := exif.NewReader(&fakeRunner{fn: func(args []string) ([]byte, error) {
		return []byte(`[
			{"SourceFile":"IMG_2038.JPG","DateTimeOriginal":"2004:12:30 11:34:39"},
			{"SourceFile":"IMG_2038.tif","DateTimeOriginal":"2010:05:05 09:00:00"}
		]`), nil
	}})

	s := testScanner(t, nil, reader)
	folders := collect(t, s, root)
	fc := findFolder(folders, folder)

	f := findFile(fc.Files, "IMG_2038.tif")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected a proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceEXIF {
		t.Errorf("Source = %v, want SourceEXIF (a file's own EXIF must win over a sibling's)", f.ProposedDate.Source)
	}
	want := time.Date(2010, 5, 5, 9, 0, 0, 0, time.UTC)
	if !f.ProposedDate.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", f.ProposedDate.Time, want)
	}
}

func TestWalk_NeighborInterpolation_BracketedUndatedFile(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "misc")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "a_20190101_120000.jpg"))
	touch(t, filepath.Join(folder, "b_notes.jpg"))
	touch(t, filepath.Join(folder, "c_20190105_120000.jpg"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)
	fc := findFolder(folders, folder)

	f := findFile(fc.Files, "b_notes.jpg")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected a proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceNeighbor {
		t.Errorf("Source = %v, want SourceNeighbor", f.ProposedDate.Source)
	}
	if !f.ProposedDate.Approximated {
		t.Error("expected Approximated to be true for a neighbor-interpolated date")
	}
	want := time.Date(2019, 1, 3, 12, 0, 0, 0, f.ProposedDate.Time.Location())
	if !f.ProposedDate.Time.Equal(want) {
		t.Errorf("Time = %v, want %v (midpoint between the neighbors before/after)", f.ProposedDate.Time, want)
	}
}

func TestWalk_NeighborInterpolation_OneSidedFallsBackToAverage(t *testing.T) {
	// UC-11 regression: an undated file that only has a dated neighbor on
	// ONE side (not bracketed) must NOT clone that neighbor's date — it
	// has to fall through to the whole-folder average, same as before
	// neighbor interpolation existed.
	root := t.TempDir()
	folder := filepath.Join(root, "Mixed Dates")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "20141228_133338.jpg"))
	touch(t, filepath.Join(folder, "20150809_184141.jpg"))
	touch(t, filepath.Join(folder, "IMG_1502.JPG"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)
	fc := findFolder(folders, folder)

	f := findFile(fc.Files, "IMG_1502.JPG")
	if f == nil || f.ProposedDate == nil {
		t.Fatal("expected a proposed date")
	}
	if f.ProposedDate.Source != dateresolver.SourceAverage {
		t.Errorf("Source = %v, want SourceAverage (one-sided neighbor must not apply)", f.ProposedDate.Source)
	}
}

func TestWalk_FolderFilter_OnlyMatchingFoldersEmitted(t *testing.T) {
	root := t.TempDir()
	keep := filepath.Join(root, "2019-03-01 Keep")
	drop := filepath.Join(root, "2020-01-01 Drop")
	mkdir(t, keep)
	mkdir(t, drop)
	touch(t, filepath.Join(keep, "photo.jpg"))
	touch(t, filepath.Join(drop, "photo.jpg"))

	s := testScanner(t, func(c *config.Config) { c.FolderFilter = "Keep" }, nil)
	folders := collect(t, s, root)

	if findFolder(folders, keep) == nil {
		t.Error("expected the matching folder to be emitted")
	}
	if findFolder(folders, drop) != nil {
		t.Error("expected the non-matching folder to be filtered out")
	}
}

func TestWalk_FolderFilter_StillWalksAndInheritsIntoNonMatchingAncestors(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "2020-05-01 Trip")
	child := filepath.Join(parent, "raw")
	mkdir(t, child)
	touch(t, filepath.Join(child, "photo.jpg"))

	// Filter matches only the child, not the dated parent folder — the
	// parent must still be walked (not emitted) so its date can cascade.
	s := testScanner(t, func(c *config.Config) {
		c.Inheritance.FolderDate = true
		c.FolderFilter = "raw"
	}, nil)
	folders := collect(t, s, root)

	if findFolder(folders, parent) != nil {
		t.Error("expected the non-matching parent folder to be filtered out")
	}
	fc := findFolder(folders, child)
	if fc == nil {
		t.Fatal("expected the matching child folder to be emitted")
	}
	if !fc.FolderDateInherited || fc.FolderDate == nil {
		t.Error("expected the child to still inherit the parent's date despite the parent being filtered out")
	}
}

// UC-11: folder with no date name, mixed file dates, one undated file ->
// average fallback.
func TestWalk_UC11_StatsFallbackForUndatedFile(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Mixed Dates")
	mkdir(t, folder)
	touch(t, filepath.Join(folder, "20141228_133338.jpg"))
	touch(t, filepath.Join(folder, "20150809_184141.jpg"))
	touch(t, filepath.Join(folder, "IMG_1502.JPG"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)

	fc := findFolder(folders, folder)
	if fc.FolderDate != nil {
		t.Fatalf("expected no folder date, got %v", fc.FolderDate)
	}
	if fc.Stats == nil {
		t.Fatal("expected Stats to be computed for display")
	}
	if fc.Stats.SpanDays != 224 || fc.Stats.OffsetDays != 22 {
		t.Errorf("Stats = %+v, want SpanDays=224 OffsetDays=22", fc.Stats)
	}

	undated := findFile(fc.Files, "IMG_1502.JPG")
	if undated == nil || undated.ProposedDate == nil {
		t.Fatal("expected the undated file to get the average date")
	}
	if undated.ProposedDate.Source != dateresolver.SourceAverage {
		t.Errorf("Source = %v, want SourceAverage", undated.ProposedDate.Source)
	}
	loc := undated.ProposedDate.Time.Location()
	want := time.Date(2015, 4, 19, 0, 0, 0, 0, loc)
	if !undated.ProposedDate.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", undated.ProposedDate.Time, want)
	}
}

func TestWalk_NonexistentRoot(t *testing.T) {
	s := testScanner(t, nil, nil)
	if _, err := s.Walk(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Error("expected an error for a nonexistent root")
	}
}

func TestWalk_UnsupportedExtensionsSkipped(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "notes.txt"))
	touch(t, filepath.Join(root, "photo.jpg"))

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)
	fc := findFolder(folders, root)
	if len(fc.Files) != 1 {
		t.Fatalf("expected 1 supported file, got %d: %+v", len(fc.Files), fc.Files)
	}
	if filepath.Base(fc.Files[0].Path) != "photo.jpg" {
		t.Errorf("expected photo.jpg to be the only file, got %s", fc.Files[0].Path)
	}
}
