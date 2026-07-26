package ui

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"
)

// BatchAction is the user's choice from the batch-level menu.
type BatchAction int

const (
	// ActionAcceptBatch, ActionSkipBatch, ActionOverrideBatch, and
	// ActionFolderDateBatch apply only to the currently displayed batch,
	// never the whole folder — a folder with more files than batch_size
	// shows another batch prompt afterward.
	ActionAcceptBatch BatchAction = iota
	ActionSkipBatch
	ActionFileByFile
	ActionOverrideBatch
	// ActionFolderDateBatch: the batch-level equivalent of [D]folder date
	// in the file-by-file menu — writes the folder's own resolved date to
	// every file in the batch, regardless of what's currently proposed
	// (filename, EXIF, or nothing), so switching an entire batch from
	// "filename date" to "folder date" doesn't require going file-by-file.
	ActionFolderDateBatch
	ActionSkipFolder
	ActionQuit
)

// FileAction is the user's choice for a single file with no existing EXIF.
type FileAction int

const (
	FileYes FileAction = iota
	FileNo
	FileEdit
	// FileUseFolderDate: use the folder's own resolved date for this file
	// specifically, regardless of what's currently proposed (e.g. the
	// filename's date is known to be wrong — a scan date, not the photo
	// date). A shortcut for the common case that would otherwise require
	// manually typing the folder's date into [E]dit.
	FileUseFolderDate
	FileSkipFolder
	FileQuit
)

// ExistingFileAction is the user's choice for a file that already has EXIF.
type ExistingFileAction int

const (
	ExistingKeep ExistingFileAction = iota
	ExistingOverride
	ExistingEdit
	// ExistingUseFolderDate: override with the folder's own resolved date
	// specifically (see FileUseFolderDate).
	ExistingUseFolderDate
	ExistingSkipFolder
	ExistingQuit
)

// UI drives interactive prompts over an arbitrary reader/writer pair, so
// tests can simulate a terminal session without a real one.
type UI struct {
	in  *bufio.Reader
	out io.Writer
}

func New(in io.Reader, out io.Writer) *UI {
	return &UI{in: bufio.NewReader(in), out: out}
}

// legendText explains every prompt option once, up front, so the meaning
// and scope of each key (in particular that A/S/O apply only to the
// currently displayed batch, not the whole folder) is clear before the
// user hits their first prompt.
const legendText = `Interactive prompts:
  Batch menu (applies only to the batch of files just printed above it):
    [A]ccept batch    - write the proposed date to every file in this batch (files that already have EXIF are left alone)
    [S]kip batch      - write nothing for any file in this batch
    [F]ile-by-file    - decide each file in this batch one at a time
    [O]verride batch  - write the proposed date to every file in this batch, including ones that already have EXIF
    [D]folder date batch - write the FOLDER's date to every file in this batch, regardless of what's currently proposed
    [X]Skip folder    - abandon everything else in the CURRENT FOLDER (all remaining batches) and move to the next folder
    [Q]uit            - stop the program entirely

  File-by-file menu (one file at a time):
    [Y]es / [N]o           - write / don't write the proposed date for this file
    [K]eep / [O]verride    - for a file that already has EXIF: keep it, or override with the proposed/alternative date anyway
    [D]folder date         - use the FOLDER's date for this file specifically, instead of whatever is currently proposed
    [E]dit date manually   - type in a date yourself instead of the proposed one
    [X]Skip folder / [Q]uit - same meaning as in the batch menu, available here too

`

// PrintLegend writes the prompt legend once, before any folder is shown.
func (u *UI) PrintLegend() {
	fmt.Fprint(u.out, legendText)
}

// Printf writes directly to the UI's output stream.
func (u *UI) Printf(format string, args ...any) {
	fmt.Fprintf(u.out, format, args...)
}

