package main

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReviewedCompactProfilesMatchAllOriginal(t *testing.T) {
	seen := 0
	for _, entry := range loadProviders(t) {
		if entry.Task != "D012" && entry.Task != "D014" {
			continue
		}
		t.Run(entry.Task+"/"+entry.Region, func(t *testing.T) {
			original, _ := loadProvider(t, entry)
			full, e := parseConfig(original)
			if e != nil {
				t.Fatal(e)
			}
			id := entry.Task + "/" + entry.Region
			object := map[string]any{"profile": id}
			raw, _ := json.Marshal(object)
			for _, encoded := range []any{object, string(raw)} {
				envelope := map[string]any{"energy_config": encoded, "auth_type": "none", "auth_username": "", "auth_password": "", "auth_token": "", "auth_header_name": ""}
				wire, e := json.Marshal(envelope)
				if e != nil || len(wire) >= 999 {
					t.Fatalf("stock service_access voucher size invalid: %d", len(wire))
				}
				got, e := parseConfig(envelope)
				if e != nil || !reflect.DeepEqual(got, full) || groupKey(got) != groupKey(full) {
					t.Fatal("compact expansion changed exact original approved profile", e)
				}
				// Real reconciliation appends platform/device identities only.
				envelope["device_number"] = "original-discovery"
				envelope["remote_id"] = "original-source"
				envelope["platform_device_number"] = "svc-owned"
				if next, e := parseConfig(envelope); e != nil || !reflect.DeepEqual(next, full) {
					t.Fatal("binding identity disturbed exact source config", e)
				}
			}
			t.Logf("compact original object and textarea string preserve all canonical values; CE service_access voucher under999 bytes")
		})
		seen++
	}
	if seen != 17 {
		t.Fatalf("reviewed profile count=%d", seen)
	}
}
func TestReviewedCompactRejectsConflicts(t *testing.T) {
	valid := "D014/DE-LU"
	cases := []map[string]any{
		{"energy_config": map[string]any{"profile": "D014/DE-AT-LU"}},
		{"energy_config": map[string]any{"profile": "D014/GB"}},
		{"energy_config": map[string]any{"profile": "D012/DK3"}},
		{"energy_config": map[string]any{"profile": valid, "region": "AT"}},
		{"energy_config": map[string]any{"profile": valid, "endpoint": "https://untrusted.example.invalid/price"}},
		{"energy_config": map[string]any{"profile": valid, "root_guards": []any{}}},
		{"energy_config": map[string]any{"profile": valid}, "region": "AT"},
		{"energy_config": map[string]any{"profile": valid}, "auth_token": "fixture-only"},
		{"energy_config": map[string]any{"profile": valid}, "auth_type": "bearer"},
		{"energy_config": map[string]any{"profile": valid}, "auth_type": 2},
		{"energy_config": fmt.Sprintf(`{"profile":"%s","profile":"D014/AT"}`, valid)},
		{"energy_config": fmt.Sprintf(`{"profile":"%s","endpoint":"https://api.energy-charts.info/price?bzn=AT"}`, valid)},
	}
	for i, v := range cases {
		if _, e := parseConfig(v); e == nil {
			t.Fatalf("override %d accepted", i)
		}
	}
	for _, entry := range loadProviders(t) {
		if entry.Task != "D012" && entry.Task != "D014" {
			continue
		}
		for _, field := range []string{"endpoint", "provider_id", "region", "rate_group", "data_license", "root_guards", "duration_seconds"} {
			original, _ := loadProvider(t, entry)
			cfg := original["energy_config"].(map[string]any)
			switch field {
			case "root_guards":
				cfg[field] = []any{}
			case "duration_seconds":
				cfg[field] = 60
			case "endpoint":
				if entry.Task == "D014" {
					cfg[field] = "https://api.energy-charts.info/price?bzn=GB"
				} else {
					cfg[field] = "https://api.energidataservice.dk/dataset/CO2EmisProg?filter=%7B%22PriceArea%22%3A%5B%22DK3%22%5D%7D"
				}
			case "provider_id":
				cfg[field] = "unknown-custom"
			default:
				cfg[field] = "fake-override"
			}
			if _, e := parseConfig(original); e == nil {
				t.Fatalf("full profile %s/%s override %s accepted", entry.Task, entry.Region, field)
			}
		}
	}
}
func TestReviewedResponseScopeAndLicense(t *testing.T) {
	for _, entry := range loadProviders(t) {
		if entry.Task != "D012" && entry.Task != "D014" {
			continue
		}
		v, f := loadProvider(t, entry)
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		now := ts(f.Now)
		get := func() map[string]any { return decode(t, string(f.Response)).(map[string]any) }
		assertReject := func(doc map[string]any, why string) {
			t.Helper()
			if _, e := normalize(c, doc, now); e == nil {
				t.Fatalf("%s %s accepted %s", entry.Task, entry.Region, why)
			}
		}
		if _, e := normalize(c, get(), now); e != nil {
			t.Fatal("valid exact source fixture failed", e)
		}
		if entry.Task == "D014" {
			d := get()
			d["license_info"] = "Not CC BY 4.0; Bundesnetzagentur | SMARD.de attribution only; private use only"
			assertReject(d, "contradictory license")
			d = get()
			d["license_info"] = "CC BY 4.0 changed unspecified wording from Bundesnetzagentur | SMARD.de"
			assertReject(d, "unknown license contract")
			d = get()
			old := now.AddDate(0, -1, 0).Truncate(15 * time.Minute)
			d["unix_seconds"] = []any{json.Number(fmt.Sprint(old.Unix())), json.Number(fmt.Sprint(old.Add(15 * time.Minute).Unix()))}
			assertReject(d, "outside requested local dates")
			d = get()
			old = now.Truncate(15 * time.Minute).Add(17 * time.Second)
			d["unix_seconds"] = []any{json.Number(fmt.Sprint(old.Unix())), json.Number(fmt.Sprint(old.Add(15 * time.Minute).Unix()))}
			assertReject(d, "off quarter boundary")
			d = get()
			d["unix_seconds"] = []any{fmt.Sprint(now.Truncate(15 * time.Minute).Unix()), fmt.Sprint(now.Truncate(15 * time.Minute).Add(15 * time.Minute).Unix())}
			assertReject(d, "string unix timestamp")
		} else {
			d := get()
			d["total"] = json.Number("30")
			assertReject(d, "truncated record count")
			d = get()
			delete(d, "total")
			assertReject(d, "missing record count")
			d = get()
			d["total"] = "2"
			assertReject(d, "string record count")
			for _, bad := range []string{"2026-12-27T23:55:17", "2026-12-27T22:55:00", "2026-12-27T23:55:00Z"} {
				d = get()
				row := d["records"].([]any)[0].(map[string]any)
				row["Minutes5UTC"] = bad
				assertReject(d, "off cadence/window/shape")
			}
		}
	}
}
func TestReviewedPriceWindowDSTEvidence(t *testing.T) {
	c, e := reviewedProfile("D014/DE-LU")
	if e != nil {
		t.Fatal(e)
	}
	for _, date := range []struct {
		now        string
		count      int
		start, end string
	}{
		{"2026-03-29T12:00:00Z", 188, "2026-03-29", "2026-03-30"},
		{"2026-10-25T12:00:00Z", 196, "2026-10-25", "2026-10-26"},
	} {
		now := ts(date.now)
		loc, _ := time.LoadLocation(c.MarketTimezone)
		day := now.In(loc)
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
		end := start.AddDate(0, 0, 2)
		var a, b []any
		for u := start; u.Before(end); u = u.Add(15 * time.Minute) {
			a = append(a, json.Number(fmt.Sprint(u.Unix())))
			b = append(b, json.Number("-50"))
		}
		doc := map[string]any{"unix_seconds": a, "price": b, "license_info": smardLicenseV1, "unit": "EUR / MWh", "deprecated": false}
		u, e := endpointFor(c, now)
		if e != nil || u.Query().Get("start") != date.start || u.Query().Get("end") != date.end {
			t.Fatal("local-date inclusive query changed")
		}
		d, e := normalize(c, doc, now)
		if e != nil || len(d.Periods) != date.count || d.Gaps != 0 {
			t.Fatal("DST window rejected", e)
		}
		// Omit one genuine interval; preserve a gap rather than extrapolating.
		doc["unix_seconds"] = append(append([]any{}, a[:3]...), a[4:]...)
		doc["price"] = append(append([]any{}, b[:3]...), b[4:]...)
		if d, e = normalize(c, doc, now); e != nil || d.Gaps != 1 {
			t.Fatal("missing 15m interval not explicitly retained as gap", e)
		}
	}
}
func TestReviewedEnerginetDSTWindowFailsClosed(t *testing.T) {
	c, e := reviewedProfile("D012/DK1")
	if e != nil {
		t.Fatal(e)
	}
	now := ts("2026-10-25T01:05:00Z")
	doc := map[string]any{"dataset": "CO2EmisProg", "total": json.Number("1"), "records": []any{map[string]any{"Minutes5UTC": "2026-10-25T01:00:00", "PriceArea": "DK1", "CO2Emission": json.Number("0")}}}
	if _, e = normalize(c, doc, now); e == nil || !strings.Contains(e.Error(), "DST") {
		t.Fatal("unverified DST dynamic start accepted", e)
	}
}

