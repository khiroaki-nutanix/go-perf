//go:build ignore

// gen_logs.go generates synthetic access log files for use in benchmarks and tutorials.
//
// Usage:
//
//	go run ./scripts/gen_logs.go <lines> <output_path>
//
// Example:
//
//	go run ./scripts/gen_logs.go 100000  testdata/sample_100k.log
//	go run ./scripts/gen_logs.go 1000000 testdata/sample_1M.log
package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"time"
)

var (
	methods = []string{"GET", "POST", "PUT", "DELETE", "PATCH"}
	paths   = []string{
		"/api/users",
		"/api/products",
		"/api/orders",
		"/api/auth/login",
		"/api/auth/logout",
		"/api/search",
		"/api/cart",
		"/api/checkout",
		"/api/payments",
		"/api/reviews",
	}
	// Weighted toward 2xx to make 5xx errors a meaningful minority (~10%).
	statusCodes = []int{
		200, 200, 200, 200, 200,
		201, 201,
		204,
		400, 404,
		500, 502, 503,
	}
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: go run ./scripts/gen_logs.go <lines> <output_path>")
		os.Exit(1)
	}

	n, err := strconv.Atoi(os.Args[1])
	if err != nil || n <= 0 {
		fmt.Fprintln(os.Stderr, "invalid line count:", os.Args[1])
		os.Exit(1)
	}
	outPath := os.Args[2]

	f, err := os.Create(outPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create:", err)
		os.Exit(1)
	}
	defer f.Close()

	w := bufio.NewWriterSize(f, 1<<20)
	rng := rand.New(rand.NewSource(42))
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i < n; i++ {
		ts := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		method := methods[rng.Intn(len(methods))]
		path := paths[rng.Intn(len(paths))]
		status := statusCodes[rng.Intn(len(statusCodes))]
		latency := rng.Intn(499) + 1
		fmt.Fprintf(w, "%s %s %s %d %d\n", ts, method, path, status, latency)
	}

	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "flush:", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "generated %d lines -> %s\n", n, outPath)
}
