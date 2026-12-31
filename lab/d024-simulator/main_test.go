package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSynthetic(t *testing.T) {
	dir := t.TempDir()
	h := handler(dir)
	for phase, code := range map[string]int{"baseline": 200, "repeat": 200, "older": 200, "future": 200, "interval": 200, "id": 200, "negative": 200, "missing": 200, "error": 503, "notfound": 404, "stale": 200, "recovery": 200} {
		b, _ := json.Marshal(State{Phase: phase, End: time.Now().Unix() - 30})
		if e := os.WriteFile(filepath.Join(dir, "state.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "https://data.fingrid.fi"+path, nil)
		r.RequestURI = r.URL.RequestURI()
		r.Header.Set("x-api-key", dummy)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("%s %d != %d", phase, w.Code, code)
		}
		if code == 200 {
			var obj map[string]any
			if e := json.Unmarshal(w.Body.Bytes(), &obj); e != nil {
				t.Fatal(e)
			}
			if phase == "recovery" && obj["value"] != float64(0) {
				t.Fatal("zero recovery")
			}
		}
	}
	for _, url := range []string{"https://data.fingrid.fi" + path + "?key=dummy", "https://invalid.local" + path, "https://data.fingrid.fi/other"} {
		r := httptest.NewRequest("GET", url, nil)
		r.RequestURI = r.URL.RequestURI()
		r.Header.Set("x-api-key", dummy)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unexpected path accepted")
		}
	}
	r := httptest.NewRequest("GET", "https://data.fingrid.fi"+path, nil)
	r.RequestURI = r.URL.RequestURI()
	r.Header.Set("x-api-key", "wrong")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("wrong key accepted")
	}
}
