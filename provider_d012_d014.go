package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
)

// Only the existing, reviewed free provider configs are embedded. Fixtures
// containing synthetic values remain test-only; no provider data is embedded.
//
//go:embed provider-configs/v1/D012-energinet-co2/dk1.json provider-configs/v1/D012-energinet-co2/dk2.json
//go:embed provider-configs/v1/D014-energy-charts/at.json provider-configs/v1/D014-energy-charts/be.json provider-configs/v1/D014-energy-charts/ch.json provider-configs/v1/D014-energy-charts/cz.json provider-configs/v1/D014-energy-charts/de-lu.json provider-configs/v1/D014-energy-charts/dk1.json provider-configs/v1/D014-energy-charts/dk2.json provider-configs/v1/D014-energy-charts/fr.json provider-configs/v1/D014-energy-charts/hu.json provider-configs/v1/D014-energy-charts/it-north.json provider-configs/v1/D014-energy-charts/nl.json provider-configs/v1/D014-energy-charts/no2.json provider-configs/v1/D014-energy-charts/pl.json provider-configs/v1/D014-energy-charts/se4.json provider-configs/v1/D014-energy-charts/si.json
//go:embed provider-configs/v1/D035-octopus/agile-flex-22-11-25-c.json
var reviewedProfiles embed.FS

func reviewedProfilePath(id string) (string, bool) {
	switch id {
	case "D035/GB-C":
		return "provider-configs/v1/D035-octopus/agile-flex-22-11-25-c.json", true
	case "D012/DK1", "D012/DK2":
		return "provider-configs/v1/D012-energinet-co2/" + strings.ToLower(strings.TrimPrefix(id, "D012/")) + ".json", true
	case "D014/AT", "D014/BE", "D014/CH", "D014/CZ", "D014/DE-LU", "D014/DK1", "D014/DK2", "D014/FR", "D014/HU", "D014/IT-North", "D014/NL", "D014/NO2", "D014/PL", "D014/SE4", "D014/SI":
		return "provider-configs/v1/D014-energy-charts/" + strings.ToLower(strings.TrimPrefix(id, "D014/")) + ".json", true
	}
	return "", false
}
func reviewedProfile(id string) (energyConfig, error) {
	var c energyConfig
	path, ok := reviewedProfilePath(id)
	if !ok {
		return c, errors.New("unknown reviewed energy profile")
	}
	raw, e := reviewedProfiles.ReadFile(path)
	if e != nil {
		return c, errors.New("reviewed energy profile unavailable")
	}
	var file struct {
		EnergyConfig json.RawMessage `json:"energy_config"`
	}
	if e = json.Unmarshal(raw, &file); e != nil {
		return c, errors.New("invalid reviewed profile")
	}
	dec := json.NewDecoder(bytes.NewReader(file.EnergyConfig))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&c); e != nil {
		return c, errors.New("invalid reviewed provider configuration")
	}
	if e = dec.Decode(new(any)); e != io.EOF {
		return c, errors.New("unexpected reviewed profile data")
	}
	if e = c.validate(); e != nil {
		return c, e
	}
	return c, nil
}

// Compact selector permits only three operational knobs. Source-affecting
// settings remain pinned. Reject duplicates and noncanonical field names/types.
type reviewedSelection struct {
	ID                     string
	Interval, Timeout, Gap *int
}

func compactReviewedProfile(raw []byte) (reviewedSelection, bool, error) {
	var sel reviewedSelection
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return sel, false, nil
	}
	if _, ok := fields["profile"]; !ok {
		return sel, false, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	first, e := d.Token()
	if e != nil || first != json.Delim('{') {
		return sel, true, errors.New("invalid reviewed profile selector")
	}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		k, ok := key.(string)
		if e != nil || !ok || seen[k] {
			return sel, true, errors.New("reviewed profile duplicate or invalid field")
		}
		seen[k] = true
		switch k {
		case "profile":
			if d.Decode(&sel.ID) != nil || sel.ID == "" {
				return sel, true, errors.New("invalid reviewed profile ID")
			}
		case "interval_seconds", "timeout_seconds", "min_request_gap_seconds":
			var n *int
			if d.Decode(&n) != nil || n == nil || *n <= 0 {
				return sel, true, errors.New("invalid reviewed operational setting")
			}
			switch k {
			case "interval_seconds":
				sel.Interval = n
			case "timeout_seconds":
				sel.Timeout = n
			case "min_request_gap_seconds":
				sel.Gap = n
			}
		default:
			return sel, true, errors.New("reviewed profile forbids overrides")
		}
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') || !seen["profile"] {
		return sel, true, errors.New("invalid reviewed profile selector")
	}
	if e = d.Decode(new(any)); e != io.EOF {
		return sel, true, errors.New("unexpected reviewed profile data")
	}
	return sel, true, nil
}
func (s reviewedSelection) apply(c *energyConfig) {
	if s.Interval != nil {
		c.IntervalSeconds = *s.Interval
	}
	if s.Timeout != nil {
		c.TimeoutSeconds = *s.Timeout
	}
	if s.Gap != nil {
		c.MinRequestGapSeconds = *s.Gap
	}
}

