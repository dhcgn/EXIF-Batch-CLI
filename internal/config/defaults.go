package config

import "github.com/spf13/viper"

// defaultDatePatterns mirrors the recommended pattern order documented in
// docs/IMPLEMENTATION.md and exif-batch.example.yaml: most specific first,
// year-only last.
var defaultDatePatterns = []map[string]any{
	{
		"name":        "VID_IMG_prefix_datetime",
		"pattern":     `(?:VID|IMG)_(?P<year>\d{4})(?P<month>\d{2})(?P<day>\d{2})_(?P<hour>\d{2})(?P<minute>\d{2})(?P<second>\d{2})`,
		"description": "Video/image prefix with compact datetime",
	},
	{
		"name":        "compact_datetime",
		"pattern":     `(?P<year>\d{4})(?P<month>\d{2})(?P<day>\d{2})[_\s](?P<hour>\d{2})(?P<minute>\d{2})(?P<second>\d{2})`,
		"description": "Compact datetime like 20190301_192045",
	},
	{
		"name":        "iso_date_dot_time",
		"pattern":     `(?P<year>\d{4})-(?P<month>\d{2})-(?P<day>\d{2})\s+(?P<hour>\d{2})\.(?P<minute>\d{2})\.(?P<second>\d{2})`,
		"description": "ISO date with dot-separated time like 2009-06-11 11.13.25",
	},
	{
		"name":        "iso_date",
		"pattern":     `(?P<year>\d{4})-(?P<month>\d{2})-(?P<day>\d{2})`,
		"description": "ISO date like 2019-03-01",
	},
	{
		"name": "underscore_date",
		// Day is optional so a year+month-only folder name like
		// "1981_11 Farmhouse" resolves to 1981-11-01 instead of
		// falling all the way through to the year-only pattern
		// (1981-01-01). The day group is still preferred when present
		// (e.g. "2006_06_12"), since it's tried first by the regex engine.
		"pattern":     `(?P<year>\d{4})_(?P<month>\d{2})(?:_(?P<day>\d{2}))?`,
		"description": "Underscore date like 2006_06_12, or underscore year-month like 1981_11",
	},
	{
		"name":        "ambiguous_date_dash_time",
		"pattern":     `(?P<a>\d{1,2})-(?P<b>\d{1,2})-(?P<year>\d{4})\s+(?P<hour>\d{1,2})-(?P<minute>\d{1,2})-(?P<second>\d{1,2})`,
		"description": "Ambiguous dd-mm-yyyy or mm-dd-yyyy with dash time",
	},
	{
		"name":        "european_short_dot",
		"pattern":     `(?P<day>\d{1,2})\.(?P<month>\d{1,2})\.(?P<year>\d{2,4})`,
		"description": "European short date with dots like 6.8.04 or 06.08.2004",
	},
	{
		"name":        "sparse_dash_date",
		"pattern":     `(?P<day>\d{1,2})-(?P<month>\d{1,2})-(?P<year>\d{2})\b`,
		"description": "Sparse date with dashes like 1-2-05",
	},
	{
		"name": "year_only",
		// Go's regexp \b treats '_' as a word character, so a plain \b
		// boundary would miss "1994_Camping" (underscore right after the
		// year). Require a non-digit (or string edge) on each side instead
		// — RE2 has no lookaround, so the boundary chars are captured into
		// the match rather than asserted.
		"pattern":     `(?:^|\D)(?P<year>(?:19|20)\d{2})(?:\D|$)`,
		"description": "Year only like 1994 or 2013. Set to January 1st.",
	},
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("exiftool.path", "exiftool")
	v.SetDefault("timezone", "Europe/Berlin")
	v.SetDefault("batch_size", 10)
	v.SetDefault("logging.file", "exif-batch.log")
	v.SetDefault("logging.level", "info")
	v.SetDefault("unix_timestamp.min_epoch", int64(946684800))
	v.SetDefault("unix_timestamp.max_epoch", int64(2524608000))
	v.SetDefault("two_digit_year_threshold", 20)
	v.SetDefault("supported_extensions.images", []string{
		".jpg", ".jpeg", ".tiff", ".tif", ".png", ".heic", ".heif", ".webp",
		".dng", ".cr2", ".cr3", ".nef", ".arw", ".orf", ".rw2", ".pef", ".srw",
	})
	v.SetDefault("supported_extensions.video", []string{
		".mp4", ".mov", ".avi", ".mkv", ".m4v", ".3gp", ".mts", ".m2ts",
	})
	v.SetDefault("date_patterns", defaultDatePatterns)
	v.SetDefault("folder_stats_offset_percent", 0.10)
	v.SetDefault("inheritance.folder_date", false)
	v.SetDefault("inheritance.coordinates", false)
	v.SetDefault("persist_mode", PersistModeExif)
	v.SetDefault("write_mode", WriteModeBoth)
	v.SetDefault("skip_complete_exif_folders", false)
	v.SetDefault("date_drift_tolerance_days", 1)
	v.SetDefault("folder_filter", "")
}
