package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExactLocalSurface(t *testing.T) {
	now := time.Date(2026, 10, 25, 0, 15, 0, 0, time.UTC)
	loc, _ := time.LoadLocation("UTC")
	q := fixedQuery(now, loc)
	if !strings.Contains(q, "time=utc") {
		t.Fatal(q)
	}
	s := httptest.NewTLSServer(handler(func() time.Time { return now }))
	defer s.Close()
	c := s.Client()
	call := func(method, path, header, body string) (int, map[string]any) {
		var r *http.Request
		if body == "" {
			r, _ = http.NewRequest(method, s.URL+path, nil)
		} else {
			r, _ = http.NewRequest(method, s.URL+path, strings.NewReader(body))
		}
		r.Host = "api.forecast.solar"
		if header != "" {
			r.Header.Set(header, "bad")
		}
		resp, e := c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var d map[string]any
		if resp.StatusCode == 200 {
			if e = json.NewDecoder(resp.Body).Decode(&d); e != nil {
				t.Fatal(e)
			}
		}
		return resp.StatusCode, d
	}
	for _, tc := range []struct {
		method, path, header, body string
		code                       int
	}{
		{"GET", "/estimate/51.5/-0.1/30/0/2?" + q + "&time=utc", "", "", 400}, {"GET", "/estimate/51.5/-0.1/30/0/2?" + q + "&full=1&resolution=60", "", "", 400}, {"GET", "/estimate/51.5/-0.1/30/0/2?" + q + "&other=1", "", "", 400}, {"GET", "/estimate/51.5/-0.1/30/0/2?", "", "", 400},
		{"GET", "/estimate/51.5/-0.1/30/0/2?" + strings.Replace(q, "time=utc", "time=local", 1), "", "", 400}, {"GET", "/%65stimate/51.5/-0.1/30/0/2?" + q, "", "", 400},
		{"GET", "/other?" + q, "", "", 404}, {"POST", "/estimate/51.5/-0.1/30/0/2?" + q, "", "", 405}, {"GET", "/estimate/51.5/-0.1/30/0/2?" + q, "Authorization", "", 400},
		{"GET", "/estimate/51.5/-0.1/30/0/2?" + q, "X-HTTP-Method-Override", "", 400}, {"GET", "/estimate/51.5/-0.1/30/0/2?" + q, "", "bad", 400},
	} {
		if status, _ := call(tc.method, tc.path, tc.header, tc.body); status != tc.code {
			t.Fatalf("%+v got %d", tc, status)
		}
	}
	code, d := call("GET", "/estimate/51.5/-0.1/30/0/2?"+q, "", "")
	if code != 200 {
		t.Fatal(code)
	}
	m := d["result"].(map[string]any)["watts"].(map[string]any)
	if len(m) != 6 || m[now.Truncate(time.Hour).Add(time.Hour).Format(time.RFC3339)] != 700.0 || m[now.Truncate(time.Hour).Add(2*time.Hour).Format(time.RFC3339)] != 0.0 {
		t.Fatal("incorrect synthetic end-key map")
	}
	if d["message"].(map[string]any)["info"].(map[string]any)["timezone"] != "UTC" {
		t.Fatal("missing UTC metadata")
	}

	if code, _ = call("GET", "/estimate/51.5/-0.1/30/0/2?"+q, "", ""); code != 429 {
		t.Fatal("unexpected second request accepted")
	}
}