// Compact vouchers have exactly one source selector plus the pre-existing
// platform identity fields and empty public-auth form controls.
func validateCompactEnvelope(v map[string]any) error {
	for k, x := range v {
		switch k {
		case "energy_config", "remote_id", "device_number", "platform_device_number":
		case "auth_type":
			if x == nil {
				continue
			}
			s, ok := x.(string)
			if !ok || (s != "" && s != "none") {
				return errors.New("reviewed public profile forbids auth override")
			}
		case "auth_username", "auth_password", "auth_token", "auth_header_name":
			if x == nil {
				continue
			}
			s, ok := x.(string)
			if !ok || s != "" {
				return errors.New("reviewed public profile forbids auth override")
			}
		default:
			return errors.New("reviewed profile forbids outer override")
		}
	}
	return nil
}

// Scope only D012 and D014 source identities / documented exact endpoint.
// Generic connectors for other provider IDs/paths retain their current contract.
func validateReviewedConfig(c energyConfig) error {
	u, e := url.Parse(c.Endpoint)
	if e != nil {
		return e
	}
	var id string
	switch {
	case c.ProviderID == "octopus" || (strings.EqualFold(u.Hostname(), "api.oegb-kraken.energy") && u.Path == "/v1/products/AGILE-FLEX-22-11-25/electricity-tariffs/E-1R-AGILE-FLEX-22-11-25-C/standard-unit-rates/"):
		id = "D035/" + c.Region
	case c.ProviderID == "energinet-co2" || (strings.EqualFold(u.Hostname(), "api.energidataservice.dk") && u.Path == "/dataset/CO2EmisProg"):
		id = "D012/" + c.Region
	case c.ProviderID == "energy-charts" || (strings.EqualFold(u.Hostname(), "api.energy-charts.info") && u.Path == "/price"):
		id = "D014/" + c.Region
	default:
		return nil
	}
	expected, e := reviewedProfile(id)
	if e != nil {
		return e
	}
	// Existing full approved profiles and compact expansion share precisely the
	// same validated source config. Slower valid scheduling and bounded timeout
	// remain configurable. Source ID / scope, URL query, time zone, unit,
	// period, rate group, provenance, auth and guards cannot be overridden.
	// RawMessage guards are compared as exact canonical JSON bytes, not substrings.
	if c.IntervalSeconds < expected.IntervalSeconds || c.MinRequestGapSeconds < expected.MinRequestGapSeconds {
		return errors.New("reviewed profile forbids faster polling")
	}
	// c.validate bounds interval and gap to 86400 and timeout to 1..30;
	// keep operator settings and shared limiter group unchanged.
	expected.IntervalSeconds = c.IntervalSeconds
	expected.MinRequestGapSeconds = c.MinRequestGapSeconds
	expected.TimeoutSeconds = c.TimeoutSeconds
	if !reflect.DeepEqual(c, expected) {
		return errors.New("reviewed energy profile override not permitted")
	}
	return nil
}

// This quota behavior applies only to the actual approved public D014 endpoint.
func reviewedD014Rate(c energyConfig) bool {
	u, err := url.Parse(c.Endpoint)
	return err == nil && c.ProviderID == "energy-charts" && strings.EqualFold(u.Hostname(), "api.energy-charts.info") && u.Path == "/price" && c.RateGroup == "energy-charts"
}

// A missing/malformed Retry-After must not encourage other regions to retry
// the reduced quota at the original rate. Raise the shared gap monotonically
// after each such 429, at least 120s, capped at 24h. Restart loses in-process
// state; operator-side shared egress quota controls remain required.
func reviewedD014FallbackRate(c energyConfig, now time.Time) time.Duration {
	processLimiter.mu.Lock()
	defer processLimiter.mu.Unlock()
	rec := processLimiter.groups[c.RateGroup]
	gap := time.Duration(c.MinRequestGapSeconds) * time.Second
	if rec.gap > gap {
		gap = rec.gap
	}
	gap *= 2
	if gap < 120*time.Second {
		gap = 120 * time.Second
	}
	if gap > 24*time.Hour {
		gap = 24 * time.Hour
	}
	rec.gap = gap
	if until := now.Add(gap); until.After(rec.next) {
		rec.next = until
	}
	processLimiter.groups[c.RateGroup] = rec
	return rec.next.Sub(now)
}

