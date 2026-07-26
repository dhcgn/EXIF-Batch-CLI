package dateresolver

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
)

func testConfig(t *testing.T) (*config.Config, []CompiledPattern, *time.Location) {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	patterns, err := CompilePatterns(cfg.DatePatterns)
	if err != nil {
		t.Fatalf("CompilePatterns() error = %v", err)
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		t.Fatalf("LoadLocation() error = %v", err)
	}
	return cfg, patterns, loc
}

func dt(y, m, d, hh, mm, ss int, loc *time.Location) time.Time {
	return time.Date(y, time.Month(m), d, hh, mm, ss, 0, loc)
}

// UC-1..UC-12 from docs/IMPLEMENTATION.md.
func TestResolveFileName_UseCases(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	tests := []struct {
		name       string
		fileName   string
		wantTime   time.Time
		wantNoDate bool
	}{
		{"UC-1 VID prefix", "VID_20190301_192045.mp4", dt(2019, 3, 1, 19, 20, 45, loc), false},
		{"UC-2 iso date only", "2005-05-13 001.JPG", dt(2005, 5, 13, 0, 0, 0, loc), false},
		{"UC-3 ambiguous, b>12", "11-13-2018 12-18-17_039.jpg", dt(2018, 11, 13, 12, 18, 17, loc), false},
		{"UC-4 european short dot", "Laundry Shop-6.8.04 001.jpg", dt(2004, 8, 6, 0, 0, 0, loc), false},
		{"UC-6a false positive no-sep digits", "103_0335.JPG", time.Time{}, true},
		{"UC-6b invalid month in compact run", "Island Trip 20060001.JPG", time.Time{}, true},
		{"UC-8 compact datetime", "20140920_155123.jpg", dt(2014, 9, 20, 15, 51, 23, loc), false},
		{"UC-9 sparse dash date", "seaside-1-2-05 032.jpg", dt(2005, 2, 1, 0, 0, 0, loc), false},
		{"UC-10 file date within folder year", "2009-06-11 11.13.25.jpg", dt(2009, 6, 11, 11, 13, 25, loc), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rd, _ := ResolveFileName(tt.fileName, patterns, cfg, loc)
			if tt.wantNoDate {
				if rd != nil {
					t.Errorf("ResolveFileName(%q) = %v, want no date", tt.fileName, rd.Time)
				}
				return
			}
			if rd == nil {
				t.Fatalf("ResolveFileName(%q) = nil, want %v", tt.fileName, tt.wantTime)
			}
			if !rd.Time.Equal(tt.wantTime) {
				t.Errorf("ResolveFileName(%q) = %v, want %v", tt.fileName, rd.Time, tt.wantTime)
			}
		})
	}
}

// UC-5: Unix ms timestamp filename vs folder date conflict.
func TestResolveFileNameStrong_ExcludesYearOnly(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	rd, _ := ResolveFileNameStrong("IMG_2038.tif", patterns, cfg, loc)
	if rd != nil {
		t.Errorf("ResolveFileNameStrong(%q) = %v, want nil (year-only must not fire here)", "IMG_2038.tif", rd.Time)
	}
}

func TestResolveFileNameYearOnly_OnlyMatchesYearOnly(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	rd, _ := ResolveFileNameYearOnly("IMG_2038.tif", patterns, cfg, loc)
	if rd == nil {
		t.Fatal("ResolveFileNameYearOnly() = nil, want a match on the trailing \"2038\"")
	}
	want := time.Date(2038, 1, 1, 0, 0, 0, 0, loc)
	if !rd.Time.Equal(want) {
		t.Errorf("ResolveFileNameYearOnly() = %v, want %v", rd.Time, want)
	}

	// A strong-pattern name should never also match through the
	// held-back year-only path when called directly like this — it's the
	// caller's job (scanner) to try Strong first and only fall back here.
	rd2, _ := ResolveFileNameYearOnly("VID_20190301_192045.mp4", patterns, cfg, loc)
	if rd2 != nil {
		t.Errorf("ResolveFileNameYearOnly(%q) = %v, want nil (year-only pattern doesn't match this name at all)", "VID_20190301_192045.mp4", rd2.Time)
	}
}

