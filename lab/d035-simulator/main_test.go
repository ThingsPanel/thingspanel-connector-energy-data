package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestD035FixtureExactTLSAndDST(t *testing.T) {
	for _, tc := range []struct{ now, start, end string }{{"2026-03-29T12:00:00Z", "2026-03-29T00:00:00Z", "2026-03-30T23:00:00Z"}, {"2026-10-25T12:00:00Z", "2026-10-24T23:00:00Z", "2026-10-27T00:00:00Z"}} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		q := queryWindow(now)
		v, _ := url.ParseQuery(q)
		if v.Get("period_from") != tc.start || v.Get("period_to") != tc.end || v.Get("page_size") != "200" {
			t.Fatal(v)
		}
		events := []string{}
		s := httptest.NewTLSServer(handler(func() time.Time { return now }, func(x string) { events = append(events, x) }))
		req := func(p, m, h string, auth bool) int {
			r, e := http.NewRequest(m, s.URL+p, nil)
			if e != nil {
				t.Fatal(e)
			}
			r.Host = h
			r.Header.Set("Accept", "application/json")
			if auth {
				r.Header.Set("Authorization", "synthetic")
			}
			resp, e := s.Client().Do(r)
			if e != nil {
				t.Fatal(e)
			}
			defer resp.Body.Close()
			if resp.StatusCode == 200 {
				var b map[string]any
				if e = json.NewDecoder(resp.Body).Decode(&b); e != nil {
					t.Fatal(e)
				}
				if b["next"] != nil || b["count"] != float64(3) {
					t.Fatal(b)
				}
				rows := b["results"].([]any)
				for i, w := range []int{33, 0, -5} {
					r := rows[i].(map[string]any)
					if r["payment_method"] != nil || r["value_inc_vat"] != float64(w) || r["valid_from"] != now.Truncate(30*time.Minute).Add(time.Duration([]int{3, 1, 0}[i])*30*time.Minute).Format(time.RFC3339) {
						t.Fatal(r)
					}
				}
			}
			return resp.StatusCode
		}
		p := path + "?" + q
		for _, bad := range []struct {
			p, m, h string
			a       bool
		}{{p + "&page_size=200", "GET", host, false}, {strings.Replace(p, "page_size=200", "page_size=1", 1), "GET", host, false}, {p + "&other=1", "GET", host, false}, {p, "POST", host, false}, {p, "GET", "bad.invalid", false}, {p, "GET", host, true}, {strings.Replace(p, "-C/", "-A/", 1), "GET", host, false}} {
			if req(bad.p, bad.m, bad.h, bad.a) != 400 {
				t.Fatal(bad)
			}
		}
		if req(p, "GET", host, false) != 200 || req(p, "GET", host, false) != 429 {
			t.Fatal("one GET guard")
		}
		a, b := 0, 0
		for _, x := range events {
			if x == "D035 fixture baseline-accepted" {
				a++
			}
			if x == "D035 fixture request-rejected" {
				b++
			}
		}
		if a != 1 || b != 8 {
			t.Fatal(events)
		}
		s.Close()
		r := httptest.NewRequest("GET", "http://"+host+p, nil)
		r.Header.Set("Accept", "application/json")
		w := httptest.NewRecorder()
		handler(func() time.Time { return now }, func(string) {}).ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatal("cleartext accepted")
		}
	}
}
