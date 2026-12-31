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
	return "region=DE&unit=EUR_PER_KWH&timezone=UTC&hours=48"
}
func handler(clock func() time.Time) http.Handler {
	loc, e := time.LoadLocation("UTC")
	if e != nil {
		panic(e)
	}
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != "epexpredictor.batzill.com" {
			w.WriteHeader(400)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path != "/prices" {
			w.WriteHeader(404)
			return
		}
		now := clock()
		q := fixedQuery(now, loc)
		if r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.RawQuery != q || r.RequestURI != "/prices?"+q {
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
			log.Print("D020 fixture unexpected-response-attempt")
			w.WriteHeader(429)
			return
		}
		current := now.Truncate(15 * time.Minute).In(loc)
		rows := []map[string]any{}
		// Synthetic mixed forecast planning prices only, actual query window and actual runner clock.
		for _, p := range []struct {
			offset int
			v      float64
		}{{0, -.05}, {1, 0}, {3, .125}} {
			from := current.Add(time.Duration(p.offset) * 15 * time.Minute)
			rows = append(rows, map[string]any{"startsAt": from.UTC().Format(time.RFC3339), "total": p.v})
		}
		w.Header().Set("Content-Type", "application/json")
		if e := json.NewEncoder(w).Encode(map[string]any{"knownUntil": current.Add(15 * time.Minute).UTC().Format(time.RFC3339), "prices": rows}); e == nil {
			log.Print("D020 fixture baseline-accepted")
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
