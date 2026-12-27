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
	"strings"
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
	if mode == "rfc3339" {
		x, e := time.Parse(time.RFC3339Nano, text)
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
func fetchSeries(ctx context.Context, c energyConfig, client *http.Client, now time.Time) (*seriesData, error) {
	u, _ := url.Parse(c.Endpoint)
	doc, e := fetch(ctx, client, c, u, now)
	if e != nil {
		return nil, e
	}
	return normalize(c, doc, now)
}
func normalize(c energyConfig, doc any, now time.Time) (*seriesData, error) {
	if c.SuccessPath != "" {
		v, ok := lookup(doc, c.SuccessPath)
		code, valid := v.(string)
		if !ok || !valid || code != c.SuccessValue {
			return nil, errors.New("application response reported unsuccessful status")
		}
	}
	val, ok := lookup(doc, c.RecordsPath)
	if !ok {
		return nil, errors.New("series records missing")
	}
	items, ok := val.([]any)
	if !ok || len(items) == 0 || len(items) > maxIntervals {
		return nil, errors.New("series must contain 1..512 interval records")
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
		raw, ok := lookup(item, c.StartPath)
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
		raw, ok = lookup(item, c.ValuePath)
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
	var sel []string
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
