// Package config loads and validates exif-batch's YAML configuration,
// merged with CLI flag overrides.
package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/viper"
)

// Config is the fully resolved configuration for a run, after merging the
// YAML file with any CLI flag overrides.
type Config struct {
	Exiftool struct {
		Path string `mapstructure:"path"`
	} `mapstructure:"exiftool"`

	Timezone  string `mapstructure:"timezone"`
	BatchSize int    `mapstructure:"batch_size"`

	Logging struct {
		File  string `mapstructure:"file"`
		Level string `mapstructure:"level"`
	} `mapstructure:"logging"`

	UnixTimestamp struct {
		MinEpoch int64 `mapstructure:"min_epoch"`
		MaxEpoch int64 `mapstructure:"max_epoch"`
	} `mapstructure:"unix_timestamp"`

	TwoDigitYearThreshold int `mapstructure:"two_digit_year_threshold"`

	SupportedExtensions struct {
		Images []string `mapstructure:"images"`
		Video  []string `mapstructure:"video"`
	} `mapstructure:"supported_extensions"`

	DatePatterns []DatePattern `mapstructure:"date_patterns"`

	FolderStatsOffsetPercent float64 `mapstructure:"folder_stats_offset_percent"`

	Inheritance struct {
		FolderDate  bool `mapstructure:"folder_date"`
		Coordinates bool `mapstructure:"coordinates"`
	} `mapstructure:"inheritance"`

	// PersistMode controls where resolved metadata is written: "exif",
	// "sidecar", or "both".
	PersistMode string `mapstructure:"persist_mode"`

	// WriteMode controls what metadata is written: "date", "coordinates",
	// or "both".
	WriteMode string `mapstructure:"write_mode"`

	// SkipCompleteExifFolders: if true, a folder is skipped entirely
	// (no prompts, no writes) when every one of its files already has
	// DateTimeOriginal set — there's nothing left to do there.
	SkipCompleteExifFolders bool `mapstructure:"skip_complete_exif_folders"`

	// DateDriftToleranceDays: how many days a folder's own resolved date
	// (own or inherited) may drift from its files' existing EXIF dates
	// before SkipCompleteExifFolders refuses to bypass the folder. Within
	// tolerance, the folder is still skipped silently as before; beyond
	// it, the folder is processed normally instead (so a misnamed/mixed
	// folder gets a human's attention rather than being silently passed
	// over).
	DateDriftToleranceDays int `mapstructure:"date_drift_tolerance_days"`

	// FolderFilter: a Go regex (RE2, unanchored/partial match like
	// date_patterns) tested against each folder's full path. Empty (the
	// default) processes every folder. Non-matching folders are still
	// walked (so inheritance keeps working) but are never shown, prompted
	// for, or written to — only folders whose path matches are processed.
	FolderFilter string `mapstructure:"folder_filter"`
}

// DatePattern is a single named regex pattern used by the date resolver.
// Capture groups are matched by name (year, month, day, hour, minute,
// second, or a/b for the ambiguous-date pattern).
type DatePattern struct {
	Name        string `mapstructure:"name"`
	Pattern     string `mapstructure:"pattern"`
	Description string `mapstructure:"description"`
}

const (
	PersistModeExif    = "exif"
	PersistModeSidecar = "sidecar"
	PersistModeBoth    = "both"

	WriteModeDate        = "date"
	WriteModeCoordinates = "coordinates"
	WriteModeBoth        = "both"
)

// Load reads the YAML config at path (merged over built-in defaults) and
// validates the result. A missing file at path is not an error — defaults
// alone are used — but any other read/parse error is returned.
func Load(path string) (*Config, error) {
	v := viper.New()
	setDefaults(v)

	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("reading config %q: %w", path, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config %q: %w", path, err)
	}

	if err := Validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}
