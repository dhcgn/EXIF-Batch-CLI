package exif

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
)

type fakeRunner struct {
	calls [][]string
	err   error
}

func (f *fakeRunner) Run(args []string) ([]byte, error) {
	f.calls = append(f.calls, args)
	if f.err != nil {
		return nil, f.err
	}
	return []byte("[]"), nil
}

func sampleTags() TagSet {
	d := time.Date(2019, 3, 1, 19, 20, 45, 0, time.UTC)
	lat, lon := 12.3456, 65.4321
	return TagSet{DateTimeOriginal: &d, CreateDate: &d, ModifyDate: &d, GPSLatitude: &lat, GPSLongitude: &lon}
}

func containsArg(args []string, prefix string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return true
		}
	}
	return false
}

func TestWriteExif_BuildsExpectedArgs(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.WriteExif("photo.jpg", sampleTags(), false); err != nil {
		t.Fatalf("WriteExif() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 runner call, got %d", len(fr.calls))
	}
	args := fr.calls[0]
	if !containsArg(args, "-overwrite_original") {
		t.Error("expected -overwrite_original")
	}
	if !containsArg(args, "-DateTimeOriginal=2019:03:01 19:20:45") {
		t.Errorf("missing DateTimeOriginal arg, got %v", args)
	}
	if !containsArg(args, "-GPSLatitudeRef=N") {
		t.Errorf("missing GPSLatitudeRef=N, got %v", args)
	}
	if !containsArg(args, "-GPSLongitudeRef=E") {
		t.Errorf("missing GPSLongitudeRef=E, got %v", args)
	}
	if args[len(args)-1] != "photo.jpg" {
		t.Errorf("expected last arg to be target file, got %v", args)
	}
}

func TestWriteExif_NegativeCoordinates(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)
	lat, lon := -33.8688, -70.6483 // southern/western hemisphere
	tags := TagSet{GPSLatitude: &lat, GPSLongitude: &lon}

	if err := w.WriteExif("photo.jpg", tags, false); err != nil {
		t.Fatalf("WriteExif() error = %v", err)
	}
	args := fr.calls[0]
	if !containsArg(args, "-GPSLatitudeRef=S") {
		t.Errorf("expected GPSLatitudeRef=S, got %v", args)
	}
	if !containsArg(args, "-GPSLongitudeRef=W") {
		t.Errorf("expected GPSLongitudeRef=W, got %v", args)
	}
	if containsArg(args, "-GPSLatitude=-") {
		t.Errorf("expected absolute-value latitude, got %v", args)
	}
}

func TestWriteExif_DryRunNeverCallsRunner(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.WriteExif("photo.jpg", sampleTags(), true); err != nil {
		t.Fatalf("WriteExif() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no runner calls in dry-run, got %d", len(fr.calls))
	}
}

func TestWriteExif_EmptyTagsSkipsRunner(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.WriteExif("photo.jpg", TagSet{}, false); err != nil {
		t.Fatalf("WriteExif() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no runner calls for empty tag set, got %d", len(fr.calls))
	}
}

func TestWriteSidecar_CreatesNewSidecarWithDashO(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/photo.jpg"
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.WriteSidecar(file, sampleTags(), false); err != nil {
		t.Fatalf("WriteSidecar() error = %v", err)
	}
	if len(fr.calls) != 1 {
		t.Fatalf("expected 1 runner call, got %d", len(fr.calls))
	}
	args := fr.calls[0]
	if args[0] != "-o" || args[1] != SidecarPath(file) {
		t.Errorf("expected -o %s as first args, got %v", SidecarPath(file), args)
	}
	if args[len(args)-1] != file {
		t.Errorf("expected source file as last arg, got %v", args)
	}
}

func TestWriteSidecar_UpdatesExistingSidecarInPlace(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/photo.jpg"
	sidecar := SidecarPath(file)
	if err := os.WriteFile(sidecar, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.WriteSidecar(file, sampleTags(), false); err != nil {
		t.Fatalf("WriteSidecar() error = %v", err)
	}
	args := fr.calls[0]
	if !containsArg(args, "-overwrite_original") {
		t.Errorf("expected -overwrite_original when updating existing sidecar, got %v", args)
	}
	if args[len(args)-1] != sidecar {
		t.Errorf("expected sidecar as target, got %v", args)
	}
}

func TestApply_WriteModeDateFiltersCoordinates(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.Apply("photo.jpg", sampleTags(), config.PersistModeExif, config.WriteModeDate, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	args := fr.calls[0]
	if containsArg(args, "-GPSLatitude=") {
		t.Errorf("write_mode=date should exclude GPS args, got %v", args)
	}
	if !containsArg(args, "-DateTimeOriginal=") {
		t.Errorf("write_mode=date should include date args, got %v", args)
	}
}

func TestApply_WriteModeCoordinatesFiltersDate(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.Apply("photo.jpg", sampleTags(), config.PersistModeExif, config.WriteModeCoordinates, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	args := fr.calls[0]
	if containsArg(args, "-DateTimeOriginal=") {
		t.Errorf("write_mode=coordinates should exclude date args, got %v", args)
	}
	if !containsArg(args, "-GPSLatitude=") {
		t.Errorf("write_mode=coordinates should include GPS args, got %v", args)
	}
}

func TestApply_PersistModeBothCallsRunnerTwice(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/photo.jpg"
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.Apply(file, sampleTags(), config.PersistModeBoth, config.WriteModeBoth, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if len(fr.calls) != 2 {
		t.Fatalf("expected 2 runner calls (exif + sidecar), got %d", len(fr.calls))
	}
	if fr.calls[0][len(fr.calls[0])-1] != file {
		t.Errorf("first call should target the file itself, got %v", fr.calls[0])
	}
}

func TestApply_DryRunNeverCallsRunner(t *testing.T) {
	fr := &fakeRunner{}
	w := NewWriter(fr)

	if err := w.Apply("photo.jpg", sampleTags(), config.PersistModeBoth, config.WriteModeBoth, true); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if len(fr.calls) != 0 {
		t.Errorf("expected no runner calls in dry-run, got %d", len(fr.calls))
	}
}
