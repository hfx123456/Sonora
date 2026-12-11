package app

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"strings"
)

// startPprofDiag exposes a localhost-only pprof and MemStats server when
// SONORA_PPROF is set (for example SONORA_PPROF=127.0.0.1:6060).
func startPprofDiag() {
	addr := strings.TrimSpace(os.Getenv("SONORA_PPROF"))
	if addr == "" {
		return
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		log.Printf("pprof: refusing non-loopback address %q", addr)
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.HandleFunc("/memstats", func(w http.ResponseWriter, r *http.Request) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"heapAllocMB":    float64(m.HeapAlloc) / (1 << 20),
			"heapInuseMB":    float64(m.HeapInuse) / (1 << 20),
			"heapIdleMB":     float64(m.HeapIdle) / (1 << 20),
			"heapReleasedMB": float64(m.HeapReleased) / (1 << 20),
			"heapSysMB":      float64(m.HeapSys) / (1 << 20),
			"sysMB":          float64(m.Sys) / (1 << 20),
			"numGC":          m.NumGC,
			"gcCPUFraction":  m.GCCPUFraction,
			"numGoroutine":   runtime.NumGoroutine(),
		})
	})
	go func() {
		log.Printf("pprof: listening on http://%s/debug/pprof/", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("pprof: %v", err)
		}
	}()
}