func TestResolveFileName_UC5_UnixTimestampMs(t *testing.T) {
	cfg, patterns, loc := testConfig(t)
	rd, _ := ResolveFileName("1490631254191.jpg", patterns, cfg, loc)
	if rd == nil {
		t.Fatal("expected a resolved date")
	}
	if rd.Source != SourceUnixTimestamp {
		t.Errorf("Source = %v, want SourceUnixTimestamp", rd.Source)
	}
	want := dt(2017, 3, 27, 18, 14, 14, loc)
	if !rd.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", rd.Time, want)
	}
}

// UC-7: year-only folder names.
func TestResolveFolderName_UC7_YearOnly(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	tests := []struct {
		folder string
		want   time.Time
	}{
		{"1994_Camping", dt(1994, 1, 1, 0, 0, 0, loc)},
		{"Trip 2013-Dateien", dt(2013, 1, 1, 0, 0, 0, loc)},
	}
	for _, tt := range tests {
		t.Run(tt.folder, func(t *testing.T) {
			rd, warnings := ResolveFolderName(tt.folder, patterns, cfg, loc)
			if rd == nil {
				t.Fatalf("ResolveFolderName(%q) = nil, want %v", tt.folder, tt.want)
			}
			if !rd.Time.Equal(tt.want) {
				t.Errorf("Time = %v, want %v", rd.Time, tt.want)
			}
			if !rd.Approximated {
				t.Error("expected Approximated = true for year-only match")
			}
			if len(warnings) == 0 {
				t.Error("expected a year-only warning to be emitted")
			}
		})
	}
}

// underscore_date's day group is optional: a folder with only year_month
// (e.g. "1981_11 Farmhouse") should resolve to the 1st of that
// month, not fall all the way through to the year-only pattern (which
// would lose the month and log a year_only hint instead).
func TestResolveFolderName_UnderscoreYearMonthOnly(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	rd, warnings := ResolveFolderName("1981_11 Farmhouse", patterns, cfg, loc)
	if rd == nil {
		t.Fatal("ResolveFolderName() = nil, want 1981-11-01")
	}
	want := dt(1981, 11, 1, 0, 0, 0, loc)
	if !rd.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", rd.Time, want)
	}
	if rd.Approximated {
		t.Error("year_month match should not be marked Approximated (that's for two-digit-year/year-only cases)")
	}
	for _, w := range warnings {
		if w.Kind == WarnYearOnly {
			t.Error("should not emit a year_only warning when a month was actually found")
		}
	}
}

// Regression guard: the full year_month_day form must still win over the
// looser year_month-only form, since the day capture group is tried first.
func TestResolveFileName_UnderscoreDateStillPrefersFullForm(t *testing.T) {
	cfg, patterns, loc := testConfig(t)
	rd, _ := ResolveFileName("2006_06_12 Island Trip 2006.jpg", patterns, cfg, loc)
	want := dt(2006, 6, 12, 0, 0, 0, loc)
	if rd == nil || !rd.Time.Equal(want) {
		t.Errorf("got %v, want %v", rd, want)
	}
}

func TestDayPrecision(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	tests := []struct {
		name     string
		input    string
		wantDay  bool
		wantTime time.Time
	}{
		{"iso date has day precision", "2019-03-01 Lakeside", true, dt(2019, 3, 1, 0, 0, 0, loc)},
		{"underscore date with day has day precision", "2006_06_12 Island Trip", true, dt(2006, 6, 12, 0, 0, 0, loc)},
		{"underscore year-month has no day precision", "1981_11 Farmhouse", false, dt(1981, 11, 1, 0, 0, 0, loc)},
		{"european short dot (two-digit year) still has day precision", "Laundry Shop-6.8.04 001.jpg", true, dt(2004, 8, 6, 0, 0, 0, loc)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rd, _ := ResolveFolderName(tt.input, patterns, cfg, loc)
			if rd == nil {
				rd, _ = ResolveFileName(tt.input, patterns, cfg, loc)
			}
			if rd == nil {
				t.Fatalf("no date resolved for %q", tt.input)
			}
			if !rd.Time.Equal(tt.wantTime) {
				t.Errorf("Time = %v, want %v", rd.Time, tt.wantTime)
			}
			if rd.DayPrecision != tt.wantDay {
				t.Errorf("DayPrecision = %v, want %v", rd.DayPrecision, tt.wantDay)
			}
		})
	}
}

