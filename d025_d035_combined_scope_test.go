package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestD025D035CombinedScope(t *testing.T) {
	solar, octopus := solarConfig(t), d035Config(t)
	now := ts("2026-10-25T00:15:00Z")
	for _, item := range []struct {
		c        energyConfig
		required map[string]string
	}{
		{solar, map[string]string{"time": "utc"}},
		{octopus, map[string]string{"page_size": "200", "period_from": "2026-10-24T23:00:00Z", "period_to": "2026-10-27T00:00:00Z"}},
	} {
		u, e := endpointFor(item.c, now)
		if e != nil || len(u.Query()) != len(item.required) {
			t.Fatalf("mixed query dialect for %s: %v", item.c.ProviderID, e)
		}
		for k, want := range item.required {
			v := u.Query()[k]
			if len(v) != 1 || v[0] != want {
				t.Fatalf("incorrect query %s for %s", k, item.c.ProviderID)
			}
		}
	}
	for _, item := range []struct {
		name   string
		base   energyConfig
		mutate func(*energyConfig)
	}{
		{"solar foreign selector", solar, func(c *energyConfig) { c.ProviderID = octopus.ProviderID }},
		{"solar foreign dynamic query", solar, func(c *energyConfig) { c.QueryWindow = octopus.QueryWindow }},
		{"solar foreign rate group", solar, func(c *energyConfig) { c.RateGroup = octopus.RateGroup }},
		{"solar foreign null guard", solar, func(c *energyConfig) { c.RootGuards = octopus.RootGuards }},
		{"octopus foreign selector", octopus, func(c *energyConfig) { c.ProviderID = solar.ProviderID }},
		{"octopus foreign map", octopus, func(c *energyConfig) { c.RecordMode = solar.RecordMode }},
		{"octopus foreign rate group", octopus, func(c *energyConfig) { c.RateGroup = solar.RateGroup }},
		{"octopus foreign endpoint", octopus, func(c *energyConfig) { c.Endpoint = solar.Endpoint }},
	} {
		t.Run(item.name, func(t *testing.T) {
			c := item.base
			item.mutate(&c)
			raw, e := json.Marshal(c)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = parseConfig(map[string]any{"energy_config": string(raw), "auth_type": "none"}); e == nil {
				t.Fatal("combined provider cross-scope admitted")
			}
		})
	}
	for _, mixed := range []string{
		strings.Replace(tempoSelectorFixture, "{", "{\"profile\":\"D035/GB-C\",", 1),
		strings.Replace(tempoSelectorFixture, "{", "{\"record_mode\":\"timestamp_map\",", 1),
	} {
		if _, e := parseConfig(map[string]any{"energy_config": mixed}); e == nil {
			t.Fatal("mixed with Tempo")
		}
	}
	// Count limit is provider-specific: the public current/tomorrow profile can
	// cover at most 49 hours across DST. No extra page or history expansion.
	records := make([]any, 99)
	for i := range records {
		records[i] = map[string]any{"value_inc_vat": json.Number("1"), "valid_from": "2026-10-25T00:00:00Z", "valid_to": "2026-10-25T00:30:00Z"}
	}
	if reviewedResponse(octopus, map[string]any{"count": json.Number("99")}, records) == nil {
		t.Fatal("99 records admitted")
	}
}
