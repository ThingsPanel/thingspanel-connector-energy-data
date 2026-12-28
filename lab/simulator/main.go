// Synthetic TLS provider. Never calls a real provider.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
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
	if strictAddr := os.Getenv("P014_STRICT_FIXTURE_ADDR"); strictAddr != "" {
		strict := http.Server{Addr: strictAddr, Handler: strictFixture(loc), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			log.Fatal(strict.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
		}()
	}
	srv := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}

// A private synthetic endpoint with exact operator config names, no upstream calls.
func strictFixture(loc *time.Location) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		now := time.Now()
		switch r.Host {
		case "api.brightsky.dev":
			start := now.In(loc).Truncate(time.Hour)
			date := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
			q := r.URL.Query()
			expected := url.Values{"lat": {"52.52"}, "lon": {"13.4"}, "max_dist": {"15000"}, "tz": {"Europe/Berlin"}, "units": {"dwd"}, "date": {date.Format("2006-01-02")}, "last_date": {date.AddDate(0, 0, 2).Format("2006-01-02")}}
			if r.URL.Path != "/weather" || q.Encode() != expected.Encode() {
				w.WriteHeader(400)
				return
			}
			// Actual source is a deliberate tempting numeric record; null forecast leaves a visible gap.
			weather := []map[string]any{
				{"timestamp": start.Format(time.RFC3339), "source_id": 2, "temperature": 99},
				{"timestamp": start.Format(time.RFC3339), "source_id": 1, "temperature": 0},
				{"timestamp": start.Add(time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": -2.5},
				{"timestamp": start.Add(2 * time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": nil},
				{"timestamp": start.Add(3 * time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": 4},
			}
			json.NewEncoder(w).Encode(map[string]any{"weather": weather, "sources": []map[string]any{{"id": 1, "observation_type": "forecast", "distance": 10}, {"id": 2, "observation_type": "current", "distance": 10}}})
		case "api.carbonintensity.org.uk":
			seg := strings.Split(strings.TrimPrefix(r.URL.Path, "/regional/intensity/"), "/")
			if !strings.HasPrefix(r.URL.Path, "/regional/intensity/") || len(seg) != 4 || seg[1] != "fw48h" || r.URL.RawQuery != "" {
				w.WriteHeader(400)
				return
			}
			start, e := time.Parse("2006-01-02T15:04Z", seg[0])
			if e != nil || !start.Equal(now.UTC().Truncate(30*time.Minute)) {
				w.WriteHeader(400)
				return
			}
			out := map[string]any{}
			vals := []float64{}
			if seg[2] == "regionid" && seg[3] == "13" {
				out["regionid"] = 13
				vals = []float64{0, 80, 100}
			} else if seg[2] == "postcode" && seg[3] == "RG41" {
				out["postcode"] = "RG41"
				vals = []float64{10, 90, 110}
			} else {
				w.WriteHeader(400)
				return
			}
			rows := []map[string]any{}
			for i, v := range vals {
				from := start.Add(time.Duration(i) * 30 * time.Minute)
				rows = append(rows, map[string]any{"from": from.Format("2006-01-02T15:04Z"), "to": from.Add(30 * time.Minute).Format("2006-01-02T15:04Z"), "intensity": map[string]any{"forecast": v, "actual": 999}})
			}
			out["data"] = rows
			json.NewEncoder(w).Encode(map[string]any{"data": out})
		case "api.energidataservice.dk":
			if r.URL.Path != "/dataset/CO2EmisProg" {
				w.WriteHeader(400)
				return
			}
			q := r.URL.Query()
			area := ""
			for _, a := range []string{"DK1", "DK2"} {
				expect := url.Values{"start": {"now"}, "startOffset": {"-PT15M"}, "filter": {fmt.Sprintf(`{"PriceArea":["%s"]}`, a)}}
				if q.Encode() == expect.Encode() {
					area = a
				}
			}
			if area == "" {
				w.WriteHeader(400)
				return
			}
			start := now.UTC().Truncate(5 * time.Minute)
			vals := []float64{0, 120, 121, 122, 123, 124, 125, 126}
			if area == "DK2" {
				vals = []float64{10, 220, 221, 222, 223, 224, 225, 226}
			}
			rows := []map[string]any{}
			for i, v := range vals {
				rows = append(rows, map[string]any{"Minutes5UTC": start.Add(time.Duration(i) * 5 * time.Minute).Format("2006-01-02T15:04:05"), "PriceArea": area, "CO2Emission": v})
			}
			json.NewEncoder(w).Encode(map[string]any{"dataset": "CO2EmisProg", "records": rows, "total": len(rows), "limit": len(rows)})
		case "api.energy-charts.info":
			date := now.In(loc)
			expect := url.Values{"bzn": {"DE-LU"}, "start": {date.Format("2006-01-02")}, "end": {date.AddDate(0, 0, 1).Format("2006-01-02")}}
			if r.URL.Path != "/price" || r.URL.Query().Encode() != expect.Encode() {
				w.WriteHeader(400)
				return
			}
			start := now.UTC().Truncate(15 * time.Minute)
			json.NewEncoder(w).Encode(map[string]any{"license_info": "CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de", "unit": "EUR / MWh", "deprecated": false, "unix_seconds": []int64{start.Unix(), start.Add(15 * time.Minute).Unix(), start.Add(30 * time.Minute).Unix()}, "price": []float64{0, -50, 120}})
		default:
			w.WriteHeader(400)
		}
	})
}
