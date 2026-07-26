package config

import (
	"fmt"
	"regexp"
	"time"
)

func Validate(cfg *Config) error {
	switch cfg.PersistMode {
	case PersistModeExif, PersistModeSidecar, PersistModeBoth:
	default:
		return fmt.Errorf("invalid persist_mode %q: must be one of %q, %q, %q", cfg.PersistMode, PersistModeExif, PersistModeSidecar, PersistModeBoth)
	}

	switch cfg.WriteMode {
	case WriteModeDate, WriteModeCoordinates, WriteModeBoth:
	default:
		return fmt.Errorf("invalid write_mode %q: must be one of %q, %q, %q", cfg.WriteMode, WriteModeDate, WriteModeCoordinates, WriteModeBoth)
	}

	if _, err := time.LoadLocation(cfg.Timezone); err != nil {
		return fmt.Errorf("invalid timezone %q: %w", cfg.Timezone, err)
	}

	if cfg.BatchSize <= 0 {
		return fmt.Errorf("batch_size must be positive, got %d", cfg.BatchSize)
	}

	if cfg.UnixTimestamp.MinEpoch >= cfg.UnixTimestamp.MaxEpoch {
		return fmt.Errorf("unix_timestamp.min_epoch (%d) must be less than max_epoch (%d)", cfg.UnixTimestamp.MinEpoch, cfg.UnixTimestamp.MaxEpoch)
	}

	if cfg.DateDriftToleranceDays < 0 {
		return fmt.Errorf("date_drift_tolerance_days must not be negative, got %d", cfg.DateDriftToleranceDays)
	}

	for _, p := range cfg.DatePatterns {
		if p.Name == "" || p.Pattern == "" {
			return fmt.Errorf("date_patterns entry %+v: name and pattern are required", p)
		}
	}

	if cfg.FolderFilter != "" {
		if _, err := regexp.Compile(cfg.FolderFilter); err != nil {
			return fmt.Errorf("invalid folder_filter regex %q: %w", cfg.FolderFilter, err)
		}
	}

	return nil
}
