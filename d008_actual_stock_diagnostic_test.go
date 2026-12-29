package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

// Reads byte-exact synthetic vouchers genuinely persisted by stock CE API.
// Provider I/O uses the existing deterministic synthetic transport only.
func TestD008ActualStockVoucherInitialCandidatePathDiagnostic(t *testing.T) {
	path := os.Getenv("TP819_PERSISTED_FIXTURES")
	if path == "" {
		t.Skip("external stock-persisted synthetic vouchers not supplied")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var persisted map[string]string
	if e = json.Unmarshal(raw, &persisted); e != nil || len(persisted) != 5 {
		t.Fatal("stock fixture inventory mismatch")
	}
	clearTempoRate(t)
	h := newHandler(sdk.ConnectorInfo{})
	now := time.Now()
	ctx := context.Background()
	tr := &tempoTransport{now: now}
	client := &http.Client{Transport: tr}
	ids := map[string]string{}
	configs := map[string]energyConfig{}
	for _, name := range []string{"D008-valid-a", "D008-valid-b"} {
		v := parseMap(persisted[name])
		cfg, e := parseConfig(v)
		if e != nil || cfg.TempoContract == nil || cfg.Auth.Type != "none" || cfg.Endpoint != tempoOrigin+"/api/today" {
			t.Fatal("stock voucher failed reviewed candidate parser", e)
		}
		if _, duplicate := ids[cfg.SourceID]; duplicate {
			t.Fatal("duplicate contract source identity")
		}
		configs[cfg.SourceID] = cfg
		st, e := h.stateFor(cfg)
		if e != nil {
			t.Fatal(e)
		}
		st.client = client
		found, e := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: persisted[name]})
		if e != nil || len(found.List) != 1 {
			t.Fatal("candidate SDK discovery failed", e)
		}
		d := found.List[0]
		if d.DeviceNumber != deviceNumber(cfg, cfg.SourceID) {
			t.Fatal("source identity mismatch")
		}
		ids[cfg.SourceID] = name
		v["remote_id"] = cfg.SourceID
		v["device_number"] = d.DeviceNumber
		v["platform_device_number"] = "svc-" + name
		if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: name, DeviceConfig: v, AccessToken: "fixture-" + name}); e != nil {
			t.Fatal("candidate SDK bind failed", e)
		}
	}
	if len(h.jobs()) != 2 || tr.count() != 1 {
		t.Fatal("distinct tenant contract state/shared color GET mismatch")
	}
	got := map[string]float64{}
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if !online || token != "fixture-"+id {
			t.Fatal("wrong fixture publish")
		}
		source, ok := payload["source_id"].(string)
		if !ok || ids[source] != id {
			t.Fatal("cross-contract source leak")
		}
		value, ok := payload["current_value"].(float64)
		if !ok {
			t.Fatal("current value missing")
		}
		got[source] = value
		return nil
	}
	for _, j := range h.jobs() {
		h.runJob(ctx, j)
	}
	if len(got) != 2 || tr.count() != 1 {
		t.Fatal("missing per-contract telemetry or duplicate GET")
	}
	loc, _ := time.LoadLocation("Europe/Paris")
	// Synthetic transport supplies previous BLEU before 06:00, otherwise BLANC today.
	local := now.In(loc)
	for source, cfg := range configs {
		var want float64
		if local.Hour() < 6 {
			want = *cfg.TempoContract.Prices["BLEU"].HC
		} else if local.Hour() < 22 {
			want = *cfg.TempoContract.Prices["BLANC"].HP
		} else {
			want = *cfg.TempoContract.Prices["BLANC"].HC
		}
		if got[source] != want {
			t.Fatalf("owner contract instead of provider price expected for %s", source)
		}
	}
	before := tr.count()
	for _, name := range []string{"D008-GUI-manual-deny-runtime", "D008-GUI-auto-deny-runtime", "D008-null-rate-deny-runtime"} {
		if _, e := parseConfig(parseMap(persisted[name])); e == nil {
			t.Fatal("invalid stored form accepted")
		}
		if _, e := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: persisted[name]}); e == nil {
			t.Fatal("invalid persisted form reached discovery")
		}
	}
	if tr.count() != before {
		t.Fatal("invalid form caused provider I/O")
	}
	if _, ok := persisted["D008-oversize"]; ok {
		t.Fatal("oversize stock config persisted")
	}
	t.Log("stock exact saved vouchers: candidate 2 distinct source identities, SDK discovery/bind/current synthetic valid, <=1 shared GET, GUI manual/auto and null-rate reject before I/O")
}

