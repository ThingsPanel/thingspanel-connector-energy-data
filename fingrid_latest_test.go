package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fingridVoucher(t *testing.T) (map[string]any, energyConfig) {
	t.Helper()
	for _, entry := range loadProviders(t) {
		if entry.Task != "D024" {
			continue
		}
		v, _ := loadProvider(t, entry)
		v["auth_token"] = strings.Repeat("a", 64)
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		return v, c
	}
	t.Fatal("missing D024")
	return nil, energyConfig{}
}

func fingridDoc(end time.Time, val string) string {
	return fmt.Sprintf(`{"datasetId":265,"startTime":%q,"endTime":%q,"value":%s,"modifiedAtUtc":%q}`, end.Add(-fingridPeriod).UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano), val, end.UTC().Format(time.RFC3339Nano))
}

func TestFingridExactContractAndVoucher(t *testing.T) {
	v, c := fingridVoucher(t)
	cfg := v["energy_config"].(map[string]any)
	compact := clone(cfg)
	for _, k := range []string{"timeout_seconds", "timestamp_mode", "records_path"} {
		delete(compact, k)
	}
	compact["data_license"] = "CC BY 4.0; own key and terms"
	input, _ := json.Marshal(compact)
	for _, n := range []int{32, 64, 68} {
		env := map[string]any{"energy_config": string(input), "auth_type": "header", "auth_header_name": "x-api-key", "auth_username": "", "auth_password": "", "auth_token": strings.Repeat("a", n)}
		wire, e := json.Marshal(env)
		if e != nil || len(wire) > 999 {
			t.Fatalf("form size exceeds stock 999 bytes for %d chars: %d", n, len(wire))
		}
		got, e := parseConfig(env)
		if e != nil || got.Auth.Token != strings.Repeat("a", n) || got.Auth.HeaderName != "x-api-key" {
			t.Fatal("voucher mismatch")
		}
		t.Logf("synthetic key length %d: whole serialized form %d bytes", n, len(wire))
	}
	for k, x := range map[string]any{"endpoint": fingridEndpoint + "?page=1", "provider_id": "other", "series_type": "forecast", "end_path": "/ignored", "region": "SE", "interval_seconds": 60, "min_request_gap_seconds": 2, "lock_auth": false, "attribution": "other"} {
		old := cfg[k]
		cfg[k] = x
		if _, e := parseConfig(v); e == nil {
			t.Fatal("accepted override", k)
		}
		cfg[k] = old
	}
	now := ts("2026-12-31T08:30:00Z")
	valid := fingridDoc(now, "0")
	d, e := normalize(c, decode(t, valid), now)
	if e != nil {
		t.Fatal(e)
	}
	s, _ := d.sample(c, now.Add(time.Minute))
	if !s.Observed.Equal(now) || s.Values["latest_completed_value"] != float64(0) || s.Values["has_current"] != false || s.Values["has_next"] != false {
		t.Fatal("bad completed interval")
	}
	if _, ok := s.Values["current_value"]; ok {
		t.Fatal("current value present")
	}
	for n, raw := range map[string]string{
		"wrong dataset":  strings.Replace(valid, `"datasetId":265`, `"datasetId":266`, 1),
		"string dataset": strings.Replace(valid, `"datasetId":265`, `"datasetId":"265"`, 1),
		"short period":   strings.Replace(valid, "08:27:00", "08:28:00", 1),
		"240s period":    strings.Replace(valid, "08:27:00", "08:26:00", 1),
		"non UTC":        strings.Replace(valid, "08:27:00Z", "08:27:00+00:00", 1),
		"future end":     fingridDoc(now.Add(time.Second), "1"),
		"expired":        fingridDoc(now.Add(-fingridMaxAge-time.Second), "1"),
		"negative":       fingridDoc(now, "-1"),
		"null":           fingridDoc(now, "null"),
		"string":         fingridDoc(now, `"1"`),
		"overflow":       fingridDoc(now, "1e999"),
		"array":          "[" + valid + "]",
		"missing":        `{"datasetId":265,"value":0}`,
	} {
		if _, e := normalize(c, decode(t, raw), now); e == nil {
			t.Error("accepted " + n)
		}
	}
}

type fingridRoundTripper func(*http.Request) (*http.Response, error)

