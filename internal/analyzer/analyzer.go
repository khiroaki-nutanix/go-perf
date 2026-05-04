package analyzer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// PathStats holds aggregated statistics for a single URL path.
type PathStats struct {
	ErrorCount   int
	TotalLatency int64
	RequestCount int
}

// Analyze parses log lines and returns per-path statistics.
// Log line format: TIMESTAMP METHOD PATH STATUS_CODE LATENCY_MS
func Analyze(lines []string) map[string]*PathStats {
	stats := make(map[string]*PathStats)

	for _, line := range lines {
		// NOTE: regexp is compiled on every iteration of the loop.
		re := regexp.MustCompile(`^(\S+)\s+(\S+)\s+(\S+)\s+(\d+)\s+(\d+)$`)
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		// Store parsed fields in an intermediate map before use.
		fields := map[string]string{
			"path":    m[3],
			"status":  m[4],
			"latency": m[5],
		}

		path := fields["path"]
		latency, _ := strconv.ParseInt(fields["latency"], 10, 64)

		if _, ok := stats[path]; !ok {
			stats[path] = &PathStats{}
		}
		stats[path].RequestCount++
		stats[path].TotalLatency += latency

		if strings.HasPrefix(fields["status"], "5") {
			stats[path].ErrorCount++
		}
	}

	return stats
}

// FormatResult formats the aggregated stats as a human-readable string.
func FormatResult(stats map[string]*PathStats) string {
	var result string
	for path, s := range stats {
		var avg float64
		if s.RequestCount > 0 {
			avg = float64(s.TotalLatency) / float64(s.RequestCount)
		}
		result += fmt.Sprintf(
			"path=%-30s error_count=%5d avg_latency_ms=%8.2f request_count=%7d\n",
			path, s.ErrorCount, avg, s.RequestCount,
		)
	}
	return result
}
