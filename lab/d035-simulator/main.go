// Single synthetic public-price scope on a private TLS listener. No provider requests.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

const host = "api.oegb-kraken.energy"
const path = "/v1/products/AGILE-FLEX-22-11-25/electricity-tariffs/E-1R-AGILE-FLEX-22-11-25-C/standard-unit-rates/"

func queryWindow(now time.Time) string {
	loc, e := time.LoadLocation("Europe/London")
	if e != nil {
		panic("fixture timezone unavailable")
	}
	day := now.In(loc)
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	return url.Values{"page_size": {"200"}, "period_from": {start.UTC().Format(time.RFC3339)}, "period_to": {start.AddDate(0, 0, 2).UTC().Format(time.RFC3339)}}.Encode()
}
func handler(clock func() time.Time, emit func(string)) http.Handler {
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail := func(code int) { emit("D035 fixture request-rejected"); w.WriteHeader(code) }
		now := clock()
		q := queryWindow(now)
		if r.TLS == nil || r.Host != host || r.Method != "GET" || r.URL.Path != path || r.URL.RawPath != "" || r.URL.RawQuery != q || r.RequestURI != path+"?"+q || r.URL.ForceQuery {
			fail(400)
			return
		}
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 || len(r.Trailer) > 0 || (r.Body != nil && r.Body != http.NoBody) {
			fail(400)
			return
		}
		for k, v := range r.Header {
			switch k {
			case "Accept", "Accept-Encoding", "User-Agent", "Connection":
				if len(v) != 1 {
					fail(400)
					return
				}
			default:
				fail(400)
				return
			}
		}
		if r.Header.Get("Accept") != "application/json" {
			fail(400)
			return
		}
		if accepted.Add(1) != 1 {
			fail(429)
			return
		}
		anchor := now.UTC().Truncate(30 * time.Minute)
		rows := []map[string]any{}
		// Provider default order newest first. VAT-exclusive values intentionally
		// differ, so a wrong field mapping fails platform values.
		for _, item := range []struct{ offset, inc, exc int }{{3, 33, 31}, {1, 0, 0}, {0, -5, -4}} {
			from := anchor.Add(time.Duration(item.offset) * 30 * time.Minute)
			rows = append(rows, map[string]any{"valid_from": from.Format(time.RFC3339), "valid_to": from.Add(30 * time.Minute).Format(time.RFC3339), "value_inc_vat": item.inc, "value_exc_vat": item.exc, "payment_method": nil})
		}
		w.Header().Set("Content-Type", "application/json")
		if e := json.NewEncoder(w).Encode(map[string]any{"count": 3, "next": nil, "previous": nil, "results": rows}); e == nil {
			emit("D035 fixture baseline-accepted")
		}
	})
}
func main() {
	srv := http.Server{Addr: ":443", Handler: handler(time.Now, func(s string) { log.Print(s) }), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join("/fixture", "server.crt"), filepath.Join("/fixture", "server.key")))
}
