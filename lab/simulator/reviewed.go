package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const reviewedLicense = "CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de"

// Exact production host/path/query; local TLS fixture only. Dynamic timestamps
// avoid expired fixed fixtures; values are intentionally synthetic and distinct.
func reviewedFixtureHandler(dir string, now func() time.Time, tempo http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "www.calendrier-tempo.fr" {
			tempo.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		q := r.URL.Query()
		zone := ""
		t := now().UTC()
		switch r.Host {
		case "api.energidataservice.dk":
			if r.URL.Path != "/dataset/CO2EmisProg" || len(q) != 3 || len(q["start"]) != 1 || q.Get("start") != "now" || len(q["startOffset"]) != 1 || q.Get("startOffset") != "-PT15M" || len(q["filter"]) != 1 {
				w.WriteHeader(400)
				return
			}
			switch q.Get("filter") {
			case `{"PriceArea":["DK1"]}`:
				zone = "DK1"
			case `{"PriceArea":["DK2"]}`:
				zone = "DK2"
			default:
				w.WriteHeader(400)
				return
			}
			records := []map[string]any{}
			start := t.Truncate(5 * time.Minute)
			v := 121
			if zone == "DK2" {
				v = 242
			}
			for i := 0; i < 24; i++ {
				records = append(records, map[string]any{"Minutes5UTC": start.Add(time.Duration(i) * 5 * time.Minute).Format("2006-01-02T15:04:05"), "PriceArea": zone, "CO2Emission": v})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"dataset": "CO2EmisProg", "records": records, "total": len(records), "limit": len(records)})
			log.Printf("reviewed_fixture zone=%s result=valid", zone)
		case "api.energy-charts.info":
			loc, e := time.LoadLocation("Europe/Berlin")
			if e != nil {
				w.WriteHeader(500)
				return
			}
			day := t.In(loc)
			start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
			// A midnight boundary can advance between request URL and response.
			// Reject rather than return an ambiguous data window.
			if r.URL.Path != "/price" || len(q) != 3 || len(q["bzn"]) != 1 || q.Get("bzn") != "DE-LU" || len(q["start"]) != 1 || q.Get("start") != start.Format("2006-01-02") || len(q["end"]) != 1 || q.Get("end") != start.AddDate(0, 0, 1).Format("2006-01-02") {
				w.WriteHeader(400)
				return
			}
			p, e := os.ReadFile(filepath.Join(dir, "reviewed-phase"))
			if e != nil {
				w.WriteHeader(503)
				return
			}
			mode := string(p)
			lic := reviewedLicense
			if mode == "invalid" {
				lic = "Not CC BY 4.0; Bundesnetzagentur | SMARD.de attribution only; private use only"
			} else if mode != "valid" {
				w.WriteHeader(503)
				return
			}
			from := t.Truncate(15 * time.Minute)
			a := []int64{}
			b := []int{}
			for i := 0; i < 12 && from.Add(time.Duration(i+1)*15*time.Minute).Before(start.AddDate(0, 0, 2).Add(time.Second)); i++ {
				a = append(a, from.Add(time.Duration(i)*15*time.Minute).Unix())
				b = append(b, -125)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"license_info": lic, "unix_seconds": a, "price": b, "unit": "EUR / MWh", "deprecated": false})
			log.Printf("reviewed_fixture zone=DE-LU result=%s", mode)
		default:
			w.WriteHeader(403)
		}
	})
}
