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
	loc, _ := time.LoadLocation("Europe/Berlin")
	q := fixedQuery(now, loc)
	if !strings.Contains(q, "date=2026-10-25&last_date=2026-10-27") {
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
		r.Host = "api.brightsky.dev"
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
		{"GET", "/weather?" + q + "&lat=52.52", "", "", 400}, {"GET", "/weather?" + q + "&other=1", "", "", 400}, {"GET", "/weather?", "", "", 400},
		{"GET", "/weather?" + strings.Replace(q, "date=2026-10-25", "date=2026-10-24", 1), "", "", 400}, {"GET", "/%77eather?" + q, "", "", 400},
		{"GET", "/other?" + q, "", "", 404}, {"POST", "/weather?" + q, "", "", 405}, {"GET", "/weather?" + q, "Authorization", "", 400},
		{"GET", "/weather?" + q, "X-HTTP-Method-Override", "", 400}, {"GET", "/weather?" + q, "", "bad", 400},
	} {
		if status, _ := call(tc.method, tc.path, tc.header, tc.body); status != tc.code {
			t.Fatalf("%+v got %d", tc, status)
		}
	}
	code, d := call("GET", "/weather?"+q, "", "")
	if code != 200 || len(d["weather"].([]any)) != 5 || len(d["sources"].([]any)) != 2 {
		t.Fatal(code, d)
	}
	if code, _ = call("GET", "/weather?"+q, "", ""); code != 429 {
		t.Fatal("unexpected second request accepted")
	}
}
