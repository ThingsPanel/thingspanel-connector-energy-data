package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Retain the original Kit17 public single-plane profile shape; do not expose a
// generic timestamp-map parser. The official provider key is the END of the
// preceding period, so the old generic key-as-start mapping is not valid here.
var solarDecimal = regexp.MustCompile("^-?(0|[1-9][0-9]*)(\\.[0-9]+)?$")

func validateForecastSolar(c energyConfig, u *url.URL) error {
	fail := errors.New("Forecast.Solar requires the reviewed public single-plane UTC end-key profile")
	if u == nil || u.Scheme != "https" || u.Host != "api.forecast.solar" || u.User != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || u.RawQuery != "time=utc&full=1&resolution=60" {
		return fail
	}
	p := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(p) != 6 || p[0] != "estimate" || !strings.HasPrefix(u.Path, "/estimate/") {
		return fail
	}
	n := make([]float64, 5)
	for i, part := range p[1:] {
		if len(part) > 20 || !solarDecimal.MatchString(part) {
			return fail
		}
		v, e := strconv.ParseFloat(part, 64)
		if e != nil || !finite(v) {
			return fail
		}
		n[i] = v
	}
	if n[0] < -90 || n[0] > 90 || n[1] < -180 || n[1] > 180 || n[2] < 0 || n[2] > 90 || n[3] < -180 || n[3] > 180 || n[4] < .001 || n[4] > 100000 || math.Abs(n[4]*1000-math.Round(n[4]*1000)) > 1e-6 {
		return fail
	}
	sum := sha256.Sum256([]byte(strings.Join(p[1:], "/")))
	if c.SourceID != "solar-"+hex.EncodeToString(sum[:10]) || c.Region != "site" || c.ProviderID != "forecast-solar" || !c.LockAuth || c.Auth.Type != "none" || c.Auth.Username != "" || c.Auth.Password != "" || c.Auth.Token != "" || c.Auth.HeaderName != "" {
		return fail
	}
	if c.RecordMode != "timestamp_map" || c.RecordsPath != "/result/watts" || c.StartPath != "/start" || c.ValuePath != "/value" || c.EndPath != "" || c.DurationSeconds != 3600 || c.UnitPath != "" || c.UnitValue != "" || c.SuccessPath != "" || c.SuccessValue != "" || len(c.RecordGuards) != 0 || c.QueryWindow != nil || c.TempoContract != nil || c.BrightSkyForecast {
		return fail
	}
	if c.Timezone != "UTC" || c.MarketTimezone != "UTC" || c.TimestampMode != "rfc3339" || c.Metric != "power" || c.InputUnit != "W" || c.SeriesType != "forecast" || c.IntervalSeconds != 3600 || c.RateGroup != "forecast-solar-public" || c.MinRequestGapSeconds != 310 {
		return fail
	}
	if c.Attribution != "Forecast.Solar" || c.DataLicense != "Public plan; no redistribution rights asserted" || c.DataSourceURL != "https://forecast.solar/pricing" || len(c.RootGuards) != 1 || c.RootGuards[0].Path != "/message/code" || strings.TrimSpace(string(c.RootGuards[0].Equals)) != "0" || c.RootGuards[0].Contains != "" {
		return fail
	}
	return nil
}

func normalizeForecastSolar(c energyConfig, doc any, now time.Time) (*seriesData, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || validateForecastSolar(c, u) != nil {
		return nil, errors.New("Forecast.Solar contract not selected")
	}
	if e := checkGuards(doc, c.RootGuards); e != nil {
		return nil, e
	}
	// The documented response identifies the source timezone. Key timestamps
	// must themselves be explicit UTC, even across a local DST fold/gap.
	// Bound periods to the provider's public local today/tomorrow horizon.
	zoneRaw, ok := lookup(doc, "/message/info/timezone")
	zone, valid := zoneRaw.(string)
	if !ok || !valid || zone == "" || zone == "Local" {
		return nil, errors.New("Forecast.Solar response source timezone missing")
	}
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return nil, errors.New("Forecast.Solar invalid source timezone")
	}
	local := now.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	until := day.AddDate(0, 0, 2)
	raw, ok := lookup(doc, c.RecordsPath)
	m, valid := raw.(map[string]any)
	if !ok || !valid || len(m) < 2 || len(m) > maxIntervals {
		return nil, errors.New("Forecast.Solar invalid timestamp-keyed watts map")
	}
	type point struct {
		end   time.Time
		value float64
	}
	pts := make([]point, 0, len(m))
	seen := map[time.Time]bool{}
	for key, value := range m {
		// Unknown offsets and local timestamps are not UTC; reject instead of
		// choosing an ambiguous wall time. Accept the documented UTC +00:00
		// and equivalent Z forms, and reject duplicate normalized instants.
		if !(strings.HasSuffix(key, "Z") || strings.HasSuffix(key, "+00:00")) {
			return nil, errors.New("Forecast.Solar requires explicit UTC endpoint")
		}
		t, e := timeValue(key, "rfc3339", time.UTC)
		if e != nil || seen[t] || t.Before(day) || t.After(until) {
			return nil, errors.New("Forecast.Solar invalid, duplicate or out-of-window endpoint")
		}
		seen[t] = true
		if !jsonNumeric(value) {
			return nil, errors.New("Forecast.Solar watts must be JSON numbers")
		}
		v, valid := numeric(value)
		if !valid || v < 0 {
			return nil, errors.New("Forecast.Solar invalid watts")
		}
		pts = append(pts, point{t, v})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].end.Before(pts[j].end) })
	data := &seriesData{Fetched: now.UTC(), Unit: "W"}
	// No preceding endpoint means no proven period for the first key;
	// partial (sunrise/sunset) or missing irregular spans are not full hourly
	// periods. Never extend them or assume midnight/zero; skip, don't fill.
	for i := 1; i < len(pts); i++ {
		from, to := pts[i-1].end, pts[i].end
		if to.Sub(from) != time.Hour {
			continue
		}
		if len(data.Periods) > 0 && from.After(data.Periods[len(data.Periods)-1].End) {
			data.Gaps++
		}
		data.Periods = append(data.Periods, interval{from, to, pts[i].value})
	}
	if len(data.Periods) == 0 {
		return nil, errors.New("Forecast.Solar no complete adjacent one-hour periods")
	}
	body, _ := json.Marshal(data.Periods)
	if len(body) > maxSeriesJSON {
		return nil, errors.New("normalized series exceeds size limit")
	}
	return data, nil
}
