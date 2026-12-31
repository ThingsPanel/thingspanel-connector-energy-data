package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func d035Config(t *testing.T) energyConfig {
	t.Helper()
	b, e := os.ReadFile("provider-configs/v1/next-review/D035-GB-C.compact.voucher.json")
	if e != nil || len(b) > 999 {
		t.Fatal(e, "voucher size")
	}
	var v map[string]any
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(v)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestD035FixedScopeAndDST(t *testing.T) {
	c := d035Config(t)
	for _, tt := range []struct{ now, a, b string }{{"2026-03-29T12:00:00Z", "2026-03-29T00:00:00Z", "2026-03-30T23:00:00Z"}, {"2026-10-25T12:00:00Z", "2026-10-24T23:00:00Z", "2026-10-27T00:00:00Z"}} {
		now, _ := time.Parse(time.RFC3339, tt.now)
		u, e := endpointFor(c, now)
		if e != nil || u.Query().Get("period_from") != tt.a || u.Query().Get("period_to") != tt.b || u.Query().Get("page_size") != "200" || len(u.Query()) != 3 {
			t.Fatalf("window %v %v", u, e)
		}
	}
	for _, sel := range []string{`{"profile":"D035/GB-A"}`, `{"profile":"D035/GB-C","endpoint":"https://other.invalid"}`, `{"profile":"D035/GB-C","interval_seconds":60}`, `{"profile":"D035/GB-C","min_request_gap_seconds":1}`, `{"profile":"D035/GB-C","profile":"D035/GB-C"}`} {
		if _, e := parseConfig(map[string]any{"energy_config": sel, "auth_type": "none"}); e == nil {
			t.Fatalf("admitted %s", sel)
		}
	}
	if _, e := parseConfig(map[string]any{"energy_config": `{"profile":"D035/GB-C"}`, "auth_type": "bearer", "auth_token": "synthetic"}); e == nil {
		t.Fatal("authorized credential override")
	}
	for _, f := range []func(*energyConfig){func(x *energyConfig) { x.Endpoint = strings.Replace(x.Endpoint, "-C/", "-A/", 1) }, func(x *energyConfig) { x.RootGuards = nil }, func(x *energyConfig) { x.RecordGuards = nil }, func(x *energyConfig) { x.ValuePath = "/value_exc_vat" }, func(x *energyConfig) { x.Endpoint += "&period_from=2020-01-01" }} {
		c := d035Config(t)
		f(&c)
		if c.validate() == nil && validateReviewedConfig(c) == nil {
			t.Fatal("profile override admitted")
		}
	}
}
func TestD035SyntheticTariffNullGuardsAndNegativeZero(t *testing.T) {
	c := d035Config(t)
	now, _ := time.Parse(time.RFC3339, "2026-03-29T00:15:00Z")
	raw := `{"count":2,"next":null,"previous":null,"results":[{"value_inc_vat":-5,"valid_from":"2026-03-29T00:30:00Z","valid_to":"2026-03-29T01:00:00Z","payment_method":null},{"value_inc_vat":0,"valid_from":"2026-03-29T00:00:00Z","valid_to":"2026-03-29T00:30:00Z","payment_method":null}]}`
	decode := func(x string) any {
		d := json.NewDecoder(strings.NewReader(x))
		d.UseNumber()
		v, e := decodeTempoUniqueJSON(d, 0)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	result, e := normalize(c, decode(raw), now)
	if e != nil || result.Unit != "GBP/kWh" || len(result.Periods) != 2 || result.Periods[0].Value != 0 || result.Periods[1].Value != -.05 {
		t.Fatalf("result %#v %v", result, e)
	}
	for _, p := range [][2]string{{`"next":null,`, ``}, {`"next":null`, `"next":"https://other.invalid"`}, {`"payment_method":null`, `"payment_method":"DIRECT_DEBIT"`}, {`,"payment_method":null`, ``}, {`"count":2`, `"count":3`}, {`"count":2`, `"count":"2"`}, {`"value_inc_vat":-5`, `"value_inc_vat":"-5"`}, {`2026-03-29T01:00:00Z`, `2026-03-29T01:30:00Z`}, {`2026-03-29T00:00:00Z`, `2026-03-28T23:30:00Z`}} {
		if _, e = normalize(c, decode(strings.Replace(raw, p[0], p[1], 1)), now); e == nil {
			t.Fatalf("accepted mutation %v", p)
		}
	}
}

func TestD035ExactGETOfflineTransport(t *testing.T) {
	c := d035Config(t)
	now, _ := time.Parse(time.RFC3339, "2026-03-29T00:15:00Z")
	u, e := endpointFor(c, now)
	if e != nil {
		t.Fatal(e)
	}
	response := `{"count":1,"next":null,"results":[{"value_inc_vat":0,"valid_from":"2026-03-29T00:00:00Z","valid_to":"2026-03-29T00:30:00Z","payment_method":null}]}`
	transport := rateReviewTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != u.String() || r.Method != "GET" || r.Body != nil || len(r.Header) != 1 || r.Header.Get("Accept") != "application/json" {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	d, e := fetch(context.Background(), &http.Client{Transport: transport}, c, u, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = normalize(c, d, now); e != nil {
		t.Fatal(e)
	}
	response = strings.Replace(response, `"next":null`, `"next":null,"next":null`, 1)
	if _, e = fetch(context.Background(), &http.Client{Transport: transport}, c, u, now); e == nil {
		t.Fatal("duplicate response key admitted")
	}
}
