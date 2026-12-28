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
		if strings.HasPrefix(k, "neso/") {
			seg := strings.Split(k, "/")
			if len(seg) != 5 || seg[2] != "fw48h" || seg[3] != "regionid" || seg[4] != "13" {
				w.WriteHeader(400)
				return
			}
			if _, e := time.Parse("2006-01-02T15:04Z", seg[1]); e != nil {
				w.WriteHeader(400)
				return
			}
			k = "neso"
		}
		var s state
		b, e := os.ReadFile(filepath.Join(dir, "state.json"))
		if e != nil || json.Unmarshal(b, &s) != nil || s.Anchor <= 0 {
			w.WriteHeader(503)
			return
		}
		var vals []float64
		var unit string
		switch k {
		case "solar-map", "neso", "octopus":
			a := time.Unix(s.Anchor, 0).UTC()
			duration := 30 * time.Minute
			var vals []float64
			switch k {
			case "solar-map":
				duration = time.Hour
				vals = []float64{0, 900, 1800}
				if s.Phase == "recovery" {
					vals = []float64{500, 1600, 2200}
				}
			case "neso":
				vals = []float64{0, 80, 100}
				if s.Phase == "recovery" {
					vals = []float64{50, 70, 120}
				}
			case "octopus":
				if r.URL.Query().Get("period_from") == "" || r.URL.Query().Get("period_to") == "" {
					w.WriteHeader(400)
					return
				}
				vals = []float64{0, -5, 12}
				if s.Phase == "recovery" {
					vals = []float64{-12.5, 8, 12}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			if k == "solar-map" {
				m := map[string]any{}
				for i, v := range vals {
					m[a.Add(time.Duration(i)*duration).Format(time.RFC3339)] = v
				}
				json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"code": 0}, "result": map[string]any{"watts": m}})
				return
			}
			rows := []map[string]any{}
			for i, v := range vals {
				start := a.Add(time.Duration(i) * duration)
				end := start.Add(duration)
				if k == "neso" {
					rows = append(rows, map[string]any{"from": start.Format("2006-01-02T15:04Z"), "to": end.Format("2006-01-02T15:04Z"), "intensity": map[string]any{"forecast": v}})
				} else {
					rows = append(rows, map[string]any{"valid_from": start.Format(time.RFC3339), "valid_to": end.Format(time.RFC3339), "value_inc_vat": v, "payment_method": nil})
				}
			}
			if k == "neso" {
				json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"regionid": 13, "data": rows}})
			} else {
				json.NewEncoder(w).Encode(map[string]any{"next": nil, "results": rows})
			}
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