var energinetUTCShape = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d$`)

const smardLicenseV1 = "CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de"

// Refuse an unknown future license wording instead of trying to infer rights.
func reviewedResponse(c energyConfig, doc any, items []any) error {
	switch c.ProviderID {
	case fingridProvider:
		return fingridResponse(doc, items)
	case "octopus":
		count, ok := lookup(doc, "/count")
		n, valid := numeric(count)
		if !ok || !valid || !jsonNumeric(count) || n != float64(len(items)) || len(items) > 98 {
			return errors.New("Octopus incomplete or oversized tariff page")
		}
		for _, item := range items {
			v, ok := lookup(item, "/value_inc_vat")
			if !ok || !jsonNumeric(v) {
				return errors.New("Octopus nonnumeric VAT-included unit rate")
			}
			for _, path := range []string{"/valid_from", "/valid_to"} {
				v, ok := lookup(item, path)
				stamp, valid := v.(string)
				if !ok || !valid || !strings.HasSuffix(stamp, "Z") {
					return errors.New("Octopus expected source UTC timestamp")
				}
			}
		}
	case "energy-charts":
		v, ok := lookup(doc, "/license_info")
		s, valid := v.(string)
		if !ok || !valid || s != smardLicenseV1 {
			return errors.New("energy-charts exact affirmative license not recognized")
		}
		for _, item := range items {
			x, ok := lookup(item, "/start")
			if !ok || !jsonNumeric(x) {
				return errors.New("energy-charts nonnumeric timestamp")
			}
		}
	case "energinet-co2":
		// Source root metadata has total. Require a complete bounded returned slice;
		// no pagination or filling a partial response. Reject malformed counts.
		v, ok := lookup(doc, "/total")
		n, valid := numeric(v)
		if !ok || !valid || !jsonNumeric(v) || n != float64(len(items)) {
			return errors.New("energinet partial or unknown record count")
		}
		for _, item := range items {
			x, ok := lookup(item, "/Minutes5UTC")
			ts, valid := x.(string)
			if !ok || !valid || !energinetUTCShape.MatchString(ts) {
				return errors.New("energinet invalid naive UTC timestamp")
			}
		}
	}
	return nil
}

func jsonNumeric(v any) bool {
	switch v.(type) {
	case json.Number, float64:
		return true
	}
	return false
}

func reviewedPeriod(c energyConfig, from, to, now time.Time) error {
	switch c.ProviderID {
	case fingridProvider:
		return fingridPeriodCheck(from, to, now)
	case "octopus":
		loc, e := time.LoadLocation(c.MarketTimezone)
		if e != nil {
			return errors.New("Octopus market timezone unavailable")
		}
		day := now.In(loc)
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
		end := start.AddDate(0, 0, 2)
		if from.Nanosecond() != 0 || from.Unix()%1800 != 0 || to.Sub(from) != 30*time.Minute || from.Before(start) || to.After(end) {
			return errors.New("Octopus invalid half-hour or outside requested window")
		}
	case "energinet-co2":
		if from.Nanosecond() != 0 || from.Unix()%300 != 0 || to.Sub(from) != 5*time.Minute {
			return errors.New("energinet invalid five-minute UTC interval")
		}
		// Danish dynamic start=now-PT15M, conservatively allow source
		// interval starting on the lower-bound five-minute grid. Source
		// defines no requested end; never invent a future horizon. Across
		// a local DST offset transition, wall-clock offset semantics are not
		// established; reject rather than extrapolate/guess.
		loc, e := time.LoadLocation(c.MarketTimezone)
		if e != nil {
			return errors.New("reviewed market timezone unavailable")
		}
		lower := now.UTC().Add(-15 * time.Minute).Truncate(5 * time.Minute)
		_, a := lower.In(loc).Zone()
		_, b := now.In(loc).Zone()
		if a != b {
			return errors.New("energinet dynamic start crosses unverified DST transition")
		}
		if from.Before(lower) {
			return errors.New("energinet interval before requested dynamic window")
		}
	case "energy-charts":
		if from.Nanosecond() != 0 || from.Unix()%900 != 0 || to.Sub(from) != 15*time.Minute {
			return errors.New("energy-charts invalid quarter-hour interval")
		}
		loc, e := time.LoadLocation(c.MarketTimezone)
		if e != nil {
			return errors.New("reviewed market timezone unavailable")
		}
		day := now.In(loc)
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
		// Daily end is inclusive by the official v1 contract: today and tomorrow.
		end := start.AddDate(0, 0, 2)
		if from.Before(start) || to.After(end) {
			return fmt.Errorf("energy-charts interval outside requested local-date window")
		}
	}
	return nil
}
