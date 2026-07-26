package exif

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"
)

const exifTimeLayout = "2006:01:02 15:04:05"

// EXIFData is the subset of existing metadata tags exif-batch cares about.
type EXIFData struct {
	DateTimeOriginal *time.Time
	CreateDate       *time.Time
	ModifyDate       *time.Time
	GPSLatitude      *float64
	GPSLongitude     *float64
}

// HasDate reports whether any date tag is already present.
func (d EXIFData) HasDate() bool {
	return d.DateTimeOriginal != nil
}

type Reader struct {
	runner Runner
}

func NewReader(runner Runner) *Reader {
	return &Reader{runner: runner}
}

// ReadFolder batch-reads existing tags for every file directly inside
// folderPath — not recursive. The scanner walks subfolders itself and
// calls ReadFolder once per folder (one exiftool invocation per folder,
// per docs/ARCHITECTURE.md's "Key Design Decisions"), so recursing here
// too would re-read nested files redundantly. Returns a map keyed by base
// file name (exiftool reports SourceFile with forward slashes even on
// Windows, so callers would otherwise have to normalize path separators
// themselves; base-name keying is unambiguous since results are always
// scoped to a single folder).
func (r *Reader) ReadFolder(folderPath string) (map[string]EXIFData, error) {
	out, err := r.runner.Run([]string{
		"-json",
		"-n", // numeric output: GPS as plain decimal degrees, not DMS strings
		"-DateTimeOriginal", "-CreateDate", "-ModifyDate",
		"-GPSLatitude", "-GPSLongitude",
		folderPath,
	})
	if err != nil {
		return nil, err
	}

	var raw []map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parsing exiftool JSON output: %w", err)
	}

	result := make(map[string]EXIFData, len(raw))
	for _, entry := range raw {
		sourceFile, _ := entry["SourceFile"].(string)
		if sourceFile == "" {
			continue
		}
		result[filepath.Base(sourceFile)] = parseEXIFEntry(entry)
	}
	return result, nil
}

func parseEXIFEntry(entry map[string]any) EXIFData {
	var data EXIFData
	if t, ok := parseExifTime(entry["DateTimeOriginal"]); ok {
		data.DateTimeOriginal = &t
	}
	if t, ok := parseExifTime(entry["CreateDate"]); ok {
		data.CreateDate = &t
	}
	if t, ok := parseExifTime(entry["ModifyDate"]); ok {
		data.ModifyDate = &t
	}
	if v, ok := entry["GPSLatitude"].(float64); ok {
		data.GPSLatitude = &v
	}
	if v, ok := entry["GPSLongitude"].(float64); ok {
		data.GPSLongitude = &v
	}
	return data
}

func parseExifTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(exifTimeLayout, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
