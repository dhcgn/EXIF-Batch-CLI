package dateresolver

import "time"

// FolderStats holds the min/max/average and cluster counts computed for a
// folder with no name-derived date but files with mixed dates
// (docs/IMPLEMENTATION.md UC-11). All arithmetic is calendar-day based
// (time-of-day is ignored), matching the worked example there.
type FolderStats struct {
	Min, Max, Avg time.Time
	SpanDays      int
	OffsetDays    int

	MinClusterCount int
	MaxClusterCount int
	AvgClusterCount int
}

// ComputeFolderStats computes min/max/average dates and the three clusters
// defined in UC-11: offset = truncate(spanDays * offsetPercent); min
// cluster = [min, min+offset]; max cluster = [max-offset, max]; avg
// cluster = [avg-offset, avg+offset].
func ComputeFolderStats(dates []time.Time, offsetPercent float64) FolderStats {
	if len(dates) == 0 {
		return FolderStats{}
	}

	minD, maxD := truncateDate(dates[0]), truncateDate(dates[0])
	for _, d := range dates[1:] {
		td := truncateDate(d)
		if td.Before(minD) {
			minD = td
		}
		if td.After(maxD) {
			maxD = td
		}
	}

	spanDays := daysBetween(minD, maxD)
	offsetDays := int(float64(spanDays) * offsetPercent)
	avgD := minD.AddDate(0, 0, spanDays/2)

	minClusterEnd := minD.AddDate(0, 0, offsetDays)
	maxClusterStart := maxD.AddDate(0, 0, -offsetDays)
	avgClusterStart := avgD.AddDate(0, 0, -offsetDays)
	avgClusterEnd := avgD.AddDate(0, 0, offsetDays)

	stats := FolderStats{Min: minD, Max: maxD, Avg: avgD, SpanDays: spanDays, OffsetDays: offsetDays}
	for _, d := range dates {
		td := truncateDate(d)
		if !td.Before(minD) && !td.After(minClusterEnd) {
			stats.MinClusterCount++
		}
		if !td.Before(maxClusterStart) && !td.After(maxD) {
			stats.MaxClusterCount++
		}
		if !td.Before(avgClusterStart) && !td.After(avgClusterEnd) {
			stats.AvgClusterCount++
		}
	}
	return stats
}

func truncateDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func daysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}
