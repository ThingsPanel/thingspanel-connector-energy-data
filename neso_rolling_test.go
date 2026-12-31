package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

var nesoProfiles = []string{"D033-national", "D033-region13", "D033-postcode-RG41"}

func nesoVoucher(t *testing.T, profile string) (map[string]any, energyConfig) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("provider-configs/review/d033-next", profile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	v["auth_type"] = "none"
	c, err := parseConfig(v)
	if err != nil {
		t.Fatal(err)
	}
	// Actual CE service voucher is an escaped JSON string in the outer object.
	inner, err := json.Marshal(v["energy_config"])
	if err != nil {
		t.Fatal(err)
	}
	outer := map[string]any{"energy_config": string(inner), "auth_type": "none"}
	compact, _ := json.Marshal(outer)
	if len(compact) > 999 {
		t.Fatal("stock voucher exceeds 999 bytes", len(compact))
	}
	fromTextarea, err := parseConfig(outer)
	if err != nil || groupKey(fromTextarea) != groupKey(c) {
		t.Fatal("stock textarea mismatch", err)
	}
	t.Logf("%s stock voucher %d bytes", profile, len(compact))
	return v, c
}

func nesoRows(now time.Time, count int) []any {
	origin := now.UTC().Truncate(30 * time.Minute)
	rows := make([]any, count)
	for i := range rows {
		from := origin.Add(time.Duration(i) * 30 * time.Minute)
		rows[i] = map[string]any{"from": from.Format("2006-01-02T15:04Z"), "to": from.Add(30 * time.Minute).Format("2006-01-02T15:04Z"), "intensity": map[string]any{"forecast": float64(i), "actual": 999}}
	}
	return rows
}

func nesoBody(c energyConfig, rows []any) map[string]any {
	if c.Region == "GB" {
		return map[string]any{"data": rows}
	}
	return map[string]any{"data": map[string]any{"regionid": float64(13), "postcode": "RG41", "data": rows}}
}

func nesoFixture(c energyConfig, now time.Time) string {
	b, _ := json.Marshal(nesoBody(c, nesoRows(now, 96)))
	return string(b)
}

func TestD033ThreeProfilesAndRollingForecast(t *testing.T) {
	// Independent scope and exact synthetic forecast replay across autumn fold,
	// spring transition and UTC midnight. No network transport to NESO.
	dates := []time.Time{
		ts("2026-10-25T01:15:00Z"), ts("2026-03-29T00:55:00Z"), ts("2026-12-31T23:55:00Z"),
	}
	for _, profile := range nesoProfiles {
		t.Run(profile, func(t *testing.T) {
			_, c := nesoVoucher(t, profile)
			for _, now := range dates {
				resetProcessRates()
				origin := now.UTC().Truncate(30 * time.Minute)
				exact := strings.Replace(c.Endpoint, nesoRollingMarker, "/"+origin.Format("2006-01-02T15:04Z")+"/", 1)
				hit := 0
				client := &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
					hit++
					if req.Method != "GET" || req.URL.String() != exact || req.Header.Get("Authorization") != "" || req.Body != nil {
						return nil, errors.New("unexpected request scope, query or credential")
					}
					return d014RateResp(200, "", nesoFixture(c, now)), nil
				})}
				d, err := fetchSeries(context.Background(), c, client, now)
				if err != nil || hit != 1 || len(d.Periods) != 96 || d.Gaps != 0 || d.Unit != "gCO2/kWh" || d.Periods[0].Value != 0 || d.Periods[95].Value != 95 || !d.Periods[95].End.Equal(origin.Add(48*time.Hour)) {
					t.Fatal("bad forecast window", err, hit)
				}
				s, _ := d.sample(c, now)
				if s.Values["current_value"] != float64(0) || s.Values["next_value"] != float64(1) || s.Values["attribution"] != c.Attribution || s.Values["data_license"] != c.DataLicense || s.Values["data_source_url"] != c.DataSourceURL || s.Values["region"] != c.Region || s.Values["source_timezone"] != "UTC" || s.Values["market_timezone"] != "Europe/London" {
					t.Fatal("bad sample", s.Values)
				}
				gap := nesoRows(now, 3)
				gap = append(gap[:1], gap[2:]...)
				g, err := normalize(c, nesoBody(c, gap), now)
				if err != nil || g.Gaps != 1 || len(g.Periods) != 2 {
					t.Fatal("gap fabricated", err)
				}
			}
		})
	}
	resetProcessRates()
}

