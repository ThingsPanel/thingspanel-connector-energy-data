// Synthetic TLS provider. Never calls a real provider.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type state struct {
	Anchor int64  `json:"anchor"`
	Phase  string `json:"phase"`
}

// Exact published query encoding from the two D012 vouchers.
func query(region string) string {
	return "start=now&startOffset=-PT15M&filter=%7B%22PriceArea%22%3A%5B%22" + region + "%22%5D%7D"
}

func handler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// No redirects, query flexibility, write operations, credentials or body.
		var region string
		var value float64
		switch r.URL.Path {
		case "/api/energinet-dk1":
			region, value = "DK1", 100
		case "/api/energinet-dk2":
			region, value = "DK2", 200
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.RawQuery != query(region) ||
			r.RequestURI != r.URL.Path+"?"+query(region) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.ContentLength != 0 || len(r.TransferEncoding) != 0 || len(r.Trailer) != 0 ||
			(r.Body != nil && r.Body != http.NoBody) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for key, vals := range r.Header {
			switch key {
			case "Accept", "Accept-Encoding", "User-Agent", "Connection":
				if len(vals) != 1 {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			default:
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		var s state
		b, e := os.ReadFile(filepath.Join(dir, "state.json"))
		if e != nil || json.Unmarshal(b, &s) != nil || s.Anchor <= 0 || s.Anchor%300 != 0 ||
			(s.Phase != "baseline" && s.Phase != "recovery") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if s.Phase == "recovery" {
			value += 40
		}
		a := time.Unix(s.Anchor, 0).UTC()
		rows := []map[string]any{}
		for i := 0; i < 6; i++ {
			n := value
			if i == 5 {
				n = 0
			}
			rows = append(rows, map[string]any{"Minutes5UTC": a.Add(time.Duration(i) * 5 * time.Minute).Format("2006-01-02T15:04:05"), "PriceArea": region, "CO2Emission": n})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"dataset": "CO2EmisProg", "records": rows, "total": len(rows)})
	})
}
func main() {
	dir := os.Getenv("P014_FIXTURE_DIR")
	if dir == "" {
		dir = "/fixture"
	}
	addr := os.Getenv("P014_FIXTURE_ADDR")
	if addr == "" {
		addr = ":18443"
	}
	srv := http.Server{Addr: addr, Handler: handler(dir), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}
