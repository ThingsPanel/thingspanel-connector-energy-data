// Test-only local TLS fixture. No provider requests or real observations.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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
	return url.Values{"start": {strconv.FormatInt(start.UnixMilli(), 10)}, "end": {strconv.FormatInt(start.AddDate(0, 0, 2).UnixMilli(), 10)}}.Encode()
}
func handler(clock func() time.Time) http.Handler {
	loc, e := time.LoadLocation("Europe/Vienna")
	if e != nil {
		panic(e)
	}
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != "api.awattar.at" {
			w.WriteHeader(400)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path != "/v1/marketdata" {
			w.WriteHeader(404)
			return
		}
		now := clock()
		q := fixedQuery(now, loc)
		if r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.RawQuery != q || r.RequestURI != "/v1/marketdata?"+q {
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
			log.Print("D003 fixture unexpected-response-attempt")
			w.WriteHeader(429)
			return
		}
		current := now.Truncate(time.Hour).In(loc)
		rows := []map[string]any{}
		// Synthetic scheduled exchange prices only, actual query window and actual runner clock.
		for _, p := range []struct {
			offset int
			v      float64
		}{{0, -50}, {1, 0}, {3, 125}} {
			from := current.Add(time.Duration(p.offset) * time.Hour)
			rows = append(rows, map[string]any{"start_timestamp": from.UnixMilli(), "end_timestamp": from.Add(time.Hour).UnixMilli(), "marketprice": p.v, "unit": "Eur/MWh"})
		}
		w.Header().Set("Content-Type", "application/json")
		if e := json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": rows}); e == nil {
			log.Print("D003 fixture baseline-accepted")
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