func TestD033RejectScopeAndProfileOverrides(t *testing.T) {
	for _, profile := range nesoProfiles {
		v, c := nesoVoucher(t, profile)
		names := []string{"provider_id", "source_id", "region", "endpoint", "timestamp_mode", "rolling_from_utc", "auth", "lock_auth", "interval_seconds", "rate_group", "min_request_gap_seconds", "market_timezone", "timezone", "value_path", "metric", "series_type", "input_unit", "records_path", "root_guards", "attribution", "data_license", "data_source_url", "query_window", "brightsky_forecast"}
		values := []any{"unrelated", "unknown", "other", strings.Replace(c.Endpoint, "api.carbonintensity.org.uk", "example.invalid", 1), "rfc3339", false, map[string]any{"type": "basic"}, false, 60, "other", 1, "UTC", "Europe/London", "/intensity/actual", "power", "actual", "kgCO2/kWh", "/other", []any{map[string]any{"path": "/unexpected", "equals": 13}}, "other", "other", "https://example.invalid", map[string]any{"mode": "local_date", "start_offset_days": 0, "end_offset_days": 1}, true}
		for i, k := range names {
			raw, _ := json.Marshal(v)
			var alt map[string]any
			_ = json.Unmarshal(raw, &alt)
			alt["energy_config"].(map[string]any)[k] = values[i]
			if _, err := parseConfig(alt); err == nil {
				t.Fatalf("%s accepted %s override", profile, k)
			}
		}
		for _, endpoint := range []string{c.Endpoint + "?", c.Endpoint + "?x=1", strings.Replace(c.Endpoint, "__from_utc__", "%5F_from_utc__", 1), strings.Replace(c.Endpoint, "__from_utc__", "__from_utc__/__from_utc__", 1), strings.Replace(c.Endpoint, "https:", "http:", 1), strings.Replace(c.Endpoint, "fw48h", "fw24h", 1)} {
			raw, _ := json.Marshal(v)
			var alt map[string]any
			_ = json.Unmarshal(raw, &alt)
			alt["energy_config"].(map[string]any)["endpoint"] = endpoint
			if _, err := parseConfig(alt); err == nil {
				t.Fatalf("%s accepted altered path", profile)
			}
		}
		v["auth_token"] = "synthetic-forbidden"
		if _, err := parseConfig(v); err == nil {
			t.Fatal("unexpected credential accepted")
		}
		delete(v, "auth_token")
		v["auth_type"] = "bearer"
		if _, err := parseConfig(v); err == nil {
			t.Fatal("auth override accepted")
		}
		generic := base("https://example.invalid/static")
		generic.TimestampMode = "iso_minute"
		if err := generic.validate(); err == nil {
			t.Fatal("other provider got new parser")
		}
	}
	for _, s := range []string{"2026-10-25T01:30", "2026-10-25T01:30:00Z", "2026-10-25T01:30+00:00", "2026-10-25T01:30+01:00", "2026-10-25T1:30Z", "2026-02-30T01:30Z"} {
		if _, err := timeValue(s, "iso_minute", time.UTC); err == nil {
			t.Fatal("non-canonical UTC minute accepted", s)
		}
	}
	if _, err := timeValue("2026-10-25T01:30Z", "rfc3339", time.UTC); err == nil {
		t.Fatal("legacy timestamp changed")
	}
}

