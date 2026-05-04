package analyzer_test

import (
	"bufio"
	"os"
	"path/filepath"
	"testing"

	"github.com/khiroaki-nutanix/go-perf/internal/analyzer"
)

// sampleFile returns the path to the test data file.
// Benchmarks are skipped if the file does not exist.
// Generate it with: go run ./scripts/gen_logs.go 100000 testdata/sample_100k.log
func sampleFile(tb testing.TB) string {
	tb.Helper()
	p := filepath.Join("..", "..", "testdata", "sample_100k.log")
	if _, err := os.Stat(p); err != nil {
		tb.Skipf("testdata not found (%s); run: go run ./scripts/gen_logs.go 100000 testdata/sample_100k.log", p)
	}
	return p
}

func loadLines(tb testing.TB, path string) []string {
	tb.Helper()
	f, err := os.Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()

	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		tb.Fatal(err)
	}
	return lines
}

func BenchmarkAnalyze(b *testing.B) {
	lines := loadLines(b, sampleFile(b))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		analyzer.Analyze(lines)
	}
}

func BenchmarkAnalyzeFixed(b *testing.B) {
	lines := loadLines(b, sampleFile(b))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		analyzer.AnalyzeFixed(lines)
	}
}

func BenchmarkFormatResult(b *testing.B) {
	lines := loadLines(b, sampleFile(b))
	stats := analyzer.Analyze(lines)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		analyzer.FormatResult(stats)
	}
}

func BenchmarkFormatResultFixed(b *testing.B) {
	lines := loadLines(b, sampleFile(b))
	stats := analyzer.AnalyzeFixed(lines)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		analyzer.FormatResultFixed(stats)
	}
}
