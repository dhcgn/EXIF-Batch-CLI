package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/coordinates"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/exif"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/scanner"
)

func TestFormatFolderHeader_ShowsInheritedAnnotations(t *testing.T) {
	d := time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC)
	fc := scanner.FolderContext{
		Path:                "/photos/2019-03-01 Lakeside",
		FolderDate:          &dateresolver.ResolvedDate{Time: d, Source: dateresolver.SourceFolderInherited},
		FolderDateInherited: true,
		Coordinates:         &coordinates.GPSCoordinate{Latitude: 12.3456, Longitude: 65.4321},
	}
	out := FormatFolderHeader(fc)
	if !strings.Contains(out, "2019-03-01") {
		t.Errorf("expected folder date in output: %s", out)
	}
	if !strings.Contains(out, "(inherited)") {
		t.Errorf("expected (inherited) annotation: %s", out)
	}
	if !strings.Contains(out, "12.3456") {
		t.Errorf("expected GPS coordinates in output: %s", out)
	}
}

func TestFormatBatchTable_ShowsSetAndSkip(t *testing.T) {
	dt := time.Date(2019, 3, 1, 19, 20, 45, 0, time.UTC)
	existingDt := time.Date(2019, 3, 1, 18, 30, 0, 0, time.UTC)

	files := []scanner.FileEntry{
		{
			Path:         "/photos/VID_20190301_192045.mp4",
			ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceFileName},
		},
		{
			Path:         "/photos/IMG_0042.JPG",
			ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &existingDt},
			ProposedDate: &dateresolver.ResolvedDate{Time: existingDt, Source: dateresolver.SourceEXIF},
		},
	}
	out := FormatBatchTable(files, 0, false)

	if !strings.Contains(out, "VID_20190301_192045.mp4") {
		t.Errorf("missing file name in table: %s", out)
	}
	if !strings.Contains(out, "SET") {
		t.Errorf("expected SET action: %s", out)
	}
	if !strings.Contains(out, "SKIP") {
		t.Errorf("expected SKIP action for existing EXIF: %s", out)
	}
	if !strings.Contains(out, "(keep)") {
		t.Errorf("expected (keep) for existing EXIF proposed column: %s", out)
	}
}

func TestFormatBatchTable_GPSColumnReflectsWhetherThisRunWillWriteCoordinates(t *testing.T) {
	dt := time.Date(2019, 3, 1, 18, 30, 0, 0, time.UTC)
	files := []scanner.FileEntry{
		{
			Path:         "/photos/IMG_0042.JPG",
			ExistingEXIF: &exif.EXIFData{DateTimeOriginal: &dt},
			ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceEXIF},
		},
	}

	withGPS := FormatBatchTable(files, 0, true)
	if !strings.Contains(withGPS, "GPS") {
		t.Errorf("expected a GPS column header: %s", withGPS)
	}
	if !strings.Contains(withGPS, "SET") {
		t.Errorf("expected GPS SET when coordinates will be written, got: %s", withGPS)
	}

	withoutGPS := FormatBatchTable(files, 0, false)
	if !strings.Contains(withoutGPS, "—") {
		t.Errorf("expected a GPS placeholder when no coordinates will be written, got: %s", withoutGPS)
	}
}

func TestFormatFolderStats_UC11(t *testing.T) {
	stats := dateresolver.ComputeFolderStats([]time.Time{
		time.Date(2014, 12, 28, 13, 33, 38, 0, time.UTC),
		time.Date(2015, 8, 9, 18, 41, 41, 0, time.UTC),
	}, 0.10)

	fc := scanner.FolderContext{
		Path:  "/photos/Mixed Dates",
		Stats: &stats,
		Files: []scanner.FileEntry{
			{Path: "/photos/Mixed Dates/IMG_1502.JPG", ProposedDate: &dateresolver.ResolvedDate{Time: stats.Avg, Source: dateresolver.SourceAverage}},
		},
	}

	out := FormatFolderStats(fc)
	if !strings.Contains(out, "224 days") {
		t.Errorf("expected span days in output: %s", out)
	}
	if !strings.Contains(out, "2015-04-19") {
		t.Errorf("expected average date in output: %s", out)
	}
	if !strings.Contains(out, "IMG_1502.JPG") {
		t.Errorf("expected undated file listed: %s", out)
	}
}

func TestFormatFilePrompt(t *testing.T) {
	dt := time.Date(2019, 3, 1, 19, 20, 45, 0, time.UTC)
	f := scanner.FileEntry{
		Path:         "/photos/VID_20190301_192045.mp4",
		ProposedDate: &dateresolver.ResolvedDate{Time: dt, Source: dateresolver.SourceFileName},
	}
	out := FormatFilePrompt(2, 10, f)
	if !strings.Contains(out, "[2/10]") {
		t.Errorf("expected index/total prefix: %s", out)
	}
	if !strings.Contains(out, "VID_20190301_192045.mp4") {
		t.Errorf("expected file name: %s", out)
	}
	if !strings.Contains(out, "filename") {
		t.Errorf("expected source name: %s", out)
	}
}
