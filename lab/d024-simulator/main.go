package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const path = "/api/datasets/265/data/latest"
const dummy = "synthetic-fi265-lab-only-dummy"

type State struct {
	Phase string
	End   int64
}

func handler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != "data.fingrid.fi" || r.Method != "GET" || r.RequestURI != path || r.ContentLength != 0 || len(r.Header.Values("x-api-key")) != 1 || r.Header.Get("x-api-key") != dummy || r.Header.Get("Authorization") != "" {
			log.Print("D024 fixture rejected")
			w.WriteHeader(403)
			return
		}
		b, e := os.ReadFile(filepath.Join(dir, "state.json"))
		var s State
		if e != nil || json.Unmarshal(b, &s) != nil || s.End <= 0 {
			w.WriteHeader(500)
			return
		}
		end := time.Unix(s.End, 0).UTC()
		start := end.Add(-180 * time.Second)
		obj := map[string]any{"datasetId": 265, "value": 25.392, "startTime": start.Format(time.RFC3339Nano), "endTime": end.Format(time.RFC3339Nano)}
		switch s.Phase {
		case "baseline", "repeat":
		case "older":
			obj["startTime"] = start.Add(-180 * time.Second).Format(time.RFC3339Nano)
			obj["endTime"] = end.Add(-180 * time.Second).Format(time.RFC3339Nano)
		case "stale":
			obj["startTime"] = end.Add(-1200 * time.Second).Format(time.RFC3339Nano)
			obj["endTime"] = end.Add(-1020 * time.Second).Format(time.RFC3339Nano)
		case "future":
			obj["startTime"] = time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)
			obj["endTime"] = time.Now().UTC().Add(time.Hour + 180*time.Second).Format(time.RFC3339Nano)
		case "interval":
			obj["startTime"] = end.Add(-240 * time.Second).Format(time.RFC3339Nano)
		case "id":
			obj["datasetId"] = 266
		case "negative":
			obj["value"] = -1
		case "missing":
			delete(obj, "value")
		case "notfound":
			log.Print("D024 fixture served notfound")
			w.WriteHeader(404)
			return
		case "error":
			log.Print("D024 fixture served error")
			w.WriteHeader(503)
			return
		case "recovery":
			obj["value"] = 0
		default:
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if json.NewEncoder(w).Encode(obj) == nil {
			log.Print("D024 fixture served " + s.Phase)
		}
	})
}
func main() {
	dir := os.Getenv("P014_FIXTURE_DIR")
	if dir == "" {
		dir = "/fixture"
	}
	srv := http.Server{Addr: ":443", Handler: handler(dir), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServeTLS(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")))
}
