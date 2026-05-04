package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"

	"github.com/khiroaki-nutanix/go-perf/internal/analyzer"
)

type analyzeRequest struct {
	Lines []string `json:"lines"`
}

type pathStatJSON struct {
	ErrorCount   int     `json:"error_count"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	RequestCount int     `json:"request_count"`
}

type analyzeResponse struct {
	Stats map[string]pathStatJSON `json:"stats"`
}

func analyzeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req analyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}

	stats := analyzer.Analyze(req.Lines)

	resp := analyzeResponse{Stats: make(map[string]pathStatJSON, len(stats))}
	for path, s := range stats {
		var avg float64
		if s.RequestCount > 0 {
			avg = float64(s.TotalLatency) / float64(s.RequestCount)
		}
		resp.Stats[path] = pathStatJSON{
			ErrorCount:   s.ErrorCount,
			AvgLatencyMs: avg,
			RequestCount: s.RequestCount,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func healthzHandler(w http.ResponseWriter, _ *http.Request) {
	fmt.Fprintln(w, "ok")
}

func main() {
	http.HandleFunc("/analyze", analyzeHandler)
	http.HandleFunc("/healthz", healthzHandler)

	addr := ":8080"
	log.Printf("starting logserver on %s", addr)
	log.Printf("pprof available at http://localhost%s/debug/pprof/", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}
