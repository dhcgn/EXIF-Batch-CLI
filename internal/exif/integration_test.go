package exif

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// findRealExiftool resolves a real exiftool binary to test against, in
// order: EXIFTOOL_PATH env var, PATH, then the known local install on this
// dev machine. Tests using it are skipped (not failed) if none is found,
// so CI (no exiftool installed) stays green while this still exercises the
// real binary during local development.
func findRealExiftool(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("EXIFTOOL_PATH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("exiftool"); err == nil {
		return p
	}
	const knownLocalPath = `C:\tools\exiftool-13.58_64\exiftool.exe`
	if _, err := os.Stat(knownLocalPath); err == nil {
		return knownLocalPath
	}
	t.Skip("no real exiftool binary found (EXIFTOOL_PATH, PATH, or known local install) — skipping integration test")
	return ""
}

func copyFixture(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "sample.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "sample.jpg")
	if err := os.WriteFile(dst, src, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestIntegration_WriteExifThenReadBack(t *testing.T) {
	exiftoolPath := findRealExiftool(t)
	runner := NewExecRunner(exiftoolPath)
	file := copyFixture(t)

	want := time.Date(2019, 3, 1, 19, 20, 45, 0, time.UTC)
	lat, lon := 12.3456, 65.4321
	tags := TagSet{DateTimeOriginal: &want, GPSLatitude: &lat, GPSLongitude: &lon}

	w := NewWriter(runner)
	if err := w.WriteExif(file, tags, false); err != nil {
		t.Fatalf("WriteExif() error = %v", err)
	}

	r := NewReader(runner)
	folder := filepath.Dir(file)
	result, err := r.ReadFolder(folder)
	if err != nil {
		t.Fatalf("ReadFolder() error = %v", err)
	}

	data, ok := result[filepath.Base(file)]
	got := &data
	if !ok {
		t.Fatalf("did not find %s in ReadFolder() results: %v", file, result)
	}
	if got.DateTimeOriginal == nil || !got.DateTimeOriginal.Equal(want) {
		t.Errorf("DateTimeOriginal = %v, want %v", got.DateTimeOriginal, want)
	}
	if got.GPSLatitude == nil || *got.GPSLatitude != lat {
		t.Errorf("GPSLatitude = %v, want %v", got.GPSLatitude, lat)
	}
}

func TestIntegration_WriteSidecarLeavesOriginalUntouched(t *testing.T) {
	exiftoolPath := findRealExiftool(t)
	runner := NewExecRunner(exiftoolPath)
	file := copyFixture(t)

	originalBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	want := time.Date(2020, 6, 15, 10, 30, 0, 0, time.UTC)
	tags := TagSet{DateTimeOriginal: &want}

	w := NewWriter(runner)
	if err := w.WriteSidecar(file, tags, false); err != nil {
		t.Fatalf("WriteSidecar() error = %v", err)
	}

	sidecar := SidecarPath(file)
	if _, err := os.Stat(sidecar); err != nil {
		t.Fatalf("expected sidecar file to exist: %v", err)
	}

	afterBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(originalBytes) != string(afterBytes) {
		t.Error("original file bytes changed after WriteSidecar — original must be untouched")
	}

	r := NewReader(runner)
	result, err := r.ReadFolder(filepath.Dir(sidecar))
	if err != nil {
		t.Fatalf("ReadFolder() error = %v", err)
	}
	data, ok := result[filepath.Base(sidecar)]
	got := &data
	if !ok {
		t.Fatalf("did not find sidecar %s in ReadFolder() results: %v", sidecar, result)
	}
	if got.DateTimeOriginal == nil || !got.DateTimeOriginal.Equal(want) {
		t.Errorf("sidecar DateTimeOriginal = %v, want %v", got.DateTimeOriginal, want)
	}
}