func TestD033RejectInvalidWindowAndScope(t *testing.T) {
	now := ts("2026-10-25T01:15:00Z")
	for _, profile := range nesoProfiles {
		_, c := nesoVoucher(t, profile)
		bad := []struct {
			name   string
			mutate func() map[string]any
		}{
			{"too many", func() map[string]any { return nesoBody(c, nesoRows(now, 97)) }},
			{"wrong duration", func() map[string]any {
				r := nesoRows(now, 1)
				r[0].(map[string]any)["to"] = "2026-10-25T01:31Z"
				return nesoBody(c, r)
			}},
			{"unaligned", func() map[string]any {
				r := nesoRows(now, 1)
				r[0].(map[string]any)["from"] = "2026-10-25T01:01Z"
				r[0].(map[string]any)["to"] = "2026-10-25T01:31Z"
				return nesoBody(c, r)
			}},
			{"before anchor", func() map[string]any { return nesoBody(c, nesoRows(now.Add(-30*time.Minute), 1)) }},
			{"after horizon", func() map[string]any { return nesoBody(c, nesoRows(now.Add(48*time.Hour), 1)) }},
			{"duplicate", func() map[string]any { r := nesoRows(now, 1); return nesoBody(c, append(r, r[0])) }},
			{"missing forecast", func() map[string]any {
				r := nesoRows(now, 1)
				delete(r[0].(map[string]any)["intensity"].(map[string]any), "forecast")
				return nesoBody(c, r)
			}},
			{"null forecast", func() map[string]any {
				r := nesoRows(now, 1)
				r[0].(map[string]any)["intensity"].(map[string]any)["forecast"] = nil
				return nesoBody(c, r)
			}},
			{"negative forecast", func() map[string]any {
				r := nesoRows(now, 1)
				r[0].(map[string]any)["intensity"].(map[string]any)["forecast"] = -1.0
				return nesoBody(c, r)
			}},
		}
		for _, tc := range bad {
			if _, err := normalize(c, tc.mutate(), now); err == nil {
				t.Fatal("accepted invalid", profile, tc.name)
			}
		}
		if c.Region != "GB" {
			body := nesoBody(c, nesoRows(now, 2))
			data := body["data"].(map[string]any)
			if c.Region == "GB-region-13" {
				data["regionid"] = float64(12)
			} else {
				data["postcode"] = "RG42"
			}
			if _, err := normalize(c, body, now); err == nil {
				t.Fatal("wrong response scope accepted", profile)
			}
		} else {
			if _, err := normalize(c, map[string]any{"data": map[string]any{"data": nesoRows(now, 2)}}, now); err == nil {
				t.Fatal("regional body accepted as national")
			}
		}
	}
}

func TestD033CacheSharedBudgetAndRetry(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	_, a := nesoVoucher(t, nesoProfiles[0])
	_, b := nesoVoucher(t, nesoProfiles[1])
	_, c := nesoVoucher(t, nesoProfiles[2])
	h := newHandler(sdk.ConnectorInfo{})
	as, _ := h.stateFor(a)
	bs, _ := h.stateFor(b)
	cs, _ := h.stateFor(c)
	if as == bs || as == cs || bs == cs || groupKey(a) == groupKey(b) || deviceNumber(a, a.SourceID) == deviceNumber(b, b.SourceID) {
		t.Fatal("scope cache or discovery identity merged")
	}
	again, _ := h.stateFor(a)
	if again != as {
		t.Fatal("same scope cache split")
	}
	hitA, hitB, hitC := 0, 0, 0
	failure := false
	as.client = &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
		hitA++
		if failure {
			return d014RateResp(429, "600", `{"error":{"code":"429"}}`), nil
		}
		return d014RateResp(200, "", nesoFixture(a, time.Now())), nil
	})}
	bs.client = &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
		hitB++
		return d014RateResp(200, "", nesoFixture(b, time.Now())), nil
	})}
	cs.client = &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
		hitC++
		return d014RateResp(200, "", nesoFixture(c, time.Now())), nil
	})}
	_, seq, err := as.samplesDue(context.Background(), a)
	if err != nil || seq != 1 || hitA != 1 {
		t.Fatal(err, seq, hitA)
	}
	_, seq, err = as.samplesDue(context.Background(), a)
	if err != nil || seq != 1 || hitA != 1 {
		t.Fatal("cache not reused", err, seq, hitA)
	}
	if _, _, err = bs.samplesDue(context.Background(), b); err == nil || hitB != 0 {
		t.Fatal("shared rate limit ignored by region", err)
	}
	if _, _, err = cs.samplesDue(context.Background(), c); err == nil || hitC != 0 {
		t.Fatal("shared rate limit ignored by postcode", err)
	}
	// Move only test state to simulate expiry of local budget; no code/clock change.
	as.next = time.Time{}
	resetProcessRates()
	failure = true
	x, _, err := as.samplesDue(context.Background(), a)
	if err == nil || len(x) != 0 || hitA != 2 {
		t.Fatal("stale cache on 429", err)
	}
	_, _, err = as.samplesDue(context.Background(), a)
	if err == nil || hitA != 2 {
		t.Fatal("429 retry did not respect cache/backoff", err)
	}
	now := time.Now()
	if err = reserveRate(b, now.Add(61*time.Second)); err == nil {
		t.Fatal("retry-after not shared")
	}
	if err = reserveRate(c, now.Add(601*time.Second)); err != nil {
		t.Fatal("retry-after not cleared", err)
	}
	t.Log(fmt.Sprintf("scoped states and cached calls independent; actual mock hits %d/%d/%d, shared 60s and Retry-After 600s verified", hitA, hitB, hitC))
}
