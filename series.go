package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

const maxIntervals = 512
const maxSeriesJSON = 65536

type interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Value float64   `json:"value"`
}
type seriesData struct {
	Periods []interval
	Fetched time.Time
	Unit    string
	Gaps    int
}
type sample struct {
	ID, Name string
	Values   map[string]any
	Observed time.Time
	Err      error
}

func timeValue(v any, mode string, loc *time.Location) (time.Time, error) {
	invalid := errors.New("invalid or ambiguous source timestamp")
	if mode == "unix" || mode == "unix_ms" {
		n, ok := numeric(v)
		if !ok || n < 0 {
			return time.Time{}, invalid
		}
		if mode == "unix_ms" {
			n /= 1000
		}
		if n > 4102444800 {
			return time.Time{}, invalid
		}
		s, f := math.Modf(n)
		return time.Unix(int64(s), int64(f*1e9)).UTC(), nil
	}
	text, ok := v.(string)
	if !ok {
		return time.Time{}, invalid
	}
	if mode == "rfc3339" || mode == "iso_minute" {
		layout := time.RFC3339Nano
		if mode == "iso_minute" {
			layout = "2006-01-02T15:04Z"
		}
		x, e := time.Parse(layout, text)
		if mode == "iso_minute" && x.UTC().Format(layout) != text {
			return time.Time{}, invalid
		}
		if e != nil || x.Year() < 1970 || x.Year() > 2100 {
			return time.Time{}, invalid
		}
		return x.UTC(), nil
	}
	// Naive local time must map to EXACTLY one instant; detect DST gap/fold rather than silently selecting.
	var naive time.Time
	var err error
	var layout string
	for _, form := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		naive, err = time.Parse(form, text)
		if err == nil {
			layout = form
			break
		}
	}
	if err != nil || naive.Year() < 1970 || naive.Year() > 2100 {
		return time.Time{}, invalid
	}
	offsets := map[int]bool{}
	for h := -48; h <= 48; h++ {
		_, offset := naive.Add(time.Duration(h) * time.Hour).In(loc).Zone()
		offsets[offset] = true
	}
	var matches []time.Time
	for o := range offsets {
		candidate := naive.Add(-time.Duration(o) * time.Second)
		if candidate.In(loc).Format(layout) == text {
			matches = append(matches, candidate)
		}
	}
	if len(matches) != 1 {
		return time.Time{}, invalid
	}
	return matches[0].UTC(), nil
}

type limiterRecord struct {
	next time.Time
	gap  time.Duration
}

var processLimiter = struct {
	mu     sync.Mutex
	groups map[string]limiterRecord
}{groups: map[string]limiterRecord{}}

