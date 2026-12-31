package main

import (
	"strings"
	"testing"
)

// Existing Tempo and reviewed energy selectors have disjoint schemas.
// Their keys cannot be combined to allow either provider to bypass its own validation.
func TestReviewedAndTempoSelectorsCannotMix(t *testing.T) {
	mixed := strings.Replace(tempoSelectorFixture, "{", "{\"profile\":\"D014/DE-LU\",", 1)
	cases := []string{mixed, `{"profile":"D014/DE-LU","tempo_contract":null}`, `{"profile":"D012/DK1","Tempo_Contract":null}`, `{"Profile":"D014/DE-LU"}`}
	for i, raw := range cases {
		if _, e := parseConfig(map[string]any{"energy_config": raw}); e == nil {
			t.Fatalf("mixed or aliased selector %d accepted", i)
		}
	}
}
