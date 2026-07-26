package dateresolver

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
)

// ResolveFileNameStrong tries every date pattern except the held-back
// year-only one, then Unix timestamp detection on the extension-less
// stem. Year-only is excluded because it's the weakest filename signal —
// a bare 4-digit number in a name is often a sequence number (e.g.
// "IMG_2038"), not a year. Callers should try other same-photo/sequence
// signals (sibling files, neighboring dated files — see
// docs/IMPLEMENTATION.md "Date Resolution Priority") before falling back
// to ResolveFileNameYearOnly.
func ResolveFileNameStrong(name string, patterns []CompiledPattern, cfg *config.Config, loc *time.Location) (*ResolvedDate, []Warning) {
	rest, _ := SplitYearOnly(patterns)

	if rd, warnings := MatchPatterns(name, rest, cfg.TwoDigitYearThreshold, loc); rd != nil {
		rd.Source = SourceFileName
		return rd, warnings
	}

	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if t, ok := DetectUnixTimestamp(stem, cfg.UnixTimestamp.MinEpoch, cfg.UnixTimestamp.MaxEpoch, loc); ok {
		return &ResolvedDate{Time: *t, Source: SourceUnixTimestamp}, nil
	}

	return nil, nil
}

// ResolveFileNameYearOnly tries only the held-back year-only pattern —
// the weakest filename signal (see ResolveFileNameStrong) — meant to be
// tried last, after every other date source has had a chance.
func ResolveFileNameYearOnly(name string, patterns []CompiledPattern, cfg *config.Config, loc *time.Location) (*ResolvedDate, []Warning) {
	_, yearOnly := SplitYearOnly(patterns)
	if yearOnly == nil {
		return nil, nil
	}
	if rd, warnings := MatchPatterns(name, []CompiledPattern{*yearOnly}, cfg.TwoDigitYearThreshold, loc); rd != nil {
		rd.Source = SourceFileName
		return rd, warnings
	}
	return nil, nil
}

// ResolveFileName tries ResolveFileNameStrong then ResolveFileNameYearOnly
// — for callers that don't need to interleave other signals (sibling or
// neighbor dates) between the two. The scanner package calls the two
// halves separately so it can do exactly that.
func ResolveFileName(name string, patterns []CompiledPattern, cfg *config.Config, loc *time.Location) (*ResolvedDate, []Warning) {
	if rd, warnings := ResolveFileNameStrong(name, patterns, cfg, loc); rd != nil {
		return rd, warnings
	}
	return ResolveFileNameYearOnly(name, patterns, cfg, loc)
}

// ResolveFolderName tries to extract a date from a folder name using the
// same pattern set (folder names are never treated as Unix timestamps).
func ResolveFolderName(name string, patterns []CompiledPattern, cfg *config.Config, loc *time.Location) (*ResolvedDate, []Warning) {
	rest, yearOnly := SplitYearOnly(patterns)

	if rd, warnings := MatchPatterns(name, rest, cfg.TwoDigitYearThreshold, loc); rd != nil {
		rd.Source = SourceFolderName
		return rd, warnings
	}

	if yearOnly != nil {
		if rd, warnings := MatchPatterns(name, []CompiledPattern{*yearOnly}, cfg.TwoDigitYearThreshold, loc); rd != nil {
			rd.Source = SourceFolderName
			return rd, warnings
		}
	}

	return nil, nil
}