func TestReviewedCompactExistingFormTextarea(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	form, e := h.FormConfig(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	sb, _ := json.Marshal(form.Schema)
	ub, _ := json.Marshal(form.UISchema)
	var schema, ui map[string]any
	if json.Unmarshal(sb, &schema) != nil || json.Unmarshal(ub, &ui) != nil {
		t.Fatal("actual form schema invalid")
	}
	prop, ok := schema["properties"].(map[string]any)["energy_config"].(map[string]any)
	if !ok || prop["type"] != "string" {
		t.Fatal("existing platform form field not a string")
	}
	widget, ok := ui["energy_config"].(map[string]any)
	if !ok || widget["ui:widget"] != "textarea" {
		t.Fatal("existing form is not textarea")
	}
	// This is the actual existing form's text value, not a hidden UI object field.
	input := `{"profile":"D014/DE-LU"}`
	if !strings.Contains(prop["description"].(string), input) {
		t.Fatal("compact example absent from actual form")
	}
	raw, e := json.Marshal(map[string]any{"energy_config": input, "auth_type": "none", "auth_username": "", "auth_password": "", "auth_token": "", "auth_header_name": ""})
	if e != nil || len(raw) >= 999 {
		t.Fatal("actual textarea voucher exceeds CE field")
	}
	var actual map[string]any
	if e = json.Unmarshal(raw, &actual); e != nil {
		t.Fatal(e)
	}
	got, e := parseConfig(actual)
	want, we := reviewedProfile("D014/DE-LU")
	if e != nil || we != nil || !reflect.DeepEqual(got, want) || groupKey(got) != groupKey(want) {
		t.Fatal("existing form textarea voucher changed exact source config", e, we)
	}
	t.Logf("actual FormConfig textarea selector JSON string produces %d-byte voucher and exact approved config", len(raw))
}

func TestReviewedOperationalSettingsAndOtherProviderScope(t *testing.T) {
	for _, entry := range loadProviders(t) {
		v, _ := loadProvider(t, entry)
		if entry.Task == "D024" {
			v["auth_token"] = "fixture-token"
		}
		original, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		// All 22 published configurations retain their original behavior.
		cfg := v["energy_config"].(map[string]any)
		cfg["interval_seconds"] = original.IntervalSeconds + 60
		cfg["timeout_seconds"] = 17
		if original.MinRequestGapSeconds > 0 {
			cfg["min_request_gap_seconds"] = original.MinRequestGapSeconds + 60
		}
		slower, e := parseConfig(v)
		if e != nil {
			t.Fatalf("%s/%s legitimate operational settings rejected: %v", entry.Task, entry.Region, e)
		}
		if entry.Task != "D012" && entry.Task != "D014" {
			continue
		}
		selector := map[string]any{"profile": entry.Task + "/" + entry.Region, "interval_seconds": slower.IntervalSeconds, "timeout_seconds": 17, "min_request_gap_seconds": slower.MinRequestGapSeconds}
		encoded, _ := json.Marshal(selector)
		env := map[string]any{"energy_config": string(encoded), "auth_type": "none", "auth_username": "", "auth_password": "", "auth_token": "", "auth_header_name": ""}
		wire, _ := json.Marshal(env)
		if len(wire) >= 999 {
			t.Fatal("slower form voucher exceeds budget")
		}
		got, e := parseConfig(env)
		if e != nil || !reflect.DeepEqual(got, slower) {
			t.Fatal("compact slower settings changed semantics", e)
		}
		for _, bad := range []string{
			fmt.Sprintf(`{"profile":%q,"interval_seconds":%d}`, entry.Task+"/"+entry.Region, original.IntervalSeconds-1),
			fmt.Sprintf(`{"profile":%q,"min_request_gap_seconds":%d}`, entry.Task+"/"+entry.Region, original.MinRequestGapSeconds-1),
			fmt.Sprintf(`{"profile":%q,"timeout_seconds":31}`, entry.Task+"/"+entry.Region),
			fmt.Sprintf(`{"profile":%q,"interval_seconds":null}`, entry.Task+"/"+entry.Region),
			fmt.Sprintf(`{"profile":%q,"timeout_seconds":10,"timeout_seconds":17}`, entry.Task+"/"+entry.Region),
		} {
			if _, e := parseConfig(map[string]any{"energy_config": bad}); e == nil {
				t.Fatalf("unsafe selector accepted %s", bad)
			}
		}
		cfg["interval_seconds"] = original.IntervalSeconds - 1
		if _, e := parseConfig(v); e == nil {
			t.Fatal("unsafe full voucher faster interval accepted")
		}
	}
}
