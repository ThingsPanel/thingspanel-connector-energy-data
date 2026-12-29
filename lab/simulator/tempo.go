package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// Only the isolated stock CI listener calls this independent synthetic
// provider; the connector itself retains the real fixed production HTTPS name.
func tempoFixtureHandler(now func() time.Time) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "www.calendrier-tempo.fr" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		loc, err := time.LoadLocation("Europe/Paris")
		if err != nil {
			w.WriteHeader(503)
			return
		}
		d := now().In(loc)
		day := func(t time.Time) string { return t.Format("2006-01-02") }
		var body any
		role := ""
		switch r.URL.Path {
		case "/api/history":
			if r.URL.RawQuery != "days=2" {
				w.WriteHeader(400)
				return
			}
			role = "history"
			body = map[string]any{"status": "ok", "history": []map[string]any{{"date": day(d.AddDate(0, 0, -1)), "couleur_reelle": "BLEU"}, {"date": day(d), "couleur_reelle": "BLANC"}}}
		case "/api/today":
			if r.URL.RawQuery != "" {
				w.WriteHeader(400)
				return
			}
			role = "today"
			body = map[string]any{"status": "ok", "date": day(d), "couleur": "BLANC", "code": 2, "tarif": map[string]int{"hp": 999, "hc": 999}}
		case "/api/tomorrow":
			if r.URL.RawQuery != "" {
				w.WriteHeader(400)
				return
			}
			role = "tomorrow"
			if d.Hour() < 11 {
				body = map[string]any{"status": "unavailable", "code": 0}
			} else {
				body = map[string]any{"status": "ok", "date": day(d.AddDate(0, 0, 1)), "couleur": "ROUGE", "code": 3}
			}
		default:
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
		log.Printf("tempo_fixture role=%s day=%s", role, day(d))
	})
}
