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
	if !strings.Contains(q, "region=DE&unit=EUR_PER_KWH&timezone=UTC&hours=48") {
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
		r.Host = "epexpredictor.batzill.com"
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
		{"GET", "/prices?" + q + "&region=DE", "", "", 400}, {"GET", "/prices?" + q + "&other=1", "", "", 400}, {"GET", "/prices?", "", "", 400},
		{"GET", "/prices?" + strings.Replace(q, "region=DE", "region=AT", 1), "", "", 400}, {"GET", "/%70rices?" + q, "", "", 400},
		{"GET", "/other?" + q, "", "", 404}, {"POST", "/prices?" + q, "", "", 405}, {"GET", "/prices?" + q, "Authorization", "", 400},
		{"GET", "/prices?" + q, "X-HTTP-Method-Override", "", 400}, {"GET", "/prices?" + q, "", "bad", 400},
	} {
		if status, _ := call(tc.method, tc.path, tc.header, tc.body); status != tc.code {
			t.Fatalf("%+v got %d", tc, status)
		}
	}
	code, d := call("GET", "/prices?"+q, "", "")
	if code != 200 || len(d["prices"].([]any)) != 3 || d["knownUntil"] != now.Add(15*time.Minute).Format(time.RFC3339) {
		t.Fatal(code, d)
	}
	if code, _ = call("GET", "/prices?"+q, "", ""); code != 429 {
		t.Fatal("unexpected second request accepted")
	}
}
