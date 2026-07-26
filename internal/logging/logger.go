// Package logging sets up exif-batch's structured JSON logger
// (docs/IMPLEMENTATION.md "Logging Specification").
package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Event names for the msg field, per docs/IMPLEMENTATION.md.
const (
	EventExifWritten           = "exif_written"
	EventExifSkipped           = "exif_skipped"
	EventExifOverride          = "exif_override"
	EventExifError             = "exif_error"
	EventDateConflict          = "date_conflict"
	EventYearApproximated      = "year_approximated"
	EventYearOnly              = "year_only"
	EventUnixTimestampDetected = "unix_timestamp_detected"
	EventNoDateFound           = "no_date_found"
	EventFolderStatistics      = "folder_statistics"
	EventDryRunPreview         = "dry_run_preview"
	EventFileUnsupported       = "file_unsupported"
	// EventSidecarWritten: an XMP sidecar file was created/updated
	// (persist_mode "sidecar" or "both").
	EventSidecarWritten = "sidecar_written"
	// EventFolderDateOutOfRange: a folder that skip_complete_exif_folders
	// would otherwise bypass has a resolved folder date that drifts more
	// than date_drift_tolerance_days from its files' existing EXIF dates
	// — a sign the folder was misnamed, or its files carry EXIF from a
	// different shoot/scan than the folder name suggests. The folder is
	// NOT bypassed in this case; it's processed normally instead.
	EventFolderDateOutOfRange = "folder_date_out_of_range"
	// EventFolderPendingCoordinates: a folder that skip_complete_exif_folders
	// would otherwise bypass has a resolved coordinate (own or inherited
	// coordinate-hint.yaml) that write_mode says should be written — the
	// folder is NOT bypassed, since files may still need their GPS tags
	// written even though every file already has a date-taken.
	EventFolderPendingCoordinates = "folder_pending_coordinates"
	// EventCoordinatesWritten: GPS coordinates were written to a file
	// whose date was left untouched (already correct, or nothing to
	// override with) — see cmd/pipeline.go's writeCoordinatesOnly.
	EventCoordinatesWritten = "coordinates_written"
)

// New opens (creating/appending) the log file at path and returns a JSON
// slog.Logger writing to it, plus a close function the caller must defer.
// An empty path defaults to "exif-batch.log" next to the running
// executable, per docs/README.md.
func New(path, level string) (*slog.Logger, func() error, error) {
	if path == "" {
		path = defaultLogPath()
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, err
	}

	handler := slog.NewJSONHandler(f, &slog.HandlerOptions{Level: parseLevel(level)})
	return slog.New(handler), f.Close, nil
}

// NewWithWriter is New but writes to an arbitrary io.Writer instead of a
// file — used by tests and callers that don't want file I/O.
func NewWithWriter(w io.Writer, level string) *slog.Logger {
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: parseLevel(level)})
	return slog.New(handler)
}

func defaultLogPath() string {
	exePath, err := os.Executable()
	if err != nil {
		return "exif-batch.log"
	}
	return filepath.Join(filepath.Dir(exePath), "exif-batch.log")
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
