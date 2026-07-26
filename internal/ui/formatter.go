// Package ui renders folder/file batches and drives interactive prompts
// (docs/IMPLEMENTATION.md "Interactive UI Specifications").
package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/dateresolver"
	"github.com/dhcgn/EXIF-Batch-CLI/internal/scanner"
)

const dateLayout = "2006-01-02 15:04:05"

// FormatFolderHeader renders the folder path, resolved date, and GPS hint
// (annotated "(inherited)" when applicable).
func FormatFolderHeader(fc scanner.FolderContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Folder: %s", fc.Path)
	if fc.FolderDate != nil {
		suffix := ""
		if fc.FolderDateInherited {
			suffix = " (inherited)"
		}
		fmt.Fprintf(&b, "\nFolder date: %s%s", fc.FolderDate.Time.Format("2006-01-02"), suffix)
	}
	if fc.Coordinates != nil {
		suffix := ""
		if fc.CoordinatesInherited {
			suffix = " (inherited)"
		}
		fmt.Fprintf(&b, "\nGPS: %.4f, %.4f%s", fc.Coordinates.Latitude, fc.Coordinates.Longitude, suffix)
	}
	return b.String()
}

// FormatFolderStats renders the UC-11 min/max/average/cluster breakdown.
func FormatFolderStats(fc scanner.FolderContext) string {
	if fc.Stats == nil {
		return ""
	}
	s := fc.Stats
	var b strings.Builder
	fmt.Fprintf(&b, "Date range: %s -> %s (%d days)\n", s.Min.Format("2006-01-02"), s.Max.Format("2006-01-02"), s.SpanDays)
	fmt.Fprintf(&b, "Offset (+-%d%%): +-%d days\n\n", 0, s.OffsetDays) // percent not carried on FolderStats; caller may prefix separately
	fmt.Fprintf(&b, "Min cluster (%s +- %dd): %d file(s)\n", s.Min.Format("2006-01-02"), s.OffsetDays, s.MinClusterCount)
	fmt.Fprintf(&b, "Max cluster (%s +- %dd): %d file(s)\n", s.Max.Format("2006-01-02"), s.OffsetDays, s.MaxClusterCount)
	fmt.Fprintf(&b, "Avg cluster (%s +- %dd): %d file(s)\n", s.Avg.Format("2006-01-02"), s.OffsetDays, s.AvgClusterCount)

	var undated []string
	for _, f := range fc.Files {
		if f.ProposedDate != nil && f.ProposedDate.Source == dateresolver.SourceAverage {
			undated = append(undated, filepath.Base(f.Path))
		}
	}
	if len(undated) > 0 {
		fmt.Fprintf(&b, "\nFiles without date: %d (%s)\n-> Proposed: %s (average)\n", len(undated), strings.Join(undated, ", "), s.Avg.Format("2006-01-02"))
	}
	return b.String()
}

// FormatBatchTable renders one batch of files as an aligned table, with
// columns matching docs/IMPLEMENTATION.md's Batch Display spec.
//
// gpsWillWrite is whether this run will write the folder's resolved GPS
// coordinates to every file in it (a folder-wide fact — there's a
// coordinate-hint.yaml, own or inherited, and write_mode includes
// coordinates), shown as its own GPS column so it doesn't read as "no
// coordinates" just because a row's date Action is SKIP. GPS writing is
// independent of the date decision: a file whose date is kept as-is
// still gets the coordinate applied. The GPS reader doesn't currently
// read back a file's existing GPS tags, so this reflects "will write
// this run", not "already has"/"differs".
func FormatBatchTable(files []scanner.FileEntry, startIndex int, gpsWillWrite bool) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, " #\tFile\tExisting EXIF\tProposed\tSrc\tGPS\tAction")
	gps := "—"
	if gpsWillWrite {
		gps = "SET"
	}
	for i, f := range files {
		existing := "—"
		if f.ExistingEXIF != nil && f.ExistingEXIF.HasDate() {
			existing = f.ExistingEXIF.DateTimeOriginal.Format(dateLayout)
		}

		proposed, src, action := "—", "-", "SKIP"
		if f.ProposedDate != nil {
			src = sourceAbbrev(f.ProposedDate.Source)
			if f.ProposedDate.Source == dateresolver.SourceEXIF {
				proposed = "(keep)"
				action = "SKIP"
			} else {
				proposed = f.ProposedDate.Time.Format(dateLayout)
				action = "SET"
			}
		}

		fmt.Fprintf(tw, " %d\t%s\t%s\t%s\t%s\t%s\t%s\n", startIndex+i+1, filepath.Base(f.Path), existing, proposed, src, gps, action)
	}
	tw.Flush()
	fmt.Fprintln(&b, "Source: FN=FileName, EX=EXIF, FD=FolderDate, FD*=FolderInherited, UT=UnixTimestamp, AV=Average, SB=Sibling, NB=Neighbor")
	fmt.Fprintln(&b, "GPS: SET=this run will write the folder's coordinate to the file (regardless of the date Action), —=no coordinate to write")
	return b.String()
}

func sourceAbbrev(s dateresolver.DateSource) string {
	switch s {
	case dateresolver.SourceFileName:
		return "FN"
	case dateresolver.SourceEXIF:
		return "EX"
	case dateresolver.SourceFolderName:
		return "FD"
	case dateresolver.SourceFolderInherited:
		return "FD*"
	case dateresolver.SourceUnixTimestamp:
		return "UT"
	case dateresolver.SourceAverage:
		return "AV"
	case dateresolver.SourceManual:
		return "MN"
	case dateresolver.SourceSibling:
		return "SB"
	case dateresolver.SourceNeighbor:
		return "NB"
	default:
		return "-"
	}
}

// FormatFilePrompt renders a single file-by-file mode prompt line.
func FormatFilePrompt(index, total int, f scanner.FileEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%d/%d] %s\n", index, total, filepath.Base(f.Path))
	if f.ProposedDate != nil {
		fmt.Fprintf(&b, "  Proposed: %s (source: %s)\n", f.ProposedDate.Time.Format(dateLayout), f.ProposedDate.Source)
	} else {
		fmt.Fprintln(&b, "  Proposed: (none)")
	}
	if f.ExistingEXIF != nil && f.ExistingEXIF.HasDate() {
		fmt.Fprintf(&b, "  Existing: %s\n", f.ExistingEXIF.DateTimeOriginal.Format(dateLayout))
	} else {
		fmt.Fprintln(&b, "  Existing: —")
	}
	return b.String()
}
