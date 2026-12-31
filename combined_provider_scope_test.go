package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCombinedProviderSelectorsStayDisjoint(t *testing.T) {
	cases := []string{
		`{"profile":"D014/DE-LU","brightsky_forecast":true}`,
		`{"profile":"D012/DK1","brightsky_forecast":true}`,
		strings.Replace(tempoSelectorFixture, "{", "{\"brightsky_forecast\":true,", 1),
	}
	for i, raw := range cases {
		if _, e := parseConfig(map[string]any{"energy_config": raw}); e == nil {
			t.Fatalf("mixed compact provider selector %d accepted", i)
		}
	}
	for _, id := range []string{"D014/DE-LU", "D012/DK1"} {
		c, e := reviewedProfile(id)
		if e != nil {
			t.Fatal(e)
		}
		c.BrightSkyForecast = true
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = parseConfig(map[string]any{"energy_config": string(raw)}); e == nil {
			t.Fatalf("foreign Bright Sky flag accepted for %s", id)
		}
	}
	// A reviewed profile selector cannot be embedded in the approved D006 full
	// configuration, and D006's own exact provenance cannot become D014/D012.
	c := loadD006(t)
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	mixed := strings.Replace(string(b), "{", "{\"profile\":\"D014/DE-LU\",", 1)
	if _, e = parseConfig(map[string]any{"energy_config": mixed}); e == nil {
		t.Fatal("D006 with D014 selector accepted")
	}
	for _, provider := range []string{"energy-charts", "energinet-co2", "calendrier-tempo"} {
		bad := c
		bad.ProviderID = provider
		raw, e := json.Marshal(bad)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = parseConfig(map[string]any{"energy_config": string(raw)}); e == nil {
			t.Fatalf("D006 foreign provider ID %s accepted", provider)
		}
	}
	// Even with exact D006 config, a foreign profile's shared rate group cannot
	// hijack shared throttling. Production config only, no transport call.
	for _, group := range []string{"energy-charts", "energinet-co2", "calendrier-tempo"} {
		bad := c
		bad.RateGroup = group
		raw, e := json.Marshal(bad)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = parseConfig(map[string]any{"energy_config": string(raw)}); e == nil {
			t.Fatalf("D006 foreign rate group %s accepted", group)
		}
	}
}

func TestCombinedQueryDialectsStayDisjoint(t *testing.T) {
	now := ts("2026-10-25T00:15:00Z")
	weather := loadD006(t)
	price, e := reviewedProfile("D014/DE-LU")
	if e != nil {
		t.Fatal(e)
	}
	co2, e := reviewedProfile("D012/DK1")
	if e != nil {
		t.Fatal(e)
	}
	for _, item := range []struct {
		c         energyConfig
		must      map[string]string
		forbidden []string
	}{
		{weather, map[string]string{"date": "2026-10-25", "last_date": "2026-10-27"}, []string{"start", "end", "bzn", "startOffset", "filter"}},
		{price, map[string]string{"bzn": "DE-LU", "start": "2026-10-25", "end": "2026-10-26"}, []string{"date", "last_date", "startOffset", "filter"}},
		{co2, map[string]string{"start": "now", "startOffset": "-PT15M", "filter": `{"PriceArea":["DK1"]}`}, []string{"date", "last_date", "end", "bzn"}},
	} {
		u, e := endpointFor(item.c, now)
		if e != nil {
			t.Fatal(e)
		}
		for key, value := range item.must {
			if u.Query().Get(key) != value || len(u.Query()[key]) != 1 {
				t.Fatalf("missing or repeated query %s for %s", key, item.c.ProviderID)
			}
		}
		for _, key := range item.forbidden {
			if u.Query().Has(key) {
				t.Fatalf("foreign query %s leaked into %s", key, item.c.ProviderID)
			}
		}
	}
}
