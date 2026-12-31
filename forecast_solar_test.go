package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func solarVoucher(t *testing.T) map[string]any {
	t.Helper()
	raw, e := os.ReadFile("provider-configs/review/D025-forecast-solar-public-utc.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var v map[string]any
	if e = json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func solarConfig(t *testing.T) energyConfig {
	t.Helper()
	v := solarVoucher(t)
	b, _ := json.Marshal(v["energy_config"])
	wire, _ := json.Marshal(map[string]any{"energy_config": string(b), "auth_type": "none"})
	if len(wire) > 999 {
		t.Fatal("legacy textarea budget")
	}
	c, e := parseConfig(map[string]any{"energy_config": string(b), "auth_type": "none"})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func solarDoc(t *testing.T, rows string, zone string) any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(`{"result":{"watts":` + rows + `},"message":{"code":0,"type":"success","info":{"timezone":"` + zone + `"}}}`))
	d.UseNumber()
	var v any
	if e := d.Decode(&v); e != nil {
		t.Fatal(e)
	}
	return v
}
func solarTS(t *testing.T, s string) time.Time {
	t.Helper()
	x, e := time.Parse(time.RFC3339, s)
	if e != nil {
		t.Fatal(e)
	}
	return x
}
func TestD025StrictPublicOnly(t *testing.T) {
	_ = solarConfig(t)
	for _, tc := range []struct {
		k string
		v any
	}{
		{"provider_id", "foreign"}, {"record_mode", "object"}, {"timezone", ""}, {"market_timezone", "Europe/London"}, {"timestamp_mode", "local"},
		{"metric", "energy"}, {"series_type", "actual"}, {"input_unit", "kW"}, {"duration_seconds", 1800}, {"source_id", "other"}, {"lock_auth", false}, {"region", "GB"},
		{"rate_group", "other"}, {"min_request_gap_seconds", 309}, {"interval_seconds", 300}, {"root_guards", []any{}}, {"data_license", "CC BY"}, {"data_source_url", "https://evil.example"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&full=1&resolution=15"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&full=1&resolution=60"},
		{"endpoint", "https://api.forecast.solar/key/estimate/51.5/-0.1/30/0/2?time=utc"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2/30/0/2?time=utc"},
		{"endpoint", "https://api.forecast.solar:443/estimate/51.5/-0.1/30/0/2?time=utc"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&time=utc"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&x=1"},
		{"endpoint", "https://api.forecast.solar/estimate/91/-0.1/30/0/2?time=utc"},
		{"endpoint", "https://api.forecast.solar/key/estimate/51.5/-0.1/30/0/2?time=utc&full=1&resolution=60"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2/30/0/2?time=utc&full=1&resolution=60"},
		{"endpoint", "https://api.forecast.solar:443/estimate/51.5/-0.1/30/0/2?time=utc&full=1&resolution=60"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&time=utc&full=1&resolution=60"},
		{"endpoint", "https://api.forecast.solar/estimate/51.5/-0.1/30/0/2?time=utc&full=1&resolution=60&x=1"},
		{"auth", map[string]any{"type": "bearer"}},
	} {
		t.Run(tc.k+":"+fmtValue(tc.v), func(t *testing.T) {
			v := solarVoucher(t)
			v["energy_config"].(map[string]any)[tc.k] = tc.v
			if _, e := parseConfig(v); e == nil {
				t.Fatal("unsafe config accepted")
			}
		})
	}
	for _, v := range []map[string]any{{"auth_type": "bearer"}, {"auth_token": "synthetic-not-a-secret"}, {"auth_header_name": "x-test"}} {
		w := solarVoucher(t)
		for k, val := range v {
			w[k] = val
		}
		if _, e := parseConfig(w); e == nil {
			t.Fatal("auth override accepted")
		}
	}
}
func fmtValue(x any) string { b, _ := json.Marshal(x); return string(b) }

func TestD025EndKeyGapAndZero(t *testing.T) {
	c := solarConfig(t)
	now := solarTS(t, "2026-12-31T10:30:00Z")
	doc := solarDoc(t, `{"2026-12-31T15:00:00Z":900,"2026-12-31T12:00:00+00:00":0,"2026-12-31T10:00:00Z":999,"2026-12-31T11:00:00Z":700,"2026-12-31T14:00:00Z":800,"2026-12-31T15:27:00Z":0}`, "Europe/London")
	got, e := normalize(c, doc, now)
	if e != nil {
		t.Fatal(e)
	}
	want := []struct {
		from, to string
		v        float64
	}{{"2026-12-31T10:00:00Z", "2026-12-31T11:00:00Z", 700}, {"2026-12-31T11:00:00Z", "2026-12-31T12:00:00Z", 0}, {"2026-12-31T14:00:00Z", "2026-12-31T15:00:00Z", 900}}
	if len(got.Periods) != len(want) || got.Gaps != 1 || got.Unit != "W" {
		t.Fatal(got)
	}
	for i, p := range got.Periods {
		w := want[i]
		if !p.Start.Equal(solarTS(t, w.from)) || !p.End.Equal(solarTS(t, w.to)) || p.Value != w.v {
			t.Fatal("old start-key or gap mapping", p)
		}
	}
	s, _ := got.sample(c, now)
	if s.Values["current_value"] != 700.0 || s.Values["next_value"] != 0.0 || s.Values["series_type"] != "forecast" {
		t.Fatal("end-key mapping or zero not preserved")
	}
	s, _ = got.sample(c, solarTS(t, "2026-12-31T13:00:00Z"))
	if s.Values["has_current"] != false {
		t.Fatal("gap fabricated")
	}
	if _, exists := s.Values["current_value"]; exists {
		t.Fatal("gap value fabricated")
	}
	b, _ := json.Marshal(s.Values)
	if strings.Contains(string(b), "51.5") || strings.Contains(string(b), "api.forecast.solar/estimate") {
		t.Fatal("site endpoint leaked")
	}
}

func TestD025DSTAndLocalDayWindow(t *testing.T) {
	c := solarConfig(t)
	for _, tc := range []struct{ now, rows string }{
		{"2026-10-25T01:15:00Z", `{"2026-10-25T00:00:00Z":0,"2026-10-25T01:00:00Z":100,"2026-10-25T02:00:00Z":200}`},
		{"2026-03-29T01:15:00Z", `{"2026-03-29T00:00:00Z":0,"2026-03-29T01:00:00Z":100,"2026-03-29T02:00:00Z":200}`},
		{"2026-12-31T23:45:00Z", `{"2026-12-31T23:00:00Z":0,"2027-01-01T00:00:00Z":100,"2027-01-01T01:00:00Z":200}`},
	} {
		got, e := normalize(c, solarDoc(t, tc.rows, "Europe/Berlin"), solarTS(t, tc.now))
		if e != nil || len(got.Periods) != 2 || got.Periods[0].End.Sub(got.Periods[0].Start) != time.Hour {
			t.Fatal(tc.now, e)
		}
	}
	// Exactly end of tomorrow allowed; later than source-local midnight denied.
	now := solarTS(t, "2026-12-31T12:00:00Z")
	for _, rows := range []string{
		`{"2027-01-01T21:00:00Z":0,"2027-01-01T22:00:00Z":1,"2027-01-01T23:00:00Z":2}`,
	} {
		if _, e := normalize(c, solarDoc(t, rows, "Europe/Berlin"), now); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := normalize(c, solarDoc(t, `{"2027-01-01T23:00:00Z":0,"2027-01-02T00:00:00Z":1}`, "Europe/Berlin"), now); e == nil {
		t.Fatal("outside window")
	}
}
func TestD025RejectMalformedAndPartial(t *testing.T) {
	c := solarConfig(t)
	now := solarTS(t, "2026-12-31T10:30:00Z")
	for _, rows := range []string{
		`{}`, `{"2026-12-31T10:00:00Z":1}`, `{"2026-12-31T10:00:00Z":1,"2026-12-31T12:00:00Z":2}`,
		`{"2026-12-31T10:00:00Z":1,"2026-12-31T10:30:00Z":2}`,
		`{"2026-12-31 10:00:00":1,"2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00-00:00":1,"2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00+01:00":1,"2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00Z":1,"2026-12-31T10:00:00+00:00":2,"2026-12-31T11:00:00Z":3}`,
		`{"2026-12-31T10:00:00Z":-1,"2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00Z":null,"2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00Z":"1","2026-12-31T11:00:00Z":2}`,
		`{"2026-12-31T10:00:00Z":1e999,"2026-12-31T11:00:00Z":2}`,
	} {
		if _, e := normalize(c, solarDoc(t, rows, "Europe/London"), now); e == nil {
			t.Fatal("accepted malformed watts map")
		}
	}
	rows := `{"2026-12-31T10:00:00Z":1,"2026-12-31T11:00:00Z":2}`
	for _, zone := range []string{"", "Local", "fake-zone"} {
		if _, e := normalize(c, solarDoc(t, rows, zone), now); e == nil {
			t.Fatal("missing explicit provider timezone accepted")
		}
	}
}
func TestD025ExactGETAndDuplicateJSONRateHold(t *testing.T) {
	c := solarConfig(t)
	now := time.Now().UTC()
	resetProcessRates()
	defer resetProcessRates()
	calls := 0
	good := `{"result":{"watts":{"2026-12-31T10:00:00Z":1,"2026-12-31T10:00:00Z":2,"2026-12-31T11:00:00Z":3}},"message":{"code":0,"info":{"timezone":"UTC"}}}`
	client := &http.Client{Transport: rateReviewTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != c.Endpoint || r.Header.Get("Authorization") != "" || r.Header.Get("Accept") != "application/json" || r.Body != nil {
			t.Fatal("changed real query/identity")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(good))}, nil
	})}
	if _, e := fetchSeries(context.Background(), c, client, now); e == nil {
		t.Fatal("duplicate raw JSON key accepted")
	}
	if _, e := fetchSeries(context.Background(), c, client, now.Add(time.Second)); e == nil || calls != 1 {
		t.Fatal("group rate not held")
	}
	resetProcessRates()
	calls = 0
	client.Transport = rateReviewTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	var pe *pollError
	if _, e := fetchSeries(context.Background(), c, client, now); !errors.As(e, &pe) || pe.retryAfter < time.Hour {
		t.Fatal("rolling public hourly quota not retained")
	}
	if _, e := fetchSeries(context.Background(), c, client, now.Add(310*time.Second)); e == nil || calls != 1 {
		t.Fatal("429 hold escaped")
	}
}
