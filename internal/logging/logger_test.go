package logging

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNew_WritesJSONToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exif-batch.log")
	logger, closeFn, err := New(path, "info")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer closeFn()

	logger.Info(EventExifWritten, "file", "photo.jpg", "source", "filename", "dry_run", false)

	if err := closeFn(); err != nil {
		t.Fatalf("close error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatalf("log line is not valid JSON: %v\n%s", err, data)
	}
	if entry["msg"] != EventExifWritten {
		t.Errorf("msg = %v, want %v", entry["msg"], EventExifWritten)
	}
	if entry["file"] != "photo.jpg" {
		t.Errorf("file = %v, want photo.jpg", entry["file"])
	}
}

func TestNewWithWriter_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := NewWithWriter(&buf, "warn")

	logger.Debug("should be filtered")
	logger.Info("should be filtered too")
	logger.Warn(EventDateConflict, "file", "x.jpg")

	out := buf.String()
	if bytes.Contains(buf.Bytes(), []byte("should be filtered")) {
		t.Errorf("expected debug/info lines to be filtered out, got: %s", out)
	}
	if !bytes.Contains(buf.Bytes(), []byte(EventDateConflict)) {
		t.Errorf("expected warn line to be present, got: %s", out)
	}
}
