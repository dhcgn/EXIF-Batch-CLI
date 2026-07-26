package dateresolver

import (
	"strconv"
	"time"
)

// DetectUnixTimestamp checks whether stem (a filename without its
// extension) is entirely numeric and, if so, whether it represents a
// plausible Unix timestamp: 13 digits are treated as milliseconds, 10
// digits as seconds. The result is validated against [minEpoch, maxEpoch]
// (seconds) to reject false positives like "103_0335" or short numeric
// counters, and converted to loc.
func DetectUnixTimestamp(stem string, minEpoch, maxEpoch int64, loc *time.Location) (*time.Time, bool) {
	if !isAllDigits(stem) {
		return nil, false
	}

	var seconds int64
	switch len(stem) {
	case 13:
		ms, err := strconv.ParseInt(stem, 10, 64)
		if err != nil {
			return nil, false
		}
		seconds = ms / 1000
	case 10:
		s, err := strconv.ParseInt(stem, 10, 64)
		if err != nil {
			return nil, false
		}
		seconds = s
	default:
		return nil, false
	}

	if seconds < minEpoch || seconds > maxEpoch {
		return nil, false
	}

	t := time.Unix(seconds, 0).In(loc)
	return &t, true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
