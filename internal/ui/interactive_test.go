package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestPrintLegend_ExplainsBatchScope(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader(""), &out)
	u.PrintLegend()

	got := out.String()
	for _, want := range []string{"[A]ccept batch", "[S]kip batch", "[O]verride batch", "[D]folder date batch", "[D]folder date", "[X]Skip folder", "batch of files just printed above it"} {
		if !strings.Contains(got, want) {
			t.Errorf("legend missing %q, got:\n%s", want, got)
		}
	}
}

func TestPromptBatchAction_ValidChoices(t *testing.T) {
	tests := map[string]BatchAction{
		"a\n": ActionAcceptBatch,
		"S\n": ActionSkipBatch,
		"f\n": ActionFileByFile,
		"O\n": ActionOverrideBatch,
		"d\n": ActionFolderDateBatch,
		"x\n": ActionSkipFolder,
		"q\n": ActionQuit,
	}
	for input, want := range tests {
		var out bytes.Buffer
		u := New(strings.NewReader(input), &out)
		got, err := u.PromptBatchAction()
		if err != nil {
			t.Fatalf("input %q: PromptBatchAction() error = %v", input, err)
		}
		if got != want {
			t.Errorf("input %q: got %v, want %v", input, got, want)
		}
	}
}

func TestPromptBatchAction_ReprompsOnInvalid(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("bogus\nQ\n"), &out)
	got, err := u.PromptBatchAction()
	if err != nil {
		t.Fatalf("PromptBatchAction() error = %v", err)
	}
	if got != ActionQuit {
		t.Errorf("got %v, want ActionQuit", got)
	}
	if !strings.Contains(out.String(), "Unrecognized choice") {
		t.Error("expected a re-prompt message for invalid input")
	}
}

func TestPromptFileDecision(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("y\n"), &out)
	got, err := u.PromptFileDecision()
	if err != nil {
		t.Fatalf("PromptFileDecision() error = %v", err)
	}
	if got != FileYes {
		t.Errorf("got %v, want FileYes", got)
	}
}

func TestPromptFileDecision_SkipFolder(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("x\n"), &out)
	got, err := u.PromptFileDecision()
	if err != nil {
		t.Fatalf("PromptFileDecision() error = %v", err)
	}
	if got != FileSkipFolder {
		t.Errorf("got %v, want FileSkipFolder", got)
	}
}

func TestPromptFileDecision_UseFolderDate(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("d\n"), &out)
	got, err := u.PromptFileDecision()
	if err != nil {
		t.Fatalf("PromptFileDecision() error = %v", err)
	}
	if got != FileUseFolderDate {
		t.Errorf("got %v, want FileUseFolderDate", got)
	}
}

func TestPromptExistingFileDecision_UseFolderDate(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("d\n"), &out)
	got, err := u.PromptExistingFileDecision()
	if err != nil {
		t.Fatalf("PromptExistingFileDecision() error = %v", err)
	}
	if got != ExistingUseFolderDate {
		t.Errorf("got %v, want ExistingUseFolderDate", got)
	}
}

func TestPromptExistingFileDecision(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("o\n"), &out)
	got, err := u.PromptExistingFileDecision()
	if err != nil {
		t.Fatalf("PromptExistingFileDecision() error = %v", err)
	}
	if got != ExistingOverride {
		t.Errorf("got %v, want ExistingOverride", got)
	}
}

func TestPromptExistingFileDecision_SkipFolder(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("x\n"), &out)
	got, err := u.PromptExistingFileDecision()
	if err != nil {
		t.Fatalf("PromptExistingFileDecision() error = %v", err)
	}
	if got != ExistingSkipFolder {
		t.Errorf("got %v, want ExistingSkipFolder", got)
	}
}

func TestParseManualDate(t *testing.T) {
	loc := time.UTC
	tests := []struct {
		input  string
		wantOK bool
		want   time.Time
	}{
		{"2019-03-01 15:00:00", true, time.Date(2019, 3, 1, 15, 0, 0, 0, loc)},
		{"2019-03-01", true, time.Date(2019, 3, 1, 0, 0, 0, 0, loc)},
		{"not a date", false, time.Time{}},
		{"2019/03/01", false, time.Time{}},
	}
	for _, tt := range tests {
		got, ok := ParseManualDate(tt.input, loc)
		if ok != tt.wantOK {
			t.Errorf("ParseManualDate(%q) ok = %v, want %v", tt.input, ok, tt.wantOK)
			continue
		}
		if ok && !got.Equal(tt.want) {
			t.Errorf("ParseManualDate(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestPromptManualDate_RepromptsOnInvalid(t *testing.T) {
	var out bytes.Buffer
	u := New(strings.NewReader("garbage\n2020-01-01\n"), &out)
	got, err := u.PromptManualDate(time.UTC)
	if err != nil {
		t.Fatalf("PromptManualDate() error = %v", err)
	}
	want := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
