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
		case "energinet-dk1", "energinet-dk2":
			region := strings.ToUpper(strings.TrimPrefix(k, "energinet-"))
			q := r.URL.Query()
			if q.Get("start") != "now" || q.Get("startOffset") != "-PT15M" || q.Get("filter") != "{\"PriceArea\":[\""+region+"\"]}" {
				w.WriteHeader(400)
				return
			}
			a := time.Unix(s.Anchor, 0).UTC()
			v := 100.
			if region == "DK2" {
				v = 200
			}
			if s.Phase == "recovery" {
				v += 40
			}
			rows := []map[string]any{}
			for i := 0; i < 6; i++ {
				n := v
				if i == 5 {
					n = 0
				}
				rows = append(rows, map[string]any{"Minutes5UTC": a.Add(time.Duration(i) * 5 * time.Minute).Format("2006-01-02T15:04:05"), "PriceArea": region, "CO2Emission": n})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"dataset": "CO2EmisProg", "records": rows})
			return
		case "energy-charts-de-lu":
			q := r.URL.Query()
			now := time.Now().In(loc)
			today := now.Format("2006-01-02")
			tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
			if q.Get("bzn") != "DE-LU" || q.Get("start") != today || q.Get("end") != tomorrow {
				w.WriteHeader(400)
				return
			}
			n := -50.
			if s.Phase == "recovery" {
				n = 120
			}
			times := []int64{}
			values := []float64{}
			for i := 0; i < 6; i++ {
				times = append(times, s.Anchor+int64(i*900))
				v := n
				if i == 5 {
					v = 0
				}
				values = append(values, v)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"license_info": "CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de", "unix_seconds": times, "price": values, "unit": "EUR / MWh", "deprecated": false})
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
