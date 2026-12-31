// One scope only, disposable private TLS fixture. No provider calls.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const host = "api.carbonintensity.org.uk"

type scope struct {
	path                 string
	current, next, later int
}

func selected(kind string) (scope, bool) {
	switch kind {
	case "national":
		return scope{"/intensity/{from}/fw48h", 0, 11, 33}, true
	case "region13":
		return scope{"/regional/intensity/{from}/fw48h/regionid/13", 130, 131, 133}, true
	case "RG41":
		return scope{"/regional/intensity/{from}/fw48h/postcode/RG41", 410, 411, 413}, true
	}
	return scope{}, false
}
func handler(kind string, clock func() time.Time, emit func(string)) http.Handler {
	sc, ok := selected(kind)
	if !ok {
		panic("invalid D033 scope")
	}
	var accepted atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail := func(code int) { emit("D033 fixture request-rejected"); w.WriteHeader(code) }
		if r.TLS == nil || r.Host != host || r.Method != "GET" {
			fail(400)
			return
		}
		anchor := clock().UTC().Truncate(30 * time.Minute)
		path := strings.Replace(sc.path, "{from}", anchor.Format("2006-01-02T15:04Z"), 1)
		if r.URL.Path != path || r.RequestURI != path || r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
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
		rows := []map[string]any{}
		for _, item := range []struct{ offset, value int }{{0, sc.current}, {1, sc.next}, {3, sc.later}} {
			from := anchor.Add(time.Duration(item.offset) * 30 * time.Minute)
			rows = append(rows, map[string]any{"from": from.Format("2006-01-02T15:04Z"), "to": from.Add(30 * time.Minute).Format("2006-01-02T15:04Z"), "intensity": map[string]any{"forecast": item.value, "actual": 999}})
		}
		var payload any = rows
		if kind == "region13" {
			payload = map[string]any{"regionid": 13, "data": rows}
		}
		if kind == "RG41" {
			payload = map[string]any{"postcode": "RG41", "data": rows}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"data": payload}); err == nil {
			emit("D033 fixture baseline-accepted")
		}
	})
}
func main() {
	kind := os.Getenv("TP819_D033_KIND")
	if _, ok := selected(kind); !ok {
		log.Fatal("invalid D033 scope")
	}
	h := handler(kind, time.Now, func(s string) { log.Print(s) })
	srv := http.Server{Addr: ":443", Handler: h, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join("/fixture", "server.crt"), filepath.Join("/fixture", "server.key")))
}
