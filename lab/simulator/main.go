// Synthetic TLS provider. Never calls a real provider.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"
)

type state struct {
	Anchor int64  `json:"anchor"`
	Phase  string `json:"phase"`
}

func main() {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		log.Fatal(err)
	}
	dir := os.Getenv("P014_FIXTURE_DIR")
	if dir == "" {
		dir = "/fixture"
	}
	addr := os.Getenv("P014_FIXTURE_ADDR")
	if addr == "" {
		addr = ":18443"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		k := strings.TrimPrefix(r.URL.Path, "/api/")
		var s state
		b, e := os.ReadFile(filepath.Join(dir, "state.json"))
		if e != nil || json.Unmarshal(b, &s) != nil || s.Anchor <= 0 {
			w.WriteHeader(503)
			return
		}
		var vals []float64
		var unit string
		switch k {
		case "predictor":
			q := r.URL.Query()
			if q.Get("region") != "DE" || q.Get("unit") != "EUR_PER_KWH" || q.Get("timezone") != "UTC" || q.Get("hours") != "48" {
				w.WriteHeader(400)
				return
			}
			a := time.Unix(s.Anchor, 0).UTC()
			v := []float64{0, -.05, .12}
			if s.Phase == "recovery" {
				v = []float64{-.125, .08, .12}
			}
			rows := []map[string]any{}
			for i, n := range v {
				rows = append(rows, map[string]any{"startsAt": a.Add(time.Duration(i) * 15 * time.Minute).Format(time.RFC3339), "total": n})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"knownUntil": a.Format(time.RFC3339), "prices": rows})
			return
		case "tariff":
			vals = []float64{0, -50, 120}
			unit = "EUR/MWh"
			if s.Phase == "recovery" {
				vals = []float64{-125, 80, 120}
			}
		case "carbon":
			vals = []float64{.2, .15, .21}
			unit = "kgCO2e/kWh"
			if s.Phase == "recovery" {
				vals = []float64{.21, .16, .22}
			}
		case "solar":
			vals = []float64{.5, 1.5, 2.1}
			unit = "kW"
			if s.Phase == "recovery" {
				vals = []float64{.75, 1.6, 2.2}
			}
		case "actual":
			vals = []float64{180, 200}
			unit = "gCO2/kWh"
			if s.Phase == "recovery" {
				vals = []float64{181, 201}
			}
		default:
			w.WriteHeader(404)
			return
		}
		a := time.Unix(s.Anchor, 0)
		if k == "actual" {
			a = a.Add(-60 * time.Minute)
		}
		records := []map[string]any{}
		for i, v := range vals {
			start := a.Add(time.Duration(i) * 20 * time.Minute)
			records = append(records, map[string]any{"from": start.In(loc).Format(time.RFC3339), "to": start.Add(20 * time.Minute).In(loc).Format(time.RFC3339), "value": v, "unit": unit})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "periods": records})
		log.Printf("p014_fixture kind=%s phase=%s", k, s.Phase)
	})
	srv := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}
