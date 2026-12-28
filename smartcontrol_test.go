package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestD044ExplicitEURCentGuards(t *testing.T) {
	c := base("http://127.0.0.1:1234")
	c.InputUnit = "EURc/kWh"
	c.RecordsPath = "/data"
	c.StartPath = "/date"
	c.ValuePath = "/value"
	c.EndPath = ""
	c.DurationSeconds = 900
	c.UnitPath = ""
	c.UnitValue = ""
	c.SuccessPath = ""
	c.SuccessValue = ""
	c.RootGuards = []responseGuard{{Path: "/tariff", Equals: json.RawMessage(`"EPEXSPOTAT"`)}, {Path: "/unit", Equals: json.RawMessage(`"ct/kWh"`)}, {Path: "/interval", Equals: json.RawMessage("15")}}
	c = mustConfig(t, c)
	now := ts("2026-10-25T00:35:00Z")
	doc := `{"tariff":"EPEXSPOTAT","unit":"ct/kWh","interval":15,"data":[{"date":"2026-10-25T02:30:00+02:00","value":0},{"date":"2026-10-25T02:45:00+02:00","value":-5},{"date":"2026-10-25T02:00:00+01:00","value":12}]}`
	d, e := normalize(c, decode(t, doc), now)
	if e != nil || d.Unit != "EUR/kWh" || len(d.Periods) != 3 || d.Gaps != 0 || d.Periods[0].Value != 0 || math.Abs(d.Periods[1].Value+.05) > 1e-9 || math.Abs(d.Periods[2].Value-.12) > 1e-9 {
		t.Fatal(d, e)
	}
	for _, s := range []string{strings.Replace(doc, "EPEXSPOTAT", "wrong", 1), strings.Replace(doc, "ct/kWh", "EUR/kWh", 1), strings.Replace(doc, `"interval":15`, `"interval":60`, 1), strings.Replace(doc, `"value":0`, `"value":null`, 1)} {
		if _, e = normalize(c, decode(t, s), now); e == nil {
			t.Fatal("invalid root or value accepted")
		}
	}
	if _, _, _, e = unitConversion("power", "EURc/kWh"); e == nil {
		t.Fatal("mismatched metric accepted")
	}
}
