package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func tempoRetryBoundFixture(t *testing.T) (*handler, *tempoTransport, pollJob) {
	t.Helper()
	clearTempoRate(t)
	now := time.Now()
	a := now.AddDate(0, 0, -3).UTC().Format(time.RFC3339)
	b := now.AddDate(0, 0, 3).UTC().Format(time.RFC3339)
	raw := strings.Replace(strings.Replace(tempoSelectorFixture, "2026-01-01T00:00:00Z", a, 1), "2027-01-01T00:00:00Z", b, 1)
	c := tempoConfigFixture(t, raw)
	h := newHandler(sdk.ConnectorInfo{})
	st, _ := h.stateFor(c)
	tr := &tempoTransport{now: now}
	st.client = &http.Client{Transport: tr}
	v := map[string]any{"energy_config": raw, "remote_id": c.SourceID, "device_number": deviceNumber(c, c.SourceID), "platform_device_number": "svc-fixture"}
	if err := h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "fixture", DeviceConfig: v, AccessToken: "fixture-token"}); err != nil {
		t.Fatal(err)
	}
	return h, tr, h.jobs()[0]
}

func dueTempoRetry(h *handler) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound["fixture"].tempoRetryAt = time.Now().Add(-time.Millisecond)
}

func TestTempoKnownPreSendFailureRetryOnceSuccess(t *testing.T) {
	h, tr, j := tempoRetryBoundFixture(t)
	ctx := context.Background()
	n := 0
	var first string
	h.publishOverride = func(id, token string, p map[string]any, online bool) error {
		if !online || p["has_current"] != true || token != "fixture-token" {
			t.Fatal("wrong binding")
		}
		n++
		if n == 1 {
			first = marshal(p)
			return errMQTTBeforeSend
		}
		if marshal(p) != first {
			t.Fatal("timestamp/sample changed")
		}
		return nil
	}
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if n != 1 || h.bound["fixture"].tempoRetryAt.IsZero() {
		t.Fatal("immediate replay or no bounded retry")
	}
	dueTempoRetry(h)
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if n != 2 || tr.count() != 1 || !h.bound["fixture"].tempoRetryAt.IsZero() {
		t.Fatal("success replay or extra GET", n, tr.count())
	}
}

func TestTempoOnlyKnownPreSendFailureAndBoundedAttempts(t *testing.T) {
	for _, fail := range []error{errMQTTBeforeSend, errors.New("uncertain MQTT publish/PUBACK failure")} {
		h, tr, j := tempoRetryBoundFixture(t)
		ctx := context.Background()
		n := 0
		h.publishOverride = func(string, string, map[string]any, bool) error { n++; return fail }
		h.runJob(ctx, j)
		for i := 0; i < 8; i++ {
			b := h.bound["fixture"]
			if !b.tempoRetryAt.IsZero() {
				dueTempoRetry(h)
			}
			h.runJob(ctx, j)
		}
		want := 1
		if fail == errMQTTBeforeSend {
			want += len(tempoConnectRetryDelays)
		}
		if n != want || tr.count() != 1 || !h.bound["fixture"].tempoRetryAt.IsZero() {
			t.Fatal("unbounded or uncertain replay", fail, n, tr.count())
		}
	}
}

func TestTempoPreSendRetryRevocationAndChangedGeneration(t *testing.T) {
	h, _, j := tempoRetryBoundFixture(t)
	ctx := context.Background()
	n := 0
	h.publishOverride = func(string, string, map[string]any, bool) error { n++; return errMQTTBeforeSend }
	h.runJob(ctx, j)
	dueTempoRetry(h)
	raw := h.bound["fixture"].raw
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "fixture", DeviceConfig: raw, AccessToken: "replacement"}); err != nil {
		t.Fatal(err)
	}
	h.runJob(ctx, j)
	if n != 1 || !h.bound["fixture"].tempoRetryAt.IsZero() {
		t.Fatal("old generation retried")
	}
	newj := h.jobs()[0]
	h.runJob(ctx, newj)
	if n != 2 {
		t.Fatal("new binding not independent")
	}
	if err := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "fixture"}); err != nil {
		t.Fatal(err)
	}
	h.runJob(ctx, newj)
	if n != 2 {
		t.Fatal("revoked binding retried")
	}
}

func TestTempoRetryFreshnessMargin(t *testing.T) {
	now := time.Now().UTC()
	s := sample{Observed: now.Add(-time.Minute), Values: map[string]any{"has_current": true, "current_valid_to": now.Add(time.Hour).Format(time.RFC3339Nano)}}
	if !tempoRetryFresh(s, now) {
		t.Fatal("fresh denied")
	}
	s.Observed = now.Add(-tempoPoll + 10*time.Second)
	if tempoRetryFresh(s, now) {
		t.Fatal("nearly expired source permitted")
	}
	s.Observed = now
	s.Values["current_valid_to"] = now.Add(10 * time.Second).Format(time.RFC3339Nano)
	if tempoRetryFresh(s, now) {
		t.Fatal("nearly expired tariff interval permitted")
	}
	s.Values["current_valid_to"] = now.Add(time.Hour).Format(time.RFC3339Nano)
	s.Values["has_current"] = false
	if tempoRetryFresh(s, now) {
		t.Fatal("unknown current permitted")
	}
}
