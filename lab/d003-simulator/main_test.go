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
	loc, _ := time.LoadLocation("Europe/Vienna")
	q := fixedQuery(now, loc)
	if !strings.Contains(q, "end=1793055600000&start=1792879200000") {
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
		r.Host = "api.awattar.at"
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
		{"GET", "/v1/marketdata?" + q + "&start=1", "", "", 400}, {"GET", "/v1/marketdata?" + q + "&other=1", "", "", 400}, {"GET", "/v1/marketdata?", "", "", 400},
		{"GET", "/v1/marketdata?" + strings.Replace(q, "start=", "start=0", 1), "", "", 400}, {"GET", "/v1/%6darketdata?" + q, "", "", 400},
		{"GET", "/other?" + q, "", "", 404}, {"POST", "/v1/marketdata?" + q, "", "", 405}, {"GET", "/v1/marketdata?" + q, "Authorization", "", 400},
		{"GET", "/v1/marketdata?" + q, "X-HTTP-Method-Override", "", 400}, {"GET", "/v1/marketdata?" + q, "", "bad", 400},
	} {
		if status, _ := call(tc.method, tc.path, tc.header, tc.body); status != tc.code {
			t.Fatalf("%+v got %d", tc, status)
		}
	}
	code, d := call("GET", "/v1/marketdata?"+q, "", "")
	if code != 200 || len(d["data"].([]any)) != 3 || d["object"] != "list" {
		t.Fatal(code, d)
	}
	if code, _ = call("GET", "/v1/marketdata?"+q, "", ""); code != 429 {
		t.Fatal("unexpected second request accepted")
	}
}