func TestD008ReproducesCachedFailedPublishNoRetry(t *testing.T) {
	path := os.Getenv("TP819_PERSISTED_FIXTURES")
	if path == "" {
		t.Skip("external stock-persisted synthetic vouchers not supplied")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var persisted map[string]string
	if e = json.Unmarshal(raw, &persisted); e != nil || len(persisted) != 5 {
		t.Fatal("stock fixture inventory mismatch")
	}
	clearTempoRate(t)
	h := newHandler(sdk.ConnectorInfo{})
	now := time.Now()
	ctx := context.Background()
	tr := &tempoTransport{now: now}
	client := &http.Client{Transport: tr}
	ids := map[string]string{}
	configs := map[string]energyConfig{}
	for _, name := range []string{"D008-valid-a", "D008-valid-b"} {
		v := parseMap(persisted[name])
		cfg, e := parseConfig(v)
		if e != nil || cfg.TempoContract == nil || cfg.Auth.Type != "none" || cfg.Endpoint != tempoOrigin+"/api/today" {
			t.Fatal("stock voucher failed reviewed candidate parser", e)
		}
		if _, duplicate := ids[cfg.SourceID]; duplicate {
			t.Fatal("duplicate contract source identity")
		}
		configs[cfg.SourceID] = cfg
		st, e := h.stateFor(cfg)
		if e != nil {
			t.Fatal(e)
		}
		st.client = client
		found, e := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: persisted[name]})
		if e != nil || len(found.List) != 1 {
			t.Fatal("candidate SDK discovery failed", e)
		}
		d := found.List[0]
		if d.DeviceNumber != deviceNumber(cfg, cfg.SourceID) {
			t.Fatal("source identity mismatch")
		}
		ids[cfg.SourceID] = name
		v["remote_id"] = cfg.SourceID
		v["device_number"] = d.DeviceNumber
		v["platform_device_number"] = "svc-" + name
		if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: name, DeviceConfig: v, AccessToken: "fixture-" + name}); e != nil {
			t.Fatal("candidate SDK bind failed", e)
		}
	}
	if len(h.jobs()) != 2 || tr.count() != 1 {
		t.Fatal("distinct tenant contract state/shared color GET mismatch")
	}
	attempts := map[string]int{}
	successes := map[string]int{}
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if !online || token != "fixture-"+id {
			t.Fatal("wrong binding")
		}
		source, ok := payload["source_id"].(string)
		if !ok || ids[source] != id {
			t.Fatal("cross-contract source leak")
		}
		if _, ok = payload["current_value"].(float64); !ok {
			t.Fatal("no price")
		}
		attempts[id]++
		if id == "D008-valid-b" && attempts[id] == 1 {
			return errors.New("synthetic first send failure")
		}
		successes[id]++
		return nil
	}
	for i := 0; i < 3; i++ {
		for _, j := range h.jobs() {
			h.runJob(ctx, j)
		}
	}
	if attempts["D008-valid-a"] != 1 || successes["D008-valid-a"] != 1 || attempts["D008-valid-b"] != 1 || successes["D008-valid-b"] != 0 || tr.count() != 1 {
		t.Fatal("expected exact same-sequence suppression not reproduced", attempts, successes, tr.count())
	}
	t.Log("Exact two stock-persisted vouchers; A delivered, B known first failure and no repeat attempt in unchanged sequence; one provider fixture GET. This reproduces a source limitation, NOT actual CI root cause.")
}
