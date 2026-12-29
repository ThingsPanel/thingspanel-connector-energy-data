package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

const tempoOrigin = "https://www.calendrier-tempo.fr"
const tempoPoll = time.Hour
const tempoGap = time.Minute

// Explicit operator prices only; a nil value cannot silently become zero.
type tempoRate struct {
	HP *float64 `json:"hp"`
	HC *float64 `json:"hc"`
}
type tempoContract struct {
	Unit       string               `json:"unit"`
	ValidFrom  string               `json:"valid_from"`
	ValidUntil string               `json:"valid_until"`
	Prices     map[string]tempoRate `json:"prices"`
}
type tempoSelector struct {
	SourceID string        `json:"source_id"`
	Contract tempoContract `json:"tempo_contract"`
}

var tempoCodes = map[string]int{"BLEU": 1, "BLANC": 2, "ROUGE": 3}

func (t tempoContract) bounds() (time.Time, time.Time, error) {
	a, e := time.Parse(time.RFC3339, t.ValidFrom)
	b, e2 := time.Parse(time.RFC3339, t.ValidUntil)
	if e != nil || e2 != nil || a.Year() < 1970 || b.Year() > 2100 || !b.After(a) || b.Sub(a) > 366*24*time.Hour || t.Unit != "EUR/kWh TTC" || len(t.Prices) != 3 {
		return time.Time{}, time.Time{}, errors.New("Tempo requires explicit EUR/kWh TTC contract validity (maximum 366 days)")
	}
	for color := range tempoCodes {
		r, ok := t.Prices[color]
		if !ok || r.HP == nil || r.HC == nil || math.IsNaN(*r.HP) || math.IsNaN(*r.HC) || math.IsInf(*r.HP, 0) || math.IsInf(*r.HC, 0) || *r.HP < 0 || *r.HC < 0 || *r.HP > 1000 || *r.HC > 1000 {
			return time.Time{}, time.Time{}, errors.New("Tempo requires all six finite operator rates in 0..1000 EUR/kWh")
		}
	}
	return a.UTC(), b.UTC(), nil
}

func compactTempoConfig(raw []byte) (energyConfig, bool, error) {
	var selector tempoSelector
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return energyConfig{}, false, nil
	}
	for key := range fields {
		if key != "tempo_contract" && strings.EqualFold(key, "tempo_contract") {
			return energyConfig{}, true, errors.New("Tempo selector does not permit case aliases")
		}
	}
	if _, present := fields["tempo_contract"]; !present {
		return energyConfig{}, false, nil
	}
	// Detect duplicates at any nested depth before strict typed decode.
	unique := json.NewDecoder(bytes.NewReader(raw))
	unique.UseNumber()
	uniqueDoc, err := decodeTempoUniqueJSON(unique, 0)
	if err != nil || unique.Decode(new(any)) != io.EOF {
		return energyConfig{}, true, errors.New("invalid or duplicate Tempo selector fields")
	}
	// Go's regular field decoding is case-insensitive; fixed selector keys
	// must not be aliased (including differently cased duplicate fields).
	exactKeys := func(v any, keys ...string) (map[string]any, bool) {
		m, ok := v.(map[string]any)
		if !ok || len(m) != len(keys) {
			return nil, false
		}
		for _, k := range keys {
			if _, ok := m[k]; !ok {
				return nil, false
			}
		}
		return m, true
	}
	root, ok := exactKeys(uniqueDoc, "source_id", "tempo_contract")
	if !ok {
		return energyConfig{}, true, errors.New("invalid Tempo selector keys")
	}
	contract, ok := exactKeys(root["tempo_contract"], "unit", "valid_from", "valid_until", "prices")
	if !ok {
		return energyConfig{}, true, errors.New("invalid Tempo contract keys")
	}
	prices, ok := exactKeys(contract["prices"], "BLEU", "BLANC", "ROUGE")
	if !ok {
		return energyConfig{}, true, errors.New("invalid Tempo color keys")
	}
	for _, v := range prices {
		if _, ok := exactKeys(v, "hp", "hc"); !ok {
			return energyConfig{}, true, errors.New("invalid Tempo rate keys")
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&selector); e != nil || dec.Decode(new(any)) != io.EOF || !idPattern.MatchString(selector.SourceID) {
		return energyConfig{}, true, errors.New("Tempo selector permits only source_id and tempo_contract")
	}
	if _, _, e := selector.Contract.bounds(); e != nil {
		return energyConfig{}, true, e
	}
	// The provider host, endpoint, auth, rate and metadata are not operator-overridable.
	c := energyConfig{TempoContract: &selector.Contract, SourceID: selector.SourceID, ProviderID: "calendrier-tempo",
		Endpoint: tempoOrigin + "/api/today", Auth: authConfig{Type: "none"}, LockAuth: true,
		IntervalSeconds: 3600, TimeoutSeconds: 10, Timezone: "Europe/Paris", MarketTimezone: "Europe/Paris", TimestampMode: "rfc3339",
		Metric: "price", SeriesType: "scheduled", InputUnit: "EUR/kWh", Region: "FR", RecordsPath: "/records",
		StartPath: "/start", EndPath: "/end", ValuePath: "/value", RateGroup: "calendrier-tempo", MinRequestGapSeconds: 60,
		Attribution:   "Source: calendrier-tempo.fr (third-party relay); operator-confirmed TTC rates; not contractual meter",
		DataLicense:   "CC BY 4.0 color calendar; user contract rates not supplier data",
		DataSourceURL: "https://www.calendrier-tempo.fr/api-tempo"}
	return c, true, nil
}

