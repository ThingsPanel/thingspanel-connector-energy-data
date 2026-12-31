// Test-only local TLS fixture. No provider requests or real observations.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

func night(now time.Time, loc *time.Location) time.Time {
	l := now.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}
func fixedQuery(now time.Time, loc *time.Location) string {
	start := night(now, loc)
	return url.Values{"date": {start.Format("2006-01-02")}, "last_date": {start.AddDate(0, 0, 2).Format("2006-01-02")}, "lat": {"52.52"}, "lon": {"13.4"}, "max_dist": {"15000"}, "tz": {"Europe/Berlin"}, "units": {"dwd"}}.Encode()
}
func handler(clock func() time.Time) http.Handler {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		panic(e)
	}
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != "api.brightsky.dev" {
			w.WriteHeader(400)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path != "/weather" {
			w.WriteHeader(404)
			return
		}
		now := clock()
		q := fixedQuery(now, loc)
		if r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.RawQuery != q || r.RequestURI != "/weather?"+q {
			w.WriteHeader(400)
			return
		}
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 || len(r.Trailer) > 0 || (r.Body != nil && r.Body != http.NoBody) {
			w.WriteHeader(400)
			return
		}
		for k, v := range r.Header {
			switch k {
			case "Accept", "Accept-Encoding", "User-Agent", "Connection":
				if len(v) != 1 {
					w.WriteHeader(400)
					return
				}
			default:
				w.WriteHeader(400)
				return
			}
		}
		if accepted.Add(1) != 1 {
			log.Print("D006 fixture unexpected-response-attempt")
			w.WriteHeader(429)
			return
		}
		current := now.Truncate(time.Hour).In(loc)
		rows := []map[string]any{
			{"timestamp": current.Format(time.RFC3339), "source_id": 9, "temperature": 99},
			{"timestamp": current.Format(time.RFC3339), "source_id": 8, "temperature": 0},
			{"timestamp": current.Add(time.Hour).Format(time.RFC3339), "source_id": 8, "temperature": -3.2},
			{"timestamp": current.Add(2 * time.Hour).Format(time.RFC3339), "source_id": 8, "temperature": nil},
			{"timestamp": current.Add(3 * time.Hour).Format(time.RFC3339), "source_id": 8, "temperature": 5.4},
		}
		w.Header().Set("Content-Type", "application/json")
		if e := json.NewEncoder(w).Encode(map[string]any{"sources": []map[string]any{{"id": 8, "observation_type": "forecast", "distance": 1355}, {"id": 9, "observation_type": "historical", "distance": 1400}}, "weather": rows}); e == nil {
			log.Print("D006 fixture baseline-accepted")
		}
	})
}
func main() {
	dir := os.Getenv("P014_FIXTURE_DIR")
	if dir == "" {
		dir = "/fixture"
	}
	addr := os.Getenv("P014_FIXTURE_ADDR")
	if addr == "" {
		addr = ":443"
	}
	srv := http.Server{Addr: addr, Handler: handler(time.Now), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}
