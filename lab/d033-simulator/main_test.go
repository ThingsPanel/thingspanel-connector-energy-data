package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestD033ExactThreeTLSFixtures(t *testing.T) {
	now := time.Date(2026, 10, 25, 1, 15, 0, 0, time.UTC)
	for _, kind := range []string{"national", "region13", "RG41"} {
		t.Run(kind, func(t *testing.T) {
			sc, _ := selected(kind)
			events := []string{}
			srv := httptest.NewTLSServer(handler(kind, func() time.Time { return now }, func(s string) { events = append(events, s) }))
			defer srv.Close()
			req := func(path, method, host string, auth bool) int {
				r, e := http.NewRequest(method, srv.URL+path, nil)
				if e != nil {
					t.Fatal(e)
				}
				r.Host = host
				r.Header.Set("Accept", "application/json")
				if auth {
					r.Header.Set("Authorization", "Bearer fixture-denied")
				}
				resp, e := srv.Client().Do(r)
				if e != nil {
					t.Fatal(e)
				}
				defer resp.Body.Close()
				if resp.StatusCode == 200 {
					var body map[string]any
					if e = json.NewDecoder(resp.Body).Decode(&body); e != nil {
						t.Fatal(e)
					}
					data := body["data"]
					if kind == "region13" {
						scope := data.(map[string]any)
						if scope["regionid"] != float64(13) {
							t.Fatal("wrong scope")
						}
						data = scope["data"]
					}
					if kind == "RG41" {
						scope := data.(map[string]any)
						if scope["postcode"] != "RG41" {
							t.Fatal("wrong postcode")
						}
						data = scope["data"]
					}
					rows := data.([]any)
					if len(rows) != 3 {
						t.Fatal(rows)
					}
					for i, v := range []int{sc.current, sc.next, sc.later} {
						row := rows[i].(map[string]any)
						offset := []int{0, 1, 3}[i]
						want := now.Truncate(30 * time.Minute).Add(time.Duration(offset) * 30 * time.Minute)
						if row["from"] != want.Format("2006-01-02T15:04Z") || row["to"] != want.Add(30*time.Minute).Format("2006-01-02T15:04Z") {
							t.Fatal("bad periods")
						}
						if row["intensity"].(map[string]any)["forecast"] != float64(v) {
							t.Fatal("bad fixture value")
						}
					}
				}
				return resp.StatusCode
			}
			path := strings.Replace(sc.path, "{from}", "2026-10-25T01:00Z", 1)
			for _, tc := range []struct {
				path, method, host string
				auth               bool
			}{
				{path + "?x=1", "GET", host, false}, {path, "POST", host, false}, {path, "GET", "invalid.test", false}, {path, "GET", host, true}, {strings.Replace(path, "01:00Z", "00:30Z", 1), "GET", host, false},
			} {
				if req(tc.path, tc.method, tc.host, tc.auth) != 400 {
					t.Fatal("wrong fixture request accepted", tc)
				}
			}
			if req(path, "GET", host, false) != 200 || req(path, "GET", host, false) != 429 {
				t.Fatal("one accepted GET not enforced")
			}
			accepted, rejected := 0, 0
			for _, s := range events {
				if s == "D033 fixture baseline-accepted" {
					accepted++
				}
				if s == "D033 fixture request-rejected" {
					rejected++
				}
			}
			if accepted != 1 || rejected != 6 {
				t.Fatal(events)
			}
			r := httptest.NewRequest("GET", "http://"+host+path, nil)
			r.Header.Set("Accept", "application/json")
			w := httptest.NewRecorder()
			handler(kind, func() time.Time { return now }, func(string) {}).ServeHTTP(w, r)
			if w.Code != 400 {
				t.Fatal("cleartext accepted")
			}
		})
	}
}