// received is the conservative actual fetch-start clock, not source issuance.
type tempoReceipt struct {
	day, color, todayColor string
	received               time.Time
}
type tempoSlot struct {
	day       string
	attempted time.Time
	receipt   *tempoReceipt
}
type tempoRole struct{ name, day string }

// Public anonymous relay receipts only. Never store user prices here.
// All contracts share one bounded feed per handler (and existing process limiter).
type tempoFeed struct {
	mu         sync.Mutex
	slots      map[string]tempoSlot
	quietUntil time.Time
}

func exactTempoDay(x any) (string, bool) {
	s, ok := x.(string)
	if !ok {
		return "", false
	}
	d, e := time.Parse("2006-01-02", s)
	return s, e == nil && d.Format("2006-01-02") == s
}
func tempoColorCode(doc map[string]any) (int, bool) {
	n, ok := doc["code"].(json.Number)
	if !ok {
		return 0, false
	}
	v, e := n.Int64()
	return int(v), e == nil && v >= 0 && v <= 3
}
func relayTempoColor(doc any, day string) (string, error) {
	m, ok := doc.(map[string]any)
	if !ok {
		return "", errors.New("invalid Tempo relay object")
	}
	code, valid := tempoColorCode(m)
	if !valid {
		return "", errors.New("invalid Tempo relay color code")
	}
	if m["status"] == "unavailable" {
		if code != 0 {
			return "", errors.New("inconsistent Tempo unavailable code")
		}
		if d, present := m["date"]; present {
			if s, ok := exactTempoDay(d); !ok || s != day {
				return "", errors.New("stale Tempo unavailable date")
			}
		}
		return "", nil
	}
	d, valid := exactTempoDay(m["date"])
	color, ok := m["couleur"].(string)
	expected, known := tempoCodes[color]
	if m["status"] != "ok" || !valid || d != day || !ok || !known || code != expected {
		return "", errors.New("invalid or stale Tempo relay date/color")
	}
	if x, present := m["confirmed"]; present && x != true {
		return "", errors.New("unconfirmed Tempo color")
	}
	return color, nil
}
func historyTempoColor(doc any, previous, today string) (string, string, error) {
	m, ok := doc.(map[string]any)
	if !ok {
		return "", "", errors.New("invalid Tempo history")
	}
	if s, present := m["status"]; present && s != "ok" {
		return "", "", errors.New("Tempo history unavailable")
	}
	rows, ok := m["history"].([]any)
	if !ok || len(rows) > 3 {
		return "", "", errors.New("invalid bounded Tempo history")
	}
	seen := map[string]bool{}
	var prev, current string
	for _, row := range rows {
		x, ok := row.(map[string]any)
		if !ok {
			return "", "", errors.New("invalid Tempo history row")
		}
		date, valid := exactTempoDay(x["date"])
		if !valid || seen[date] || date > today {
			return "", "", errors.New("duplicate or unsupported forward Tempo history")
		}
		seen[date] = true
		raw, present := x["couleur_reelle"]
		if !present {
			return "", "", errors.New("missing Tempo history color")
		}
		if raw == nil {
			continue
		}
		color, ok := raw.(string)
		if !ok || tempoCodes[color] == 0 {
			return "", "", errors.New("invalid Tempo history color")
		}
		if date == previous {
			prev = color
		}
		if date == today {
			current = color
		}
	}
	return prev, current, nil
}

