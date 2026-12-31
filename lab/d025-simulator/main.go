// Test-only local TLS fixture. No provider requests or real observations.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

func fixedQuery(now time.Time, loc *time.Location) string {
	return "time=utc"
}
func handler(clock func() time.Time) http.Handler {
	loc, e := time.LoadLocation("UTC")
	if e != nil {
		panic(e)
	}
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != "api.forecast.solar" {
			w.WriteHeader(400)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path != "/estimate/51.5/-0.1/30/0/2" {
			w.WriteHeader(404)
			return
		}
		now := clock()
		q := fixedQuery(now, loc)
		if r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.RawQuery != q || r.RequestURI != "/estimate/51.5/-0.1/30/0/2?"+q {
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
			log.Print("D025 fixture unexpected-response-attempt")
			w.WriteHeader(429)
			return
		}
		current := now.Truncate(time.Hour).In(loc)
		rows := map[string]float64{}
		// Synthetic endpoint-keyed mean W. a is the orphan initial endpoint;
		// a+4 is separated by a gap; a+5 proves the later one-hour span.
		for _, p := range []struct {
			offset int
			v      float64
		}{{0, 999}, {1, 700}, {2, 0}, {4, 800}, {5, 900}} {
			end := current.Add(time.Duration(p.offset) * time.Hour)
			rows[end.UTC().Format(time.RFC3339)] = p.v
		}
		rows[current.Add(5*time.Hour+27*time.Minute).UTC().Format(time.RFC3339)] = 0

		w.Header().Set("Content-Type", "application/json")
		if e := json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"watts": rows}, "message": map[string]any{"code": 0, "type": "success", "info": map[string]any{"timezone": "UTC"}}}); e == nil {
			log.Print("D025 fixture baseline-accepted")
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