func (f fingridRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFingridBindingPollReplayAndRecovery(t *testing.T) {
	resetProcessRates()
	v, c := fingridVoucher(t)
	h := newHandler(sdk.ConnectorInfo{})
	defer h.clearBindings()
	ctx := context.Background()
	v["remote_id"] = c.SourceID
	add := sdk.DeviceAddRequest{DeviceID: "synthetic-fi", AccessToken: "fake-mqtt", DeviceConfig: v}
	if e := h.OnDeviceAdd(ctx, add); e != nil {
		t.Fatal(e)
	}
	st, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	first := now.Add(-4 * time.Minute)
	second := first.Add(fingridPeriod)
	body := fingridDoc(first, "0")
	status := 200
	hits := 0
	st.client.Transport = fingridRoundTripper(func(r *http.Request) (*http.Response, error) {
		hits++
		if r.Method != "GET" || r.URL.String() != fingridEndpoint || r.Header.Get("x-api-key") != c.Auth.Token || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected request shape")
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	var published []map[string]any
	offline := 0
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if id != add.DeviceID || token != add.AccessToken {
			t.Fatal("wrong binding")
		}
		if !online {
			offline++
			return nil
		}
		published = append(published, payload)
		return nil
	}
	run := func() {
		resetProcessRates()
		st.mu.Lock()
		st.next = time.Time{}
		st.mu.Unlock()
		h.runJob(ctx, h.jobs()[0])
	}
	run()
	run() // duplicate must not re-publish or refresh observed_at/fetched_at
	if len(published) != 1 || published[0]["observed_at"] != first.Format(time.RFC3339Nano) || published[0]["latest_completed_value"] != float64(0) {
		t.Fatal("initial or duplicate telemetry wrong")
	}
	body = fingridDoc(first.Add(-fingridPeriod), "1")
	run()
	run()
	if len(published) != 1 || offline != 1 {
		t.Fatal("retrograde repeated")
	}
	body = fingridDoc(first, "0")
	run()
	if len(published) != 1 || offline != 1 {
		t.Fatal("equal-after-error repeated")
	}
	body = fingridDoc(second, "7")
	run()
	run()
	if len(published) != 2 || published[1]["observed_at"] != second.Format(time.RFC3339Nano) || published[1]["latest_completed_value"] != float64(7) {
		t.Fatal("recovery")
	}
	// Same bound identity on config refresh retains active binding source watermark.
	if e := h.OnDeviceAdd(ctx, add); e != nil {
		t.Fatal(e)
	}
	run()
	if len(published) != 2 {
		t.Fatal("binding refresh duplicated source interval")
	}
	status = 404
	run()
	run()
	if len(published) != 2 || offline != 2 {
		t.Fatal("404 status gate")
	}
	if hits != 10 {
		t.Logf("synthetic calls %d", hits)
	}
	if e := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: add.DeviceID}); e != nil || len(h.jobs()) != 0 {
		t.Fatal("binding deletion")
	}
}

func TestFingridCachedExpiryAndForbiddenHold(t *testing.T) {
	resetProcessRates()
	_, c := fingridVoucher(t)
	now := time.Now().UTC()
	st := &pollState{client: &http.Client{}, next: now.Add(time.Hour), seq: 1, fingridEnd: now.Add(-fingridMaxAge - time.Second)}
	data := &seriesData{Fetched: now, Unit: "gCO2/kWh", Periods: []interval{{Start: st.fingridEnd.Add(-fingridPeriod), End: st.fingridEnd, Value: 1}}}
	st.data = data
	one, sel := data.sample(c, now)
	st.samples = []sample{one}
	st.selection = sel
	for i := 0; i < 2; i++ {
		got, seq, e := st.samplesDue(context.Background(), c)
		if e == nil || len(got) != 0 || seq != 2 {
			t.Fatal("cache expiry did not emit one offline sequence")
		}
	}
	st.client.Transport = fingridRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"message":"synthetic forbidden"}`)), Request: r}, nil
	})
	st.next = time.Time{}
	before := time.Now()
	got, seq, e := st.samplesDue(context.Background(), c)
	if e == nil || len(got) != 0 || seq != 2 || st.next.Before(before.Add(24*time.Hour)) {
		t.Fatal("403 quota/access hold not applied")
	}
	if e := reserveRate(c, before.Add(time.Hour)); e == nil {
		t.Fatal("same credential quota hold bypass")
	}
	other := c
	other.Auth.Token = "different-synthetic-key"
	if e := reserveRate(other, before.Add(time.Hour)); e != nil {
		t.Fatal("unrelated owner credential blocked")
	}
	if strings.Contains(effectiveRateGroup(c), c.Auth.Token) {
		t.Fatal("raw key in rate identity")
	}
	resetProcessRates()
}
