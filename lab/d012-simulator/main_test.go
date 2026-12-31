package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExactD012Surface(t *testing.T) {
	dir := t.TempDir()
	setState := func(phase string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"anchor":1800000000,"phase":"`+phase+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	setState("baseline")
	s := httptest.NewTLSServer(handler(dir))
	defer s.Close()
	c := s.Client()
	for _, phase := range []string{"baseline", "recovery"} {
		setState(phase)
		for _, region := range []string{"DK1", "DK2"} {
			u := s.URL + "/api/energinet-" + strings.ToLower(region) + "?" + query(region)
			req, _ := http.NewRequest("GET", u, nil)
			req.Header.Set("Accept", "application/json")
			resp, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Dataset string
				Records []struct {
					PriceArea   string
					CO2Emission float64
				}
				Total int
			}
			err = json.NewDecoder(resp.Body).Decode(&payload)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 200 || payload.Dataset != "CO2EmisProg" || payload.Total != 6 || len(payload.Records) != 6 {
				t.Fatal("positive failed", region, phase, resp.StatusCode, err)
			}
			base := 100.
			if region == "DK2" {
				base = 200
			}
			if phase == "recovery" {
				base += 40
			}
			for i, row := range payload.Records {
				expected := base
				if i == 5 {
					expected = 0
				}
				if row.PriceArea != region || row.CO2Emission != expected {
					t.Fatal("wrong regional signal")
				}
			}
		}
	}
	q := query("DK1")
	path := "/api/energinet-dk1"
	cases := []struct {
		method, path, header, body string
		code                       int
	}{
		{"GET", path + "?" + q + "&start=now", "", "", 400},
		{"GET", path + "?" + q + "&write=true", "", "", 400},
		{"GET", path + "?", "", "", 400},
		{"GET", path + "?" + query("DK2"), "", "", 400},
		{"GET", path + "?" + q + "&", "", "", 400},
		{"GET", "/api/%65nerginet-dk1?" + q, "", "", 400},
		{"GET", "/api/energy-charts-de-lu?" + q, "", "", 404},
		{"GET", "/api/energinet-dk1/other?" + q, "", "", 404},
		{"POST", path + "?" + q, "", "", 405},
		{"GET", path + "?" + q, "Authorization", "", 400},
		{"GET", path + "?" + q, "X-HTTP-Method-Override", "", 400},
		{"GET", path + "?" + q, "Content-Type", "", 400},
		{"GET", path + "?" + q, "", "write", 400},
	}
	for _, tc := range cases {
		var req *http.Request
		if tc.body != "" {
			req, _ = http.NewRequest(tc.method, s.URL+tc.path, strings.NewReader(tc.body))
		} else {
			req, _ = http.NewRequest(tc.method, s.URL+tc.path, nil)
		}
		if tc.header != "" {
			req.Header.Set(tc.header, "test")
		}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != tc.code {
			t.Errorf("%+v got %d", tc, r.StatusCode)
		}
	}
	setState("unknown")
	r, err := c.Get(s.URL + path + "?" + q)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 503 {
		t.Fatal("unknown phase accepted")
	}
	plain := httptest.NewRecorder()
	handler(dir).ServeHTTP(plain, httptest.NewRequest("GET", path+"?"+q, nil))
	if plain.Code != 400 {
		t.Fatal("plaintext accepted")
	}
}
