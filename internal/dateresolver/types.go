// Package dateresolver extracts and resolves date-time information from
// file and folder names, per the priority and parsing rules in
// docs/IMPLEMENTATION.md.
package dateresolver

import "time"

// DateSource identifies where a resolved date came from.
type DateSource int

const (
	SourceUnknown DateSource = iota
	SourceEXIF
	SourceFileName
	SourceFolderName
	SourceFolderInherited
	SourceUnixTimestamp
	SourceAverage
	SourceManual
	// SourceSibling: a date copied from another file in the same folder
	// that shares the same leading name prefix (e.g. "IMG_2038" from both
	// "IMG_2038.tif" and "IMG_2038_bearbeitet-1.JPG") — almost always the
	// same photo in a different derivative/export/scan.
	SourceSibling
	// SourceNeighbor: a date interpolated from the nearest dated files
	// immediately before and after this one in sorted filename order,
	// when the folder itself has no date of its own.
	SourceNeighbor
)

func (s DateSource) String() string {
	switch s {
	case SourceEXIF:
		return "exif"
	case SourceFileName:
		return "filename"
	case SourceFolderName:
		return "folder"
	case SourceFolderInherited:
		return "folder_inherited"
	case SourceUnixTimestamp:
		return "unix_timestamp"
	case SourceAverage:
		return "average"
	case SourceManual:
		return "manual"
	case SourceSibling:
		return "sibling"
	case SourceNeighbor:
		return "neighbor"
	default:
		return "unknown"
	}
}

// ResolvedDate is a date-time extracted from a name, together with
// provenance metadata used for logging and UI display.
type ResolvedDate struct {
	Time         time.Time
	Source       DateSource
	Approximated bool // two-digit year expanded, or year-only default applied
	// DayPrecision: true when the day component came from an explicit
	// match rather than being defaulted to the 1st — false for a
	// year-only date, and for underscore_date's optional year-month form
	// (e.g. "1981_11" has no day at all). Used by --safe-auto-mode to decide
	// whether a folder's own date is precise enough to trust blindly.
	DayPrecision bool
}

// WarningKind classifies a Warning for log-level selection by callers.
type WarningKind int

const (
	WarnAmbiguousDate WarningKind = iota
	WarnTwoDigitYearApproximated
	WarnYearOnly
	// WarnDateConflict: a file's own resolved date differs from its
	// folder's resolved date (docs/IMPLEMENTATION.md UC-1/UC-5). Produced
	// by the scanner, not the pattern matcher.
	WarnDateConflict
)

// Warning is a non-fatal observation made while resolving a date, meant to
// be surfaced to the user/log (see docs/IMPLEMENTATION.md Logging Specification).
type Warning struct {
	Kind    WarningKind
	Message string
}
