package coordinates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_NoHintFile(t *testing.T) {
	dir := t.TempDir()
	coord, warn, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if coord != nil || warn != nil {
		t.Errorf("Load() = (%v, %v), want (nil, nil) for missing file", coord, warn)
	}
}

func TestLoad_ValidHint(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "latitude: 12.3456\nlongitude: 65.4321\n")

	coord, warn, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if warn != nil {
		t.Errorf("unexpected warning: %v", warn)
	}
	if coord == nil {
		t.Fatal("Load() = nil, want a coordinate")
	}
	if coord.Latitude != 12.3456 || coord.Longitude != 65.4321 {
		t.Errorf("coord = %+v, want {12.3456 65.4321}", coord)
	}
}

func TestLoad_MissingLongitude(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "latitude: 12.3456\n")

	coord, warn, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if coord != nil {
		t.Errorf("coord = %+v, want nil", coord)
	}
	if warn == nil {
		t.Error("expected a warning for missing longitude")
	}
}

func TestLoad_Malformed(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "not: [valid: yaml: at all")

	coord, warn, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if coord != nil {
		t.Errorf("coord = %+v, want nil", coord)
	}
	if warn == nil {
		t.Error("expected a warning for malformed YAML")
	}
}

func write(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, HintFileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
