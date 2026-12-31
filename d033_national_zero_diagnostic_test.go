package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Compare only the national fixture's active forecast value. The 3-row
// envelope, gap, URL, clock, scope, and all other values exactly match
// e3b78e7d:lab/d033-simulator/main.go. No network, platform, or provider use.
func TestD033NationalSameEnvelopeZeroVsPositive(t *testing.T) {
	_, c := nesoVoucher(t, "D033-national")
	now := ts("2026-12-31T04:10:00Z")
	anchor := now.UTC().Truncate(30 * time.Minute)
	exact := strings.Replace(c.Endpoint, nesoRollingMarker, "/"+anchor.Format("2006-01-02T15:04Z")+"/", 1)
	defer resetProcessRates()

	type result struct {
		sm        sample
		selection string
		periods   []interval
	}
	var compared []result
	for _, current := range []int{0, 1} {
		resetProcessRates()
		rows := []map[string]any{}
		for _, item := range []struct{ offset, value int }{{0, current}, {1, 11}, {3, 33}} {
			from := anchor.Add(time.Duration(item.offset) * 30 * time.Minute)
			rows = append(rows, map[string]any{
				"from":      from.Format("2006-01-02T15:04Z"),
				"to":        from.Add(30 * time.Minute).Format("2006-01-02T15:04Z"),
				"intensity": map[string]any{"forecast": item.value, "actual": 999},
			})
		}
		body, err := json.Marshal(map[string]any{"data": rows})
		if err != nil {
			t.Fatal(err)
		}
		hits := 0
		client := &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
			hits++
			if req.Method != "GET" || req.URL.String() != exact || req.Header.Get("Accept") != "application/json" || req.Header.Get("Authorization") != "" || req.Body != nil {
				return nil, fmt.Errorf("unexpected fixture request")
			}
			return d014RateResp(200, "", string(body)), nil
		})}
		d, err := fetchSeries(context.Background(), c, client, now)
		if err != nil || hits != 1 {
			t.Fatalf("current=%d: fetch failed (%v), hits=%d", current, err, hits)
		}
		expected := []interval{
			{anchor, anchor.Add(30 * time.Minute), float64(current)},
			{anchor.Add(30 * time.Minute), anchor.Add(60 * time.Minute), 11},
			{anchor.Add(90 * time.Minute), anchor.Add(120 * time.Minute), 33},
		}
		if !reflect.DeepEqual(d.Periods, expected) || d.Gaps != 1 || d.Unit != "gCO2/kWh" || !d.Fetched.Equal(now) {
			t.Fatalf("current=%d: normalized interval mismatch %v", current, d)
		}
		sm, selection := d.sample(c, now)
		if sm.Err != nil || !sm.Observed.Equal(now) || sm.ID != c.SourceID {
			t.Fatalf("current=%d: sample identity/clock mismatch", current)
		}
		want := map[string]any{
			"provider_id": c.ProviderID, "source_id": c.SourceID, "metric": c.Metric,
			"series_type": c.SeriesType, "unit": "gCO2/kWh", "source_timezone": "UTC",
			"market_timezone": c.MarketTimezone, "region": c.Region, "attribution": c.Attribution,
			"data_license": c.DataLicense, "data_source_url": c.DataSourceURL,
			"data_changes": "Source periods normalized to UTC; values converted to canonical units; no interpolation",
			"fetched_at":   now.UTC().Format(time.RFC3339Nano), "interval_count": 3, "gap_count": 1,
			"has_current": true, "has_next": true, "current_value": float64(current), "next_value": float64(11),
			"current_valid_from": anchor.Format(time.RFC3339Nano), "current_valid_to": anchor.Add(30 * time.Minute).Format(time.RFC3339Nano),
			"next_valid_from": anchor.Add(30 * time.Minute).Format(time.RFC3339Nano), "next_valid_to": anchor.Add(60 * time.Minute).Format(time.RFC3339Nano),
		}
		for k, v := range want {
			if !reflect.DeepEqual(sm.Values[k], v) {
				t.Fatalf("current=%d: field %s got %v want %v", current, k, sm.Values[k], v)
			}
		}
		var parsed []interval
		if err := json.Unmarshal([]byte(sm.Values["series_json"].(string)), &parsed); err != nil || !reflect.DeepEqual(parsed, expected) {
			t.Fatalf("current=%d: emitted series differs (%v)", current, err)
		}
		compared = append(compared, result{sm, selection, parsed})
		t.Logf("current=%d: exact GET %s; 3 intervals, one gap, current+next present, observed=%s; local normalized sample PASS", current, exact, sm.Observed)
	}
	a, b := compared[0], compared[1]
	if a.selection != b.selection || a.sm.Name != b.sm.Name || !a.sm.Observed.Equal(b.sm.Observed) || a.sm.ID != b.sm.ID {
		t.Fatal("sample metadata or selection changed")
	}
	// Exactly two sample fields differ; within series_json only the first value differs.
	diff := map[string]bool{}
	for k, v := range a.sm.Values {
		if !reflect.DeepEqual(v, b.sm.Values[k]) {
			diff[k] = true
		}
	}
	if len(a.sm.Values) != len(b.sm.Values) || !reflect.DeepEqual(diff, map[string]bool{"current_value": true, "series_json": true}) {
		t.Fatalf("other sample fields changed: %v", diff)
	}
	a.periods[0].Value = 1
	if !reflect.DeepEqual(a.periods, b.periods) {
		t.Fatal("serialized series changed beyond first value")
	}
}
