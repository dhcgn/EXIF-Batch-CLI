package exif

import (
	"testing"
	"time"
)

type staticRunner struct {
	out []byte
	err error
}

func (s *staticRunner) Run(args []string) ([]byte, error) {
	return s.out, s.err
}

func TestReadFolder_ParsesJSON(t *testing.T) {
	json := `[
		{
			"SourceFile": "/photos/IMG_0001.JPG",
			"DateTimeOriginal": "2019:03:01 19:20:45",
			"GPSLatitude": 12.3456,
			"GPSLongitude": 65.4321
		},
		{
			"SourceFile": "/photos/IMG_0002.JPG"
		}
	]`
	r := NewReader(&staticRunner{out: []byte(json)})

	result, err := r.ReadFolder("/photos")
	if err != nil {
		t.Fatalf("ReadFolder() error = %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(result))
	}

	first := result["IMG_0001.JPG"]
	if !first.HasDate() {
		t.Error("expected IMG_0001.JPG to have a date")
	}
	want := time.Date(2019, 3, 1, 19, 20, 45, 0, time.UTC)
	if first.DateTimeOriginal == nil || !first.DateTimeOriginal.Equal(want) {
		t.Errorf("DateTimeOriginal = %v, want %v", first.DateTimeOriginal, want)
	}
	if first.GPSLatitude == nil || *first.GPSLatitude != 12.3456 {
		t.Errorf("GPSLatitude = %v, want 12.3456", first.GPSLatitude)
	}

	second := result["IMG_0002.JPG"]
	if second.HasDate() {
		t.Error("expected IMG_0002.JPG to have no date")
	}
}

func TestReadFolder_RunnerError(t *testing.T) {
	r := NewReader(&staticRunner{err: errBoom})
	if _, err := r.ReadFolder("/photos"); err == nil {
		t.Error("expected an error to propagate from the runner")
	}
}

var errBoom = &testErr{"boom"}

type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }
