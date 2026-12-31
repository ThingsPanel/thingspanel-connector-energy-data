package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func loadD006(t *testing.T) energyConfig {
	t.Helper()
	b, e := os.ReadFile("provider-configs/review/D006-brightsky-berlin.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var voucher map[string]any
	if e = json.Unmarshal(b, &voucher); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(voucher)
	if e != nil {
		t.Fatal(e)
	}
	return c
}

const d006Mixed = `{"sources":[{"id":8,"observation_type":"forecast","distance":1355},{"id":9,"observation_type":"historical","distance":1400}],"weather":[{"timestamp":"2026-10-25T01:00:00+02:00","source_id":9,"temperature":99},{"timestamp":"2026-10-25T02:00:00+02:00","source_id":8,"temperature":0},{"timestamp":"2026-10-25T02:00:00+01:00","source_id":8,"temperature":null},{"timestamp":"2026-10-25T03:00:00+01:00","source_id":8,"temperature":-3.2}]}`

func TestD006SourceJoinedForecastAndDST(t *testing.T) {
	c := loadD006(t)
	now := ts("2026-10-25T00:15:00Z")
	d, e := normalize(c, decode(t, d006Mixed), now)
	if e != nil || len(d.Periods) != 2 || d.Gaps != 1 || d.Periods[0].Value != 0 || d.Periods[1].Value != -3.2 || !d.Periods[0].Start.Equal(ts("2026-10-25T00:00:00Z")) || !d.Periods[1].Start.Equal(ts("2026-10-25T02:00:00Z")) {
		t.Fatalf("bad forecast %+v %v", d, e)
	}
	sm, _ := d.sample(c, now)
	if sm.Values["series_type"] != "forecast" || sm.Values["current_value"] != float64(0) || sm.Values["next_value"] != float64(-3.2) || sm.Values["attribution"] != c.Attribution || sm.Values["latest_completed_value"] != nil {
		t.Fatal(sm)
	}
	for _, b := range []string{
		strings.Replace(d006Mixed, `"source_id":8,"temperature":0`, `"source_id":99,"temperature":0`, 1),
		strings.Replace(d006Mixed, `"id":9`, `"id":8`, 1),
		strings.Replace(d006Mixed, `"source_id":8,"temperature":0`, `"source_id":"8","temperature":0`, 1),
		strings.Replace(d006Mixed, `"temperature":0`, `"temperature":"0"`, 1),
		strings.Replace(d006Mixed, `,"temperature":0`, "", 1),
		strings.Replace(d006Mixed, "2026-10-25T02:00:00+01:00", "2026-10-25T02:00:00+02:00", 1),
		strings.Replace(d006Mixed, "2026-10-25T03:00:00+01:00", "2026-10-25T03:00:00+05:00", 1),
		strings.Replace(d006Mixed, "2026-10-25T03:00:00+01:00", "2026-10-29T03:00:00+01:00", 1),
		strings.Replace(d006Mixed, `"distance":1355`, `"distance":16000`, 1),
		strings.ReplaceAll(d006Mixed, `"observation_type":"forecast"`, `"observation_type":"current"`),
	} {
		if _, e = normalize(c, decode(t, b), now); e == nil {
			t.Fatal("unsafe payload accepted")
		}
	}
}
func TestD006ActualRuntimeRequestAndRollover(t *testing.T) {
	c := loadD006(t)
	now := ts("2026-10-25T00:15:00Z")
	u, _ := endpointFor(c, ts("2026-10-24T22:30:00Z"))
	if u.Query().Get("date") != "2026-10-25" || u.Query().Get("last_date") != "2026-10-27" {
		t.Fatal(u)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/weather" || q.Get("date") != "2026-10-25" || q.Get("last_date") != "2026-10-27" || q.Get("tz") != "Europe/Berlin" || q.Get("units") != "dwd" || len(q) != 7 || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(d006Mixed))
	}))
	defer s.Close()
	c.Endpoint = strings.Replace(c.Endpoint, "https://api.brightsky.dev", s.URL, 1)
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	c.RateGroup = "d006-fixture-unique" // isolated group only after production config validation
	d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
	if e != nil || d.Gaps != 1 {
		t.Fatal(d, e)
	}
	if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), now.Add(time.Second)); e == nil {
		t.Fatal("rate limit bypass")
	}
	bad := loadD006(t)
	bad.Endpoint = strings.Replace(bad.Endpoint, "units=dwd", "units=si", 1)
	if bad.validate() == nil {
		t.Fatal("wrong units")
	}
	bad = loadD006(t)
	bad.SeriesType = "actual"
	if bad.validate() == nil {
		t.Fatal("forecast mislabeled actual")
	}
}

func TestD006FullStockVoucherAndBoundary(t *testing.T) {
	raw, e := os.ReadFile("provider-configs/review/D006-brightsky-berlin.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var wrapper map[string]json.RawMessage
	if e = json.Unmarshal(raw, &wrapper); e != nil {
		t.Fatal(e)
	}
	// Exact stock API voucher structure: compact JSON object nested as a string.
	compact, e := json.Marshal(map[string]string{"energy_config": string(wrapper["energy_config"])})
	if e != nil || len(compact) > 999 {
		t.Fatal("stock API capacity", len(compact), e)
	}
	var voucher map[string]any
	if e = json.Unmarshal(compact, &voucher); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(voucher)
	if e != nil || !c.BrightSkyForecast {
		t.Fatal("stock API voucher", e)
	}
	u, e := endpointFor(c, ts("2026-03-28T23:30:00Z"))
	if e != nil || u.Query().Get("date") != "2026-03-29" || u.Query().Get("last_date") != "2026-03-31" ||
		u.Query().Has("start") || u.Query().Has("end") || len(u.Query()) != 7 {
		t.Fatal("spring DST exact query", u, e)
	}
	bad := []string{
		strings.Replace(c.Endpoint, "max_dist=15000", "max_dist=15000&lat=52.52", 1),
		strings.Replace(c.Endpoint, "max_dist=15000", "max_dist=15000&date=2026-03-29", 1),
		strings.Replace(c.Endpoint, "api.brightsky.dev", "fake.example.invalid", 1),
	}
	for _, endpoint := range bad {
		original := c
		original.Endpoint = endpoint
		if original.validate() == nil {
			t.Fatal("unsafe endpoint")
		}
	}
	voucher["auth_type"] = "bearer"
	if _, e = parseConfig(voucher); e == nil {
		t.Fatal("auth override accepted")
	}
}