func (u *UI) readLine() (string, error) {
	line, err := u.in.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// PromptBatchAction shows "[A]ccept batch | [S]kip batch | [F]ile-by-file |
// [O]verride batch | [D]folder date batch | [X]Skip folder | [Q]uit" and
// reads a single choice, re-prompting on unrecognized input. A/S/O/D apply
// only to the batch just displayed above the prompt — a folder with more
// files than batch_size will show another batch afterward. [X] skips
// everything else in the current folder (all remaining batches) and moves
// on to the next folder; [Q] quits the whole program.
func (u *UI) PromptBatchAction() (BatchAction, error) {
	for {
		fmt.Fprint(u.out, "[A]ccept batch | [S]kip batch | [F]ile-by-file | [O]verride batch | [D]folder date batch | [X]Skip folder | [Q]uit\n> ")
		line, err := u.readLine()
		if err != nil {
			return ActionQuit, err
		}
		switch strings.ToUpper(line) {
		case "A":
			return ActionAcceptBatch, nil
		case "S":
			return ActionSkipBatch, nil
		case "F":
			return ActionFileByFile, nil
		case "O":
			return ActionOverrideBatch, nil
		case "D":
			return ActionFolderDateBatch, nil
		case "X":
			return ActionSkipFolder, nil
		case "Q":
			return ActionQuit, nil
		default:
			fmt.Fprintf(u.out, "Unrecognized choice %q, try again.\n", line)
		}
	}
}

// PromptFileDecision shows the Y/N/E/D/X/Q prompt for a file with no
// existing EXIF data. [D] uses the folder's date specifically instead of
// the proposed date; [X] skips the rest of the current folder.
func (u *UI) PromptFileDecision() (FileAction, error) {
	for {
		fmt.Fprint(u.out, "  [Y]es | [N]o | [D]folder date | [E]dit date manually | [X]Skip folder | [Q]uit\n  > ")
		line, err := u.readLine()
		if err != nil {
			return FileQuit, err
		}
		switch strings.ToUpper(line) {
		case "Y":
			return FileYes, nil
		case "N":
			return FileNo, nil
		case "D":
			return FileUseFolderDate, nil
		case "E":
			return FileEdit, nil
		case "X":
			return FileSkipFolder, nil
		case "Q":
			return FileQuit, nil
		default:
			fmt.Fprintf(u.out, "Unrecognized choice %q, try again.\n", line)
		}
	}
}

// PromptExistingFileDecision shows the K/O/D/E/X/Q prompt for a file that
// already has EXIF data. [D] uses the folder's date specifically instead
// of the proposed/alternative date; [X] skips the rest of the current
// folder.
func (u *UI) PromptExistingFileDecision() (ExistingFileAction, error) {
	for {
		fmt.Fprint(u.out, "  [K]eep | [O]verride | [D]folder date | [E]dit date | [X]Skip folder | [Q]uit\n  > ")
		line, err := u.readLine()
		if err != nil {
			return ExistingQuit, err
		}
		switch strings.ToUpper(line) {
		case "K":
			return ExistingKeep, nil
		case "O":
			return ExistingOverride, nil
		case "D":
			return ExistingUseFolderDate, nil
		case "E":
			return ExistingEdit, nil
		case "X":
			return ExistingSkipFolder, nil
		case "Q":
			return ExistingQuit, nil
		default:
			fmt.Fprintf(u.out, "Unrecognized choice %q, try again.\n", line)
		}
	}
}

// PromptManualDate reads a manually entered date-time, per
// docs/IMPLEMENTATION.md's Manual Date Entry spec: "YYYY-MM-DD HH:MM:SS" or
// just "YYYY-MM-DD" (defaults to midnight).
func (u *UI) PromptManualDate(loc *time.Location) (time.Time, error) {
	for {
		fmt.Fprint(u.out, "Enter date-time (YYYY-MM-DD HH:MM:SS) or just date (YYYY-MM-DD):\n> ")
		line, err := u.readLine()
		if err != nil {
			return time.Time{}, err
		}
		if t, ok := ParseManualDate(line, loc); ok {
			return t, nil
		}
		fmt.Fprintf(u.out, "Could not parse %q, try again.\n", line)
	}
}

// ParseManualDate parses a manually entered date-time or date-only string.
func ParseManualDate(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
