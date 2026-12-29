package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTempoFixtureExactPathsAndDate(t *testing.T) {
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	h := tempoFixtureHandler(func() time.Time { return now })
	for _, tc := range []struct {
		url, method, host, status string
		want                      int
	}{
		{"https://www.calendrier-tempo.fr/api/history?days=2", "GET", "www.calendrier-tempo.fr", "ok", 200},
		{"https://www.calendrier-tempo.fr/api/today", "GET", "www.calendrier-tempo.fr", "ok", 200},
		{"https://www.calendrier-tempo.fr/api/tomorrow", "GET", "www.calendrier-tempo.fr", "unavailable", 200},
		{"https://www.calendrier-tempo.fr/api/history?days=3", "GET", "www.calendrier-tempo.fr", "", 400},
		{"https://www.calendrier-tempo.fr/api/today", "POST", "www.calendrier-tempo.fr", "", 403},
		{"https://www.calendrier-tempo.fr/api/today", "GET", "wrong.example", "", 403},
	} {
		req := httptest.NewRequest(tc.method, tc.url, nil)
		req.Host = tc.host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("unexpected fixture gate: %d", w.Code)
		}
		if tc.status != "" {
			var obj map[string]any
			if json.Unmarshal(w.Body.Bytes(), &obj) != nil || obj["status"] != tc.status {
				t.Fatal("bad synthetic envelope")
			}
		}
	}
}
