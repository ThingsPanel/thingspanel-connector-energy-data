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
)

type state struct {
	Anchor int64  `json:"anchor"`
	Phase  string `json:"phase"`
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
			json.NewEncoder(w).Encode(map[string]any{"dataset": "CO2EmisProg", "records": rows, "total": len(rows)})
			return
		default:
			w.WriteHeader(404)
		}

	})
	srv := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}
