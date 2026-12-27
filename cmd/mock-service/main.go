// Local fictional provider for integration tests; not a real service.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	addr := os.Getenv("MOCK_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		log.Fatal("mock is restricted to loopback")
	}
	mux := http.NewServeMux()
	for _, kind := range []string{"tariff", "carbon", "solar"} {
		k := kind
		mux.HandleFunc("/api/"+k, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			values, unit := []float64{0, -50, 120}, "EUR/MWh"
			if k == "carbon" {
				values = []float64{0, .15, .21}
				unit = "kgCO2e/kWh"
			}
			if k == "solar" {
				values = []float64{0, 1.5, 2.1}
				unit = "kW"
			}
			now := time.Now().UTC().Truncate(time.Hour)
			periods := []map[string]any{}
			for i, v := range values {
				start := now.Add(time.Duration(i) * time.Hour)
				periods = append(periods, map[string]any{"from": start.Format(time.RFC3339), "to": start.Add(time.Hour).Format(time.RFC3339), "value": v, "unit": unit})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"status": "ok", "periods": periods})
		})
	}
	log.Printf("fictional energy mock listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