func TestDayPrecision_YearOnlyIsFalse(t *testing.T) {
	cfg, patterns, loc := testConfig(t)
	rd, _ := ResolveFolderName("1994_Camping", patterns, cfg, loc)
	if rd == nil {
		t.Fatal("expected a resolved date")
	}
	if rd.DayPrecision {
		t.Error("year-only date should not have DayPrecision")
	}
	if !rd.Approximated {
		t.Error("year-only date should be Approximated")
	}
}

// UC-12: mixed timestamp formats in one folder, each parsed independently.
// Note: the specific expected time here is computed from the documented
// algorithm (ms/1000, truncating division, converted to Europe/Berlin) —
// docs/IMPLEMENTATION.md's own worked value for this example (18:29:01)
// does not match that algorithm; 16:49:01 is the value the documented
// rule actually produces and is verified independently via time.Unix.
func TestResolveFileName_UC12_MixedFormats(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	rd1, _ := ResolveFileName("1492008541104.jpg", patterns, cfg, loc)
	if rd1 == nil || rd1.Source != SourceUnixTimestamp {
		t.Fatalf("file 1: got %v, want a Unix-timestamp-sourced date", rd1)
	}
	wantSeconds := int64(1492008541104) / 1000
	want1 := time.Unix(wantSeconds, 0).In(loc)
	if !rd1.Time.Equal(want1) {
		t.Errorf("file 1 Time = %v, want %v", rd1.Time, want1)
	}

	rd2, _ := ResolveFileName("20150810_132501.jpg", patterns, cfg, loc)
	want2 := dt(2015, 8, 10, 13, 25, 1, loc)
	if rd2 == nil || !rd2.Time.Equal(want2) {
		t.Errorf("file 2: got %v, want %v", rd2, want2)
	}
}

func TestResolveFileName_UnixTimestamp10Digit(t *testing.T) {
	cfg, patterns, loc := testConfig(t)
	// 1436617525 -> a plausible date within the configured epoch range.
	rd, _ := ResolveFileName("1436617525.jpg", patterns, cfg, loc)
	if rd == nil || rd.Source != SourceUnixTimestamp {
		t.Fatalf("got %v, want a Unix-timestamp-sourced date", rd)
	}
	want := time.Unix(1436617525, 0).In(loc)
	if !rd.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", rd.Time, want)
	}
}

func TestResolveFileName_UnixTimestampOutOfRange(t *testing.T) {
	cfg, patterns, loc := testConfig(t)
	// 10 digits, but below min_epoch (946684800 / 2000-01-01) -> not a timestamp.
	rd, _ := ResolveFileName("0123456789.jpg", patterns, cfg, loc)
	if rd != nil {
		t.Errorf("got %v, want nil (out of configured epoch range)", rd)
	}
}

func TestResolveAmbiguousDate_AllBranches(t *testing.T) {
	cfg, patterns, loc := testConfig(t)

	t.Run("a>12 means a=day,b=month", func(t *testing.T) {
		rd, _ := ResolveFileName("25-03-2020 10-00-00.jpg", patterns, cfg, loc)
		want := dt(2020, 3, 25, 10, 0, 0, loc)
		if rd == nil || !rd.Time.Equal(want) {
			t.Errorf("got %v, want %v", rd, want)
		}
	})

	t.Run("b>12 means a=month,b=day", func(t *testing.T) {
		rd, _ := ResolveFileName("11-13-2018 12-18-17.jpg", patterns, cfg, loc)
		want := dt(2018, 11, 13, 12, 18, 17, loc)
		if rd == nil || !rd.Time.Equal(want) {
			t.Errorf("got %v, want %v", rd, want)
		}
	})

	t.Run("both<=12 ambiguous, prefer DD-MM and warn", func(t *testing.T) {
		rd, warnings := ResolveFileName("05-06-2020 08-00-00.jpg", patterns, cfg, loc)
		want := dt(2020, 6, 5, 8, 0, 0, loc) // day=05, month=06 (European)
		if rd == nil || !rd.Time.Equal(want) {
			t.Errorf("got %v, want %v", rd, want)
		}
		foundWarning := false
		for _, w := range warnings {
			if w.Kind == WarnAmbiguousDate {
				foundWarning = true
			}
		}
		if !foundWarning {
			t.Error("expected a WarnAmbiguousDate warning")
		}
	})
}

