package dateresolver

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/config"
)

// nameAmbiguousDateDashTime is the one pattern whose capture groups (a, b)
// need UC-3's month/day disambiguation instead of being named month/day
// directly. nameYearOnly is matched last, after Unix timestamp detection.
const nameAmbiguousDateDashTime = "ambiguous_date_dash_time"
const nameYearOnly = "year_only"

// CompiledPattern is a config.DatePattern with its regex pre-compiled, so
// MatchPatterns can be called once per file/folder name without recompiling
// on every call.
type CompiledPattern struct {
	Name string
	Re   *regexp.Regexp
}

// CompilePatterns compiles every configured date pattern once, in order.
func CompilePatterns(patterns []config.DatePattern) ([]CompiledPattern, error) {
	out := make([]CompiledPattern, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			return nil, fmt.Errorf("compiling date pattern %q: %w", p.Name, err)
		}
		out = append(out, CompiledPattern{Name: p.Name, Re: re})
	}
	return out, nil
}

// SplitYearOnly separates the year-only pattern (matched last, after Unix
// timestamp detection, per the documented pattern order) from the rest.
func SplitYearOnly(patterns []CompiledPattern) (rest []CompiledPattern, yearOnly *CompiledPattern) {
	for i := range patterns {
		if patterns[i].Name == nameYearOnly {
			p := patterns[i]
			return append(append([]CompiledPattern{}, patterns[:i]...), patterns[i+1:]...), &p
		}
	}
	return patterns, nil
}

// MatchPatterns tries each compiled pattern against name in order and
// returns the first one that produces a valid date. Patterns whose captured
// values fail range validation are rejected and the next pattern is tried
// (docs/IMPLEMENTATION.md UC-6).
func MatchPatterns(name string, patterns []CompiledPattern, threshold int, loc *time.Location) (*ResolvedDate, []Warning) {
	for _, cp := range patterns {
		if rd, warnings, ok := matchOne(name, cp, threshold, loc); ok {
			return rd, warnings
		}
	}
	return nil, nil
}

func matchOne(name string, cp CompiledPattern, threshold int, loc *time.Location) (*ResolvedDate, []Warning, bool) {
	m := cp.Re.FindStringSubmatch(name)
	if m == nil {
		return nil, nil, false
	}

	groups := map[string]string{}
	for i, gname := range cp.Re.SubexpNames() {
		if i == 0 || gname == "" || m[i] == "" {
			continue
		}
		groups[gname] = m[i]
	}

	var warnings []Warning
	var month, day int
	dayPrecision := true

	if cp.Name == nameAmbiguousDateDashTime {
		a, errA := strconv.Atoi(groups["a"])
		b, errB := strconv.Atoi(groups["b"])
		if errA != nil || errB != nil {
			return nil, nil, false
		}
		switch {
		case a > 12 && b <= 12:
			day, month = a, b
		case b > 12 && a <= 12:
			month, day = a, b
		case a > 12 && b > 12:
			return nil, nil, false
		default:
			day, month = a, b
			warnings = append(warnings, Warning{
				Kind:    WarnAmbiguousDate,
				Message: fmt.Sprintf("Ambiguous date %02d-%02d: both components <=12, assuming DD-MM (European)", a, b),
			})
		}
	} else {
		month = atoiOr(groups["month"], 1)
		day = atoiOr(groups["day"], 1)
		_, dayPrecision = groups["day"]
	}

	yearStr, hasYear := groups["year"]
	if !hasYear {
		return nil, nil, false
	}
	year, approximated, ok := parseYear(yearStr, threshold)
	if !ok {
		return nil, nil, false
	}
	if approximated {
		warnings = append(warnings, Warning{
			Kind:    WarnTwoDigitYearApproximated,
			Message: fmt.Sprintf("Approximated two-digit year '%s' as %d", yearStr, year),
		})
	}

	hour := atoiOr(groups["hour"], 0)
	minute := atoiOr(groups["minute"], 0)
	second := atoiOr(groups["second"], 0)

	if !validRanges(year, month, day, hour, minute, second) {
		return nil, nil, false
	}

	if cp.Name == nameYearOnly {
		approximated = true
		warnings = append(warnings, Warning{
			Kind:    WarnYearOnly,
			Message: fmt.Sprintf("Only year found, setting to January 1st %d", year),
		})
	}

	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, loc)
	return &ResolvedDate{Time: t, Approximated: approximated, DayPrecision: dayPrecision}, warnings, true
}

// parseYear expands a two-digit year per the configured threshold:
// 0-threshold -> 2000+year, threshold+1-99 -> 1900+year. Four-digit years
// pass through unchanged. Any other length is invalid.
func parseYear(s string, threshold int) (year int, approximated bool, ok bool) {
	switch len(s) {
	case 4:
		y, err := strconv.Atoi(s)
		if err != nil {
			return 0, false, false
		}
		return y, false, true
	case 2:
		y, err := strconv.Atoi(s)
		if err != nil {
			return 0, false, false
		}
		if y <= threshold {
			return 2000 + y, true, true
		}
		return 1900 + y, true, true
	default:
		return 0, false, false
	}
}

func atoiOr(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

func validRanges(year, month, day, hour, minute, second int) bool {
	if year < 1900 || year > 2099 {
		return false
	}
	if month < 1 || month > 12 {
		return false
	}
	if day < 1 || day > daysInMonth(year, month) {
		return false
	}
	if hour < 0 || hour > 23 {
		return false
	}
	if minute < 0 || minute > 59 {
		return false
	}
	if second < 0 || second > 59 {
		return false
	}
	return true
}

func daysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if isLeapYear(year) {
			return 29
		}
		return 28
	default:
		return 0
	}
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}
