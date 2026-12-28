package main

// Optional fixed D006 guard; all other provider behavior remains unchanged.
// Source semantics: Bright Sky OpenAPI 2.2.16, weather[] source_id joins sources[] id.
import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/url"
	"strconv"
	"time"
)

func validateBrightSky(c *energyConfig, u *url.URL) error {
	q := u.Query()
	lat, e1 := strconv.ParseFloat(q.Get("lat"), 64)
	lon, e2 := strconv.ParseFloat(q.Get("lon"), 64)
	ip := net.ParseIP(u.Hostname())
	validHost := (u.Scheme == "https" && u.Host == "api.brightsky.dev") || (u.Scheme == "http" && ip != nil && ip.IsLoopback())
	if !validHost || u.Path != "/weather" || u.RawPath != "" || len(q) != 5 || e1 != nil || e2 != nil || !finite(lat) || !finite(lon) || lat < 47 || lat > 56 || lon < 5 || lon > 16 || q.Get("max_dist") != "15000" || q.Get("tz") != "Europe/Berlin" || q.Get("units") != "dwd" {
		return errors.New("D006 requires fixed Bright Sky Germany weather forecast endpoint")
	}
	for _, v := range q {
		if len(v) != 1 {
			return errors.New("D006 repeated query parameter")
		}
	}
	w := c.QueryWindow
	if c.ProviderID != "dwd-brightsky" || c.Metric != "temperature" || c.SeriesType != "forecast" || c.InputUnit != "C" || c.Timezone != "Europe/Berlin" || c.MarketTimezone != "Europe/Berlin" || c.TimestampMode != "rfc3339" || c.RecordMode != "array" || c.RecordsPath != "/weather" || c.StartPath != "/timestamp" || c.ValuePath != "/temperature" || c.EndPath != "" || c.DurationSeconds != 3600 || c.Auth.Type != "none" || !c.LockAuth || c.RollingFromUTC || w == nil || w.Mode != "local_date" || w.StartOffsetDays != 0 || w.EndOffsetDays != 2 || w.StartParam != "date" || w.EndParam != "last_date" || c.IntervalSeconds < 3600 || c.RateGroup != "brightsky-dwd" || c.MinRequestGapSeconds < 60 || c.Attribution != "Source: Deutscher Wetterdienst; via Bright Sky" || c.DataLicense != "CC BY 4.0 (DWD open spatial data)" || c.DataSourceURL != "https://brightsky.dev/docs/" {
		return errors.New("D006 fixed forecast schema, date window, rate, and attribution required")
	}
	return nil
}
func brightSkyInt(v any) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		n, e := x.Int64()
		return n, e == nil && n > 0
	case float64:
		if finite(x) && x > 0 && x <= float64(1<<53) && math.Trunc(x) == x {
			return int64(x), true
		}
	}
	return 0, false
}
func brightSkyForecastItems(c energyConfig, doc any, items []any, now time.Time) ([]any, error) {
	raw, ok := lookup(doc, "/sources")
	sources, ok2 := raw.([]any)
	if !ok || !ok2 || len(sources) == 0 || len(sources) > maxIntervals || len(items) == 0 || len(items) > maxIntervals {
		return nil, errors.New("D006 invalid source or record array")
	}
	types := map[int64]string{}
	for _, s := range sources {
		idRaw, _ := lookup(s, "/id")
		id, valid := brightSkyInt(idRaw)
		kindRaw, _ := lookup(s, "/observation_type")
		kind, kindOK := kindRaw.(string)
		distRaw, _ := lookup(s, "/distance")
		dist, distOK := numeric(distRaw)
		switch distRaw.(type) {
		case json.Number, float64:
		default:
			distOK = false
		}
		if !valid || !kindOK || (kind != "forecast" && kind != "historical" && kind != "current" && kind != "synop") || !distOK || dist < 0 || dist > 15000 || types[id] != "" {
			return nil, errors.New("D006 invalid, duplicate, or distant source identity")
		}
		types[id] = kind
	}
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		return nil, e
	}
	l := now.In(loc)
	start := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 2)
	seen := map[int64]bool{}
	out := make([]any, 0, len(items))
	for _, r := range items {
		idRaw, _ := lookup(r, "/source_id")
		id, valid := brightSkyInt(idRaw)
		if !valid || types[id] == "" {
			return nil, errors.New("D006 unverified weather source")
		}
		stampRaw, ok := lookup(r, "/timestamp")
		stamp, e := timeValue(stampRaw, "rfc3339", loc)
		rawText, textOK := stampRaw.(string)
		parsed, parseErr := time.Parse(time.RFC3339, rawText)
		_, givenOffset := parsed.Zone()
		_, expectedOffset := parsed.In(loc).Zone()
		if !ok || e != nil || !textOK || parseErr != nil || givenOffset != expectedOffset || stamp.Minute() != 0 || stamp.Second() != 0 || stamp.Nanosecond() != 0 || stamp.Before(start) || stamp.After(end) {
			return nil, errors.New("D006 invalid hourly timestamp or outside inclusive request window")
		}
		if types[id] != "forecast" {
			continue
		}
		if seen[stamp.Unix()] {
			return nil, errors.New("D006 duplicate forecast timestamp")
		}
		seen[stamp.Unix()] = true
		if !stamp.Add(time.Hour).After(now) {
			continue
		}
		val, present := lookup(r, "/temperature")
		if !present {
			return nil, errors.New("D006 missing temperature")
		}
		if val == nil {
			continue
		}
		// Bright Sky schema numeric, do not allow numeric-looking strings.
		switch val.(type) {
		case json.Number, float64:
		default:
			return nil, errors.New("D006 temperature must be numeric")
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, errors.New("D006 no usable forecast intervals")
	}
	return out, nil
}