func TestParseYear_TwoDigitThreshold(t *testing.T) {
	tests := []struct {
		yearStr   string
		threshold int
		wantYear  int
	}{
		{"00", 20, 2000},
		{"20", 20, 2020},
		{"21", 20, 1921},
		{"99", 20, 1999},
		{"2004", 20, 2004},
	}
	for _, tt := range tests {
		year, approx, ok := parseYear(tt.yearStr, tt.threshold)
		if !ok {
			t.Errorf("parseYear(%q, %d) not ok", tt.yearStr, tt.threshold)
			continue
		}
		if year != tt.wantYear {
			t.Errorf("parseYear(%q, %d) = %d, want %d", tt.yearStr, tt.threshold, year, tt.wantYear)
		}
		wantApprox := len(tt.yearStr) == 2
		if approx != wantApprox {
			t.Errorf("parseYear(%q, %d) approximated = %v, want %v", tt.yearStr, tt.threshold, approx, wantApprox)
		}
	}
}

// UC-11: folder statistics for mixed-date folders with no folder-level date.
func TestComputeFolderStats_UC11(t *testing.T) {
	dates := []time.Time{
		time.Date(2014, 12, 28, 13, 33, 38, 0, time.UTC),
		time.Date(2015, 8, 9, 18, 41, 41, 0, time.UTC),
	}
	stats := ComputeFolderStats(dates, 0.10)

	wantMin := time.Date(2014, 12, 28, 0, 0, 0, 0, time.UTC)
	wantMax := time.Date(2015, 8, 9, 0, 0, 0, 0, time.UTC)
	wantAvg := time.Date(2015, 4, 19, 0, 0, 0, 0, time.UTC)

	if !stats.Min.Equal(wantMin) {
		t.Errorf("Min = %v, want %v", stats.Min, wantMin)
	}
	if !stats.Max.Equal(wantMax) {
		t.Errorf("Max = %v, want %v", stats.Max, wantMax)
	}
	if stats.SpanDays != 224 {
		t.Errorf("SpanDays = %d, want 224", stats.SpanDays)
	}
	if stats.OffsetDays != 22 {
		t.Errorf("OffsetDays = %d, want 22", stats.OffsetDays)
	}
	if !stats.Avg.Equal(wantAvg) {
		t.Errorf("Avg = %v, want %v", stats.Avg, wantAvg)
	}
	if stats.MinClusterCount != 1 {
		t.Errorf("MinClusterCount = %d, want 1", stats.MinClusterCount)
	}
	if stats.MaxClusterCount != 1 {
		t.Errorf("MaxClusterCount = %d, want 1", stats.MaxClusterCount)
	}
	if stats.AvgClusterCount != 0 {
		t.Errorf("AvgClusterCount = %d, want 0", stats.AvgClusterCount)
	}
}

func TestDetectUnixTimestamp_RejectsNonNumeric(t *testing.T) {
	if _, ok := DetectUnixTimestamp("103_0335", 946684800, 2524608000, time.UTC); ok {
		t.Error("expected non-numeric stem to be rejected")
	}
}

func TestDetectUnixTimestamp_RejectsWrongLength(t *testing.T) {
	if _, ok := DetectUnixTimestamp("12345", 946684800, 2524608000, time.UTC); ok {
		t.Error("expected 5-digit stem to be rejected")
	}
}