func tempoDate(t time.Time) string { return t.Format("2006-01-02") }
func tempoRoles(local time.Time) []tempoRole {
	d := tempoDate(local)
	roles := []tempoRole{}
	if local.Hour() < 6 {
		roles = append(roles, tempoRole{"history", tempoDate(local.AddDate(0, 0, -1))})
	}
	roles = append(roles, tempoRole{"today", d})
	if local.Hour() >= 11 {
		roles = append(roles, tempoRole{"tomorrow", tempoDate(local.AddDate(0, 0, 1))})
	}
	return roles
}
func tempoURL(role string) *url.URL {
	path := map[string]string{"history": "/api/history?days=2", "today": "/api/today", "tomorrow": "/api/tomorrow"}[role]
	u, _ := url.Parse(tempoOrigin + path)
	return u
}

// Update at most one role per call. No sleep or burst inside SDK discovery.
// Existing shared rate limiter denies local calls until the global gap elapsed.
// Each role is attempted at most once/hour per target date; invalid/unavailable
// invalidates that role (no stale fallback). A failed source pauses all roles.
func (f *tempoFeed) update(ctx context.Context, c energyConfig, client *http.Client, now time.Time, local time.Time) error {
	roles := tempoRoles(local)
	active := map[string]string{}
	for _, r := range roles {
		active[r.name] = r.day
	}
	// Before 06:00, reuse yesterday's exact fresh confirmed today receipt
	// rather than making an unnecessary history GET at midnight.
	if prev, needed := active["history"]; needed {
		history, oldToday := f.slots["history"], f.slots["today"]
		if (history.day != prev || history.receipt == nil) && oldToday.day == prev &&
			freshTempo(oldToday.receipt, now) && oldToday.receipt.color != "" {
			f.slots["history"] = oldToday
		}
	}
	for name, s := range f.slots {
		if active[name] != s.day {
			delete(f.slots, name)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if now.Before(f.quietUntil) {
		return nil
	}
	for _, r := range roles {
		s := f.slots[r.name]
		if s.day == r.day && !s.attempted.IsZero() && now.Sub(s.attempted) < tempoPoll {
			continue
		}
		if e := reserveRate(c, now); e != nil {
			return nil
		} // No HTTP request on cached/shared limiter.
		s = tempoSlot{day: r.day, attempted: now.UTC()}
		f.slots[r.name] = s
		started := time.Now()
		doc, e := fetch(ctx, client, c, tempoURL(r.name), now)
		// Retry-After is measured from response/failure, never shortened by
		// the time spent in transport. Receipt age retains conservative fetch start.
		backoffStart := now.Add(time.Since(started))
		if e != nil {
			delay := tempoPoll
			var pe *pollError
			if errors.As(e, &pe) && pe.retryAfter > delay {
				delay = pe.retryAfter
			}
			extendRate(c, backoffStart, delay)
			f.quietUntil = backoffStart.Add(delay)
			return e
		}
		var color, todayColor string
		if r.name == "history" {
			color, todayColor, e = historyTempoColor(doc, r.day, tempoDate(local))
		} else {
			color, e = relayTempoColor(doc, r.day)
		}
		if e != nil {
			f.quietUntil = backoffStart.Add(tempoPoll)
			extendRate(c, backoffStart, tempoPoll)
			return e
		}
		s.receipt = &tempoReceipt{day: r.day, color: color, todayColor: todayColor, received: now.UTC()}
		f.slots[r.name] = s
		return nil
	}
	return nil
}
func freshTempo(r *tempoReceipt, now time.Time) bool {
	return r != nil && !now.Before(r.received) && now.Sub(r.received) < tempoPoll
}
func (f *tempoFeed) series(ctx context.Context, c energyConfig, client *http.Client, now time.Time) (*seriesData, error) {
	if c.TempoContract == nil {
		return nil, errors.New("missing Tempo contract")
	}
	loc, e := time.LoadLocation("Europe/Paris")
	if e != nil {
		return nil, e
	}
	a, b, e := c.TempoContract.bounds()
	if e != nil {
		return nil, e
	}
	if now.Before(a) || !now.Before(b) {
		return nil, errors.New("Tempo user contract is not currently effective")
	}
	local := now.In(loc)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.slots == nil {
		f.slots = map[string]tempoSlot{}
	}
	if e = f.update(ctx, c, client, now, local); ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// Other verified roles may remain usable after a single role fails, but never
	// replay a failed role or substitute a source predictor/price.
	roles := tempoRoles(local)
	h, t := f.slots["history"].receipt, f.slots["today"].receipt
	if freshTempo(h, now) && freshTempo(t, now) && h.todayColor != "" && t.color != h.todayColor {
		return nil, errors.New("conflicting Tempo relay reports")
	}
	data := &seriesData{Unit: "EUR/kWh"}
	for _, role := range roles {
		r := f.slots[role.name].receipt
		if !freshTempo(r, now) || r.day != role.day || r.color == "" {
			continue
		}
		d, err := time.ParseInLocation("2006-01-02", r.day, loc)
		if err != nil {
			return nil, err
		}
		day := func(x time.Time, hour int) time.Time {
			return time.Date(x.Year(), x.Month(), x.Day(), hour, 0, 0, 0, loc).UTC()
		}
		times := []time.Time{day(d, 6), day(d, 22), day(d.AddDate(0, 0, 1), 6)}
		values := c.TempoContract.Prices[r.color]
		list := []float64{*values.HP, *values.HC}
		for i, v := range list {
			from, to := times[i], times[i+1]
			if !to.After(now) {
				continue
			}
			if from.Before(a) || to.After(b) {
				// Tomorrow is an optional confirmed forecast. It must not
				// invalidate today's valid contract intervals. Never
				// truncate or quote an out-of-contract interval; retain
				// the existing strict current/today coverage requirements.
				if role.name == "tomorrow" && from.After(now) {
					continue
				}
				return nil, errors.New("Tempo interval outside operator-confirmed contract validity")
			}
			if data.Fetched.IsZero() || r.received.Before(data.Fetched) {
				data.Fetched = r.received
			}
			data.Periods = append(data.Periods, interval{from, to, v})
		}
	}
	if len(data.Periods) == 0 {
		if e != nil {
			return nil, e
		}
		return nil, errors.New("no fresh confirmed Tempo intervals")
	}
	sort.Slice(data.Periods, func(i, j int) bool { return data.Periods[i].Start.Before(data.Periods[j].Start) })
	for i := 1; i < len(data.Periods); i++ {
		if data.Periods[i].Start.Before(data.Periods[i-1].End) {
			return nil, errors.New("overlapping Tempo intervals")
		}
		if data.Periods[i].Start.After(data.Periods[i-1].End) {
			data.Gaps++
		}
	}
	return data, nil
}
func (s *pollState) tempoSamplesDue(ctx context.Context, c energyConfig, now time.Time) ([]sample, uint64, error) {
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	if s.tempo == nil {
		return nil, 0, errors.New("missing Tempo feed state")
	}
	data, e := s.tempo.series(ctx, c, s.client, now)
	s.next = now.Add(tempoGap)
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	if e != nil {
		if s.seq == 0 || s.err == nil {
			s.seq++
		}
		s.data = nil
		s.samples = nil
		s.selection = ""
		s.err = e
		return nil, s.seq, e
	}
	one, selection := data.sample(c, now)
	if s.err != nil || !reflect.DeepEqual(s.data, data) || s.selection != selection || s.seq == 0 {
		s.seq++
		s.data = data
		s.samples = []sample{one}
		s.selection = selection
	}
	s.err = nil
	return s.samples, s.seq, nil
}

func validateTempoEnvelope(v map[string]any) error {
	for k, x := range v {
		switch k {
		case "energy_config", "remote_id", "device_number", "platform_device_number":
		case "auth_type":
			if x == nil {
				continue
			}
			s, ok := x.(string)
			if !ok || (s != "" && s != "none") {
				return errors.New("Tempo public color profile forbids auth override")
			}
		case "auth_username", "auth_password", "auth_token", "auth_header_name":
			if x == nil {
				continue
			}
			s, ok := x.(string)
			if !ok || s != "" {
				return errors.New("Tempo public color profile forbids auth override")
			}
		default:
			return errors.New("Tempo profile forbids outer override")
		}
	}
	return nil
}

func decodeTempoUniqueJSON(dec *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("JSON nesting limit")
	}
	tok, e := dec.Token()
	if e != nil {
		return nil, e
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		m := map[string]any{}
		for dec.More() {
			key, e := dec.Token()
			if e != nil {
				return nil, e
			}
			k, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid JSON key")
			}
			if _, seen := m[k]; seen {
				return nil, errors.New("duplicate JSON key")
			}
			v, e := decodeTempoUniqueJSON(dec, depth+1)
			if e != nil {
				return nil, e
			}
			m[k] = v
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim('}') {
			return nil, errors.New("invalid JSON object")
		}
		return m, nil
	case '[':
		var a []any
		for dec.More() {
			v, e := decodeTempoUniqueJSON(dec, depth+1)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim(']') {
			return nil, errors.New("invalid JSON array")
		}
		return a, nil
	default:
		return nil, errors.New("invalid JSON delimiter")
	}
}
