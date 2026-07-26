package exif

import (
	"fmt"
	"math"
	"os"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
)

// TagSet is the resolved metadata to persist for one file. Nil fields are
// left unwritten.
type TagSet struct {
	DateTimeOriginal *time.Time
	CreateDate       *time.Time
	ModifyDate       *time.Time
	GPSLatitude      *float64
	GPSLongitude     *float64
}

func (t TagSet) hasDate() bool {
	return t.DateTimeOriginal != nil || t.CreateDate != nil || t.ModifyDate != nil
}

func (t TagSet) hasCoordinates() bool {
	return t.GPSLatitude != nil && t.GPSLongitude != nil
}

func (t TagSet) empty() bool {
	return !t.hasDate() && !t.hasCoordinates()
}

// SidecarPath returns the XMP sidecar path for file: file + ".xmp".
func SidecarPath(file string) string {
	return file + ".xmp"
}

type Writer struct {
	runner Runner
}

func NewWriter(runner Runner) *Writer {
	return &Writer{runner: runner}
}

// Apply filters tags by writeMode (date/coordinates/both), then persists
// the result per persistMode (exif/sidecar/both). dryRun skips the actual
// exiftool invocation entirely — the runner is never called.
func (w *Writer) Apply(file string, tags TagSet, persistMode, writeMode string, dryRun bool) error {
	filtered := filterByWriteMode(tags, writeMode)
	if filtered.empty() {
		return nil
	}

	switch persistMode {
	case config.PersistModeExif:
		return w.WriteExif(file, filtered, dryRun)
	case config.PersistModeSidecar:
		return w.WriteSidecar(file, filtered, dryRun)
	case config.PersistModeBoth:
		if err := w.WriteExif(file, filtered, dryRun); err != nil {
			return err
		}
		return w.WriteSidecar(file, filtered, dryRun)
	default:
		return fmt.Errorf("unknown persist mode %q", persistMode)
	}
}

// WriteExif writes tags directly into file's own EXIF data via
// -overwrite_original (no _original backup files).
func (w *Writer) WriteExif(file string, tags TagSet, dryRun bool) error {
	args := buildTagArgs(tags)
	if len(args) == 0 || dryRun {
		return nil
	}
	args = append([]string{"-overwrite_original"}, args...)
	args = append(args, file)
	_, err := w.runner.Run(args)
	return err
}

// WriteSidecar writes tags into an XMP sidecar file next to file, leaving
// the original untouched. If the sidecar doesn't exist yet, it is created
// as an XMP export of file's current metadata with tags applied in the
// same pass (`-o sidecar ... file`); if it already exists, tags are
// applied directly to it in place.
func (w *Writer) WriteSidecar(file string, tags TagSet, dryRun bool) error {
	args := buildTagArgs(tags)
	if len(args) == 0 || dryRun {
		return nil
	}

	sidecar := SidecarPath(file)
	if _, err := os.Stat(sidecar); err == nil {
		args = append([]string{"-overwrite_original"}, args...)
		args = append(args, sidecar)
	} else {
		args = append([]string{"-o", sidecar}, args...)
		args = append(args, file)
	}
	_, err := w.runner.Run(args)
	return err
}

func filterByWriteMode(tags TagSet, writeMode string) TagSet {
	switch writeMode {
	case config.WriteModeDate:
		tags.GPSLatitude = nil
		tags.GPSLongitude = nil
	case config.WriteModeCoordinates:
		tags.DateTimeOriginal = nil
		tags.CreateDate = nil
		tags.ModifyDate = nil
	}
	return tags
}

func buildTagArgs(tags TagSet) []string {
	var args []string
	if tags.DateTimeOriginal != nil {
		args = append(args, "-DateTimeOriginal="+formatExifDateTime(*tags.DateTimeOriginal))
	}
	if tags.CreateDate != nil {
		args = append(args, "-CreateDate="+formatExifDateTime(*tags.CreateDate))
	}
	if tags.ModifyDate != nil {
		args = append(args, "-ModifyDate="+formatExifDateTime(*tags.ModifyDate))
	}
	if tags.hasCoordinates() {
		lat, lon := *tags.GPSLatitude, *tags.GPSLongitude
		args = append(args,
			fmt.Sprintf("-GPSLatitude=%f", math.Abs(lat)),
			"-GPSLatitudeRef="+latRef(lat),
			fmt.Sprintf("-GPSLongitude=%f", math.Abs(lon)),
			"-GPSLongitudeRef="+lonRef(lon),
		)
	}
	return args
}

func formatExifDateTime(t time.Time) string {
	return t.Format(exifTimeLayout)
}

func latRef(lat float64) string {
	if lat < 0 {
		return "S"
	}
	return "N"
}

func lonRef(lon float64) string {
	if lon < 0 {
		return "W"
	}
	return "E"
}
