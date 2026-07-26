package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_DefaultsWhenFileMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Timezone != "Europe/Berlin" {
		t.Errorf("Timezone = %q, want Europe/Berlin", cfg.Timezone)
	}
	if cfg.BatchSize != 10 {
		t.Errorf("BatchSize = %d, want 10", cfg.BatchSize)
	}
	if cfg.PersistMode != PersistModeExif {
		t.Errorf("PersistMode = %q, want %q", cfg.PersistMode, PersistModeExif)
	}
	if cfg.WriteMode != WriteModeBoth {
		t.Errorf("WriteMode = %q, want %q", cfg.WriteMode, WriteModeBoth)
	}
	if cfg.Inheritance.FolderDate || cfg.Inheritance.Coordinates {
		t.Errorf("Inheritance defaults should be false, got %+v", cfg.Inheritance)
	}
	if cfg.SkipCompleteExifFolders {
		t.Error("SkipCompleteExifFolders default should be false")
	}
	if cfg.FolderFilter != "" {
		t.Errorf("FolderFilter default should be empty, got %q", cfg.FolderFilter)
	}
	if cfg.DateDriftToleranceDays != 1 {
		t.Errorf("DateDriftToleranceDays = %d, want default 1", cfg.DateDriftToleranceDays)
	}
	if len(cfg.DatePatterns) == 0 {
		t.Error("expected default date_patterns to be populated")
	}
}

func TestLoad_YAMLOverridesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exif-batch.yaml")
	yaml := `
timezone: "America/New_York"
batch_size: 5
persist_mode: "sidecar"
write_mode: "date"
skip_complete_exif_folders: true
date_drift_tolerance_days: 3
folder_filter: "2019-03"
inheritance:
  folder_date: true
  coordinates: true
`
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York", cfg.Timezone)
	}
	if cfg.BatchSize != 5 {
		t.Errorf("BatchSize = %d, want 5", cfg.BatchSize)
	}
	if cfg.PersistMode != "sidecar" {
		t.Errorf("PersistMode = %q, want sidecar", cfg.PersistMode)
	}
	if cfg.WriteMode != "date" {
		t.Errorf("WriteMode = %q, want date", cfg.WriteMode)
	}
	if !cfg.Inheritance.FolderDate || !cfg.Inheritance.Coordinates {
		t.Errorf("Inheritance = %+v, want both true", cfg.Inheritance)
	}
	if !cfg.SkipCompleteExifFolders {
		t.Error("SkipCompleteExifFolders = false, want true")
	}
	if cfg.FolderFilter != "2019-03" {
		t.Errorf("FolderFilter = %q, want 2019-03", cfg.FolderFilter)
	}
	if cfg.DateDriftToleranceDays != 3 {
		t.Errorf("DateDriftToleranceDays = %d, want 3", cfg.DateDriftToleranceDays)
	}
	// Untouched keys should still fall back to defaults.
	if cfg.TwoDigitYearThreshold != 20 {
		t.Errorf("TwoDigitYearThreshold = %d, want default 20", cfg.TwoDigitYearThreshold)
	}
}

func TestLoad_InvalidPersistMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exif-batch.yaml")
	if err := os.WriteFile(path, []byte(`persist_mode: "bogus"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected error for invalid persist_mode, got nil")
	}
}

func TestLoad_InvalidWriteMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exif-batch.yaml")
	if err := os.WriteFile(path, []byte(`write_mode: "bogus"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected error for invalid write_mode, got nil")
	}
}

func TestLoad_InvalidTimezone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exif-batch.yaml")
	if err := os.WriteFile(path, []byte(`timezone: "Not/AZone"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected error for invalid timezone, got nil")
	}
}

func TestValidate_BatchSizeMustBePositive(t *testing.T) {
	cfg := &Config{PersistMode: PersistModeExif, WriteMode: WriteModeBoth, Timezone: "UTC", BatchSize: 0}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for zero batch size, got nil")
	}
}

func TestLoad_InvalidFolderFilterRegex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exif-batch.yaml")
	if err := os.WriteFile(path, []byte(`folder_filter: "["`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected error for invalid folder_filter regex, got nil")
	}
}

func TestValidate_DateDriftToleranceDaysMustNotBeNegative(t *testing.T) {
	cfg := &Config{PersistMode: PersistModeExif, WriteMode: WriteModeBoth, Timezone: "UTC", BatchSize: 1, DateDriftToleranceDays: -1}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for negative date_drift_tolerance_days, got nil")
	}
}
