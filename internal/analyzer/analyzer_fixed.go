package analyzer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// logLineRe is compiled once at package initialization.
var logLineRe = regexp.MustCompile(`^(\S+)\s+(\S+)\s+(\S+)\s+(\d+)\s+(\d+)$`)

// AnalyzeFixed is an optimized version of Analyze.
func AnalyzeFixed(lines []string) map[string]*PathStats {
	stats := make(map[string]*PathStats, 64)

	for _, line := range lines {
		m := logLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		path := m[3]
		statusCode, _ := strconv.Atoi(m[4])
		latency, _ := strconv.ParseInt(m[5], 10, 64)

		s, ok := stats[path]
		if !ok {
			s = &PathStats{}
			stats[path] = s
		}
		s.RequestCount++
		s.TotalLatency += latency
		if statusCode >= 500 {
			s.ErrorCount++
		}
	}

	return stats
}

// FormatResultFixed is an optimized version of FormatResult.
func FormatResultFixed(stats map[string]*PathStats) string {
	var sb strings.Builder
	for path, s := range stats {
		var avg float64
		if s.RequestCount > 0 {
			avg = float64(s.TotalLatency) / float64(s.RequestCount)
		}
		fmt.Fprintf(
			&sb,
			"path=%-30s error_count=%5d avg_latency_ms=%8.2f request_count=%7d\n",
			path, s.ErrorCount, avg, s.RequestCount,
		)
	}
	return sb.String()
}