// Reserve before HTTP call, not after: regions and tenants sharing an API allowance are serialized.
func reserveRate(c energyConfig, now time.Time) error {
	if c.RateGroup == "" {
		return nil
	}
	processLimiter.mu.Lock()
	defer processLimiter.mu.Unlock()
	if len(processLimiter.groups) >= 128 {
		if _, ok := processLimiter.groups[c.RateGroup]; !ok {
			for group, record := range processLimiter.groups {
				if record.next.Add(time.Hour).Before(now) {
					delete(processLimiter.groups, group)
				}
			}
			if len(processLimiter.groups) >= 128 {
				return errors.New("provider rate group capacity")
			}
		}
	}
	old := processLimiter.groups[c.RateGroup]
	gap := time.Duration(c.MinRequestGapSeconds) * time.Second
	if old.gap > gap {
		gap = old.gap
	}
	if now.Before(old.next) {
		return &pollError{reason: "shared provider rate limit", retryAfter: old.next.Sub(now)}
	}
	processLimiter.groups[c.RateGroup] = limiterRecord{next: now.Add(gap), gap: gap}
	return nil
}
func extendRate(c energyConfig, now time.Time, after time.Duration) {
	if c.RateGroup == "" || after <= 0 {
		return
	}
	processLimiter.mu.Lock()
	defer processLimiter.mu.Unlock()
	rec := processLimiter.groups[c.RateGroup]
	until := now.Add(after)
	if until.After(rec.next) {
		rec.next = until
		processLimiter.groups[c.RateGroup] = rec
	}
}
func endpointFor(c energyConfig, now time.Time) (*url.URL, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, errors.New("invalid endpoint")
	}
	if c.RollingFromUTC {
		if e := validateNESORolling(c, u); e != nil {
			return nil, e
		}
		u.Path = strings.Replace(u.Path, nesoRollingMarker, "/"+now.UTC().Truncate(30*time.Minute).Format("2006-01-02T15:04Z")+"/", 1)
		return u, nil
	}
	if c.QueryWindow == nil {
		return u, nil
	}
	timezone := c.Timezone
	if c.MarketTimezone != "" {
		timezone = c.MarketTimezone
	}
	loc, e := time.LoadLocation(timezone)
	if e != nil {
		return nil, errors.New("invalid window timezone")
	}
	local := now.In(loc)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	start, end := midnight.AddDate(0, 0, c.QueryWindow.StartOffsetDays), midnight.AddDate(0, 0, c.QueryWindow.EndOffsetDays)
	q := u.Query()
	if c.BrightSkyForecast {
		q.Set("date", start.Format("2006-01-02"))
		q.Set("last_date", end.Format("2006-01-02"))
	} else if c.QueryWindow.Mode == "rfc3339" {
		q.Set("period_from", start.UTC().Format(time.RFC3339))
		q.Set("period_to", end.UTC().Format(time.RFC3339))
	} else if c.QueryWindow.Mode == "local_date" {
		q.Set("start", start.Format("2006-01-02"))
		q.Set("end", end.Format("2006-01-02"))
	} else {
		q.Set("start", strconv.FormatInt(start.UnixMilli(), 10))
		q.Set("end", strconv.FormatInt(end.UnixMilli(), 10))
	}
	u.RawQuery = q.Encode()
	return u, nil
}
func fetchSeries(ctx context.Context, c energyConfig, client *http.Client, now time.Time) (*seriesData, error) {
	if c.TempoContract != nil {
		return nil, errors.New("Tempo requires the shared SDK feed; single-GET probe is not supported")
	}
	u, e := endpointFor(c, now)
	if e != nil {
		return nil, e
	}
	if e = reserveRate(c, now); e != nil {
		return nil, e
	}
	doc, e := fetch(ctx, client, c, u, now)
	if e != nil {
		var pe *pollError
		if errors.As(e, &pe) {
			if reviewedD014Rate(c) && pe.reason == "HTTP status 429" && pe.retryAfter <= 0 {
				pe.retryAfter = reviewedD014FallbackRate(c, time.Now())
			} else if c.ProviderID == "forecast-solar" && c.RecordMode == "timestamp_map" && pe.reason == "HTTP status 429" && pe.retryAfter <= 0 {
				// Public quota is rolling per hour. Unknown remaining budget: hold the entire shared group for one hour.
				pe.retryAfter = time.Hour
				extendRate(c, time.Now(), pe.retryAfter)
			} else {
				extendRate(c, time.Now(), pe.retryAfter)
			}
		}
		return nil, e
	}
	return normalize(c, doc, now)
}
func checkGuards(doc any, guards []responseGuard) error {
	for _, g := range guards {
		v, ok := lookup(doc, g.Path)
		if !ok || (v == nil && strings.TrimSpace(string(g.Equals)) != "null") {
			return errors.New("response guard missing")
		}
		if g.Contains != "" {
			s, ok := v.(string)
			if !ok || !strings.Contains(s, g.Contains) {
				return errors.New("response guard mismatch")
			}
			continue
		}
		actual, e := json.Marshal(v)
		if e != nil {
			return errors.New("response guard invalid")
		}
		expected := strings.TrimSpace(string(g.Equals))
		if string(actual) != expected {
			return errors.New("response guard mismatch")
		}
	}
	return nil
}
func normalize(c energyConfig, doc any, now time.Time) (*seriesData, error) {
	if c.SuccessPath != "" {
		v, ok := lookup(doc, c.SuccessPath)
		code, valid := v.(string)
		if !ok || !valid || code != c.SuccessValue {
			return nil, errors.New("application response reported unsuccessful status")
		}
	}
	if e := checkGuards(doc, c.RootGuards); e != nil {
		return nil, e
	}
	if c.RecordMode == "timestamp_map" {
		return normalizeForecastSolar(c, doc, now)
	}
	var items []any
	startPath, valuePath := c.StartPath, c.ValuePath
	if c.RecordMode == "parallel_arrays" {
		a, ok := lookup(doc, c.StartPath)
		if !ok {
			return nil, errors.New("timestamp array missing")
		}
		b, ok := lookup(doc, c.ValuePath)
		if !ok {
			return nil, errors.New("value array missing")
		}
		starts, ok := a.([]any)
		if !ok {
			return nil, errors.New("invalid timestamp array")
		}
		vals, ok := b.([]any)
		if !ok || len(vals) != len(starts) || len(vals) > maxIntervals {
			return nil, errors.New("parallel array count mismatch")
		}
		for i := range starts {
			items = append(items, map[string]any{"start": starts[i], "value": vals[i]})
		}
		startPath, valuePath = "/start", "/value"
	} else {
		val, ok := lookup(doc, c.RecordsPath)
		if !ok {
			return nil, errors.New("series records missing")
		}
		if c.RecordMode == "object" {
			if _, ok := val.(map[string]any); !ok {
				return nil, errors.New("expected a single object record")
			}
			items = []any{val}
		} else {
			items, ok = val.([]any)
			if !ok {
				return nil, errors.New("invalid interval records array")
			}
		}
	}
	if c.BrightSkyForecast {
		var err error
		items, err = brightSkyForecastItems(c, doc, items, now)
		if err != nil {
			return nil, err
		}
	}
	if len(items) == 0 || len(items) > maxIntervals {
		return nil, errors.New("series must contain 1..512 interval records")
	}
	if c.RollingFromUTC && len(items) > 96 {
		return nil, errors.New("NESO forecast exceeds 96 half-hour intervals")
	}
	if e := reviewedResponse(c, doc, items); e != nil {
		return nil, e
	}
	loc, e := time.LoadLocation(c.Timezone)
	if e != nil {
		return nil, errors.New("invalid timezone")
	}
	unit, scale, offset, e := unitConversion(c.Metric, c.InputUnit)
	if e != nil {
		return nil, e
	}
	data := &seriesData{Fetched: now.UTC(), Unit: unit, Periods: make([]interval, 0, len(items))}
	for i, item := range items {
		if e := checkGuards(item, c.RecordGuards); e != nil {
			return nil, fmt.Errorf("interval %d guard mismatch", i)
		}
		raw, ok := lookup(item, startPath)
		if !ok {
			return nil, fmt.Errorf("interval %d missing start", i)
		}
		from, e := timeValue(raw, c.TimestampMode, loc)
		if e != nil {
			return nil, fmt.Errorf("interval %d invalid start", i)
		}
		var to time.Time
		if c.EndPath != "" {
			raw, ok = lookup(item, c.EndPath)
			if !ok {
				return nil, fmt.Errorf("interval %d missing end", i)
			}
			to, e = timeValue(raw, c.TimestampMode, loc)
			if e != nil {
				return nil, fmt.Errorf("interval %d invalid end", i)
			}
		} else {
			to = from.Add(time.Duration(c.DurationSeconds) * time.Second)
		}
		if !from.Before(to) || to.Sub(from) > 7*24*time.Hour {
			return nil, fmt.Errorf("interval %d invalid duration", i)
		}
		if c.RollingFromUTC {
			anchor := now.UTC().Truncate(30 * time.Minute)
			if from.Before(anchor) || to.After(anchor.Add(48*time.Hour)) || !from.Equal(from.Truncate(30*time.Minute)) || to.Sub(from) != 30*time.Minute {
				return nil, fmt.Errorf("interval %d outside NESO half-hour 48h forecast", i)
			}
		}
		if e := reviewedPeriod(c, from, to, now); e != nil {
			return nil, e
		}
		if c.SeriesType == "actual" && from.After(now) {
			return nil, fmt.Errorf("interval %d future actual record", i)
		}
		if c.UnitPath != "" {
			v, ok := lookup(item, c.UnitPath)
			got, is := v.(string)
			if !ok || !is || got != c.UnitValue {
				return nil, fmt.Errorf("interval %d inconsistent source unit", i)
			}
		}
		raw, ok = lookup(item, valuePath)
		n, valid := numeric(raw)
		if !ok || !valid {
			return nil, fmt.Errorf("interval %d missing or nonfinite value", i)
		}
		n = n*scale + offset
		if !finite(n) {
			return nil, fmt.Errorf("interval %d unit conversion overflow", i)
		}
		if (c.Metric == "carbon_intensity" || c.Metric == "irradiance") && n < 0 {
			return nil, fmt.Errorf("interval %d impossible negative value", i)
		}
		data.Periods = append(data.Periods, interval{from, to, n})
	}
	sort.Slice(data.Periods, func(i, j int) bool { return data.Periods[i].Start.Before(data.Periods[j].Start) })
	for i := 1; i < len(data.Periods); i++ {
		prev, curr := data.Periods[i-1], data.Periods[i]
		if curr.Start.Before(prev.End) {
			return nil, errors.New("duplicate or overlapping interval")
		}
		if curr.Start.After(prev.End) {
			data.Gaps++
		}
	}
	body, _ := json.Marshal(data.Periods)
	if len(body) > maxSeriesJSON {
		return nil, errors.New("normalized series exceeds size limit")
	}
	return data, nil
}
func (d *seriesData) sample(c energyConfig, now time.Time) (sample, string) {
	now = now.UTC()
	body, e := json.Marshal(d.Periods)
	if e != nil {
		return sample{ID: c.SourceID, Err: errors.New("invalid series")}, "invalid"
	}
	v := map[string]any{"provider_id": c.ProviderID, "source_id": c.SourceID, "metric": c.Metric, "series_type": c.SeriesType, "unit": d.Unit, "source_timezone": c.Timezone, "fetched_at": d.Fetched.Format(time.RFC3339Nano), "interval_count": len(d.Periods), "gap_count": d.Gaps, "series_json": string(body), "has_current": false, "has_next": false}
	if c.Region != "" {
		v["region"] = c.Region
	}
	if c.MarketTimezone != "" {
		v["market_timezone"] = c.MarketTimezone
	}
	if c.Attribution != "" {
		v["attribution"] = c.Attribution
		v["data_changes"] = "Source periods normalized to UTC; values converted to canonical units; no interpolation"
		if c.ProviderID == "forecast-solar" && c.RecordMode == "timestamp_map" {
			v["data_changes"] = "Source UTC end-keyed period-average watts; only adjacent one-hour periods retained; first endpoint and uncertain gaps omitted; no interpolation"
		}
		if c.BrightSkyForecast {
			v["data_changes"] = "Forecast sources only; ended/null records omitted; source times normalized to UTC; no interpolation"
		}
		if c.TempoContract != nil {
			v["data_changes"] = "Third-party reported calendar colors; user TTC rates; Europe/Paris 06/22 split to UTC; oldest included fetch start (not issue time); missing colors omitted; no interpolation or billing claim"
		}
	}
	if c.DataLicense != "" {
		v["data_license"] = c.DataLicense
	}
	if c.DataSourceURL != "" {
		v["data_source_url"] = c.DataSourceURL
	}
	var sel []string
	if c.SeriesType == "actual" {
		for i := len(d.Periods) - 1; i >= 0; i-- {
			p := d.Periods[i]
			if !p.End.After(now) {
				v["latest_completed_value"] = p.Value
				v["latest_completed_from"] = p.Start.Format(time.RFC3339Nano)
				v["latest_completed_to"] = p.End.Format(time.RFC3339Nano)
				sel = append(sel, "latest:"+p.Start.Format(time.RFC3339Nano))
				break
			}
		}
	}
	for _, p := range d.Periods {
		if !now.Before(p.Start) && now.Before(p.End) {
			v["has_current"] = true
			v["current_value"] = p.Value
			v["current_valid_from"] = p.Start.Format(time.RFC3339Nano)
			v["current_valid_to"] = p.End.Format(time.RFC3339Nano)
			sel = append(sel, "current:"+p.Start.Format(time.RFC3339Nano))
		}
		if p.Start.After(now) {
			v["has_next"] = true
			v["next_value"] = p.Value
			v["next_valid_from"] = p.Start.Format(time.RFC3339Nano)
			v["next_valid_to"] = p.End.Format(time.RFC3339Nano)
			sel = append(sel, "next:"+p.Start.Format(time.RFC3339Nano))
			break
		}
	}
	return sample{ID: c.SourceID, Name: c.ProviderID + " " + c.SourceID, Values: v, Observed: d.Fetched}, strings.Join(sel, ";")
}
