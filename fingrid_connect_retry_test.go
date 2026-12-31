package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fingridRetryFixture(t *testing.T) (*handler, *pollState, pollJob, *int) {
	t.Helper()
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	v, c := fingridVoucher(t)
	h := newHandler(sdk.ConnectorInfo{})
	t.Cleanup(h.clearBindings)
	v["remote_id"] = c.SourceID
	if e := h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "retry-fi", AccessToken: "mock-device-mqtt", DeviceConfig: v}); e != nil {
		t.Fatal(e)
	}
	st, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	end := time.Now().UTC().Add(-time.Minute)
	body := fingridDoc(end, "0")
	hits := 0
	st.client.Transport = fingridRoundTripper(func(r *http.Request) (*http.Response, error) {
		hits++
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	return h, st, h.jobs()[0], &hits
}

func fingridRetryDue(h *handler) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound["retry-fi"].fingridRetryAt = time.Now().Add(-time.Millisecond)
}

func TestFingridKnownConnectTwiceThenOneDelivery(t *testing.T) {
	h, _, j, hits := fingridRetryFixture(t)
	ctx := context.Background()
	attempts, sends := 0, 0
	var first string
	h.publishOverride = func(id, token string, p map[string]any, online bool) error {
		attempts++
		if id != "retry-fi" || token != "mock-device-mqtt" || !online || p["has_current"] != false || p["latest_completed_value"] != float64(0) || p["observed_at"] != p["latest_completed_to"] {
			t.Fatal("wrong scope/observation")
		}
		if attempts == 1 {
			first = marshal(p)
		} else if marshal(p) != first {
			t.Fatal("retry changed data")
		}
		if attempts <= 2 {
			return errMQTTBeforeSend
		}
		sends++
		return nil
	}
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	b := h.bound["retry-fi"]
	if attempts != 1 || b.fingridRetryAt.IsZero() || !b.fingridEnd.IsZero() {
		t.Fatal("retry or watermark wrong")
	}
	fingridRetryDue(h)
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if attempts != 2 || sends != 0 || b.fingridRetryAt.IsZero() || !b.fingridEnd.IsZero() {
		t.Fatal("second pre-send retry wrong")
	}
	fingridRetryDue(h)
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if attempts != 3 || sends != 1 || !b.fingridRetryAt.IsZero() || b.fingridEnd.IsZero() || *hits != 1 {
		t.Fatal("delivery or extra provider call")
	}
	// Same active binding refreshed with same credential/source cannot replay.
	raw := b.raw
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "retry-fi", AccessToken: "second-mock-mqtt", DeviceConfig: raw}); e != nil {
		t.Fatal(e)
	}
	h.runJob(ctx, h.jobs()[0])
	if attempts != 3 || sends != 1 || *hits != 1 {
		t.Fatal("binding refresh replay")
	}
}

func TestFingridConnectBoundAndUncertainSendNoRetry(t *testing.T) {
	for _, failure := range []error{errMQTTBeforeSend, errors.New("uncertain PUBLISH/PUBACK/status")} {
		h, _, j, hits := fingridRetryFixture(t)
		ctx := context.Background()
		attempts := 0
		h.publishOverride = func(string, string, map[string]any, bool) error { attempts++; return failure }
		h.runJob(ctx, j)
		for i := 0; i < 8; i++ {
			if !h.bound["retry-fi"].fingridRetryAt.IsZero() {
				fingridRetryDue(h)
			}
			h.runJob(ctx, j)
		}
		want := 1
		if failure == errMQTTBeforeSend {
			want += len(fingridConnectRetryDelays)
		} else if h.bound["retry-fi"].fingridEnd.IsZero() {
			t.Fatal("uncertain send lost watermark")
		}
		if attempts != want || *hits != 1 || !h.bound["retry-fi"].fingridRetryAt.IsZero() {
			t.Fatal("retry bound violation", attempts, *hits)
		}
	}
}

func TestFingridRetryCancelledByExpiryGenerationAndRevocation(t *testing.T) {
	h, st, j, _ := fingridRetryFixture(t)
	ctx := context.Background()
	attempts := 0
	h.publishOverride = func(_, _ string, _ map[string]any, online bool) error {
		if online {
			attempts++
			return errMQTTBeforeSend
		}
		return nil
	}
	h.runJob(ctx, j)
	fingridRetryDue(h)
	b := h.bound["retry-fi"]
	raw := b.raw
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "retry-fi", AccessToken: "replacement", DeviceConfig: raw}); e != nil {
		t.Fatal(e)
	}
	h.runJob(ctx, j)
	if attempts != 1 || !h.bound["retry-fi"].fingridRetryAt.IsZero() {
		t.Fatal("old generation retried")
	}
	newj := h.jobs()[0]
	h.runJob(ctx, newj)
	if attempts != 2 || h.bound["retry-fi"].fingridRetryAt.IsZero() {
		t.Fatal("new generation not independent")
	}
	fingridRetryDue(h)
	st.mu.Lock()
	// Simulate source progression to the local expiry boundary without sleeping.
	end := time.Now().UTC().Add(-fingridMaxAge + 10*time.Second)
	st.fingridEnd = end
	st.samples[0].Observed = end
	st.samples[0].Values["latest_completed_to"] = end.Format(time.RFC3339Nano)
	// Keep cached series selector stable while moving the interval.
	st.data.Periods[0].End = end
	st.data.Periods[0].Start = end.Add(-fingridPeriod)
	_, st.selection = st.data.sample(newj.cfg, time.Now())
	st.mu.Unlock()
	h.runJob(ctx, newj)
	if attempts != 2 || !h.bound["retry-fi"].fingridRetryAt.IsZero() {
		t.Fatal("near-expiry retry permitted")
	}
	if e := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "retry-fi"}); e != nil {
		t.Fatal(e)
	}
	h.runJob(ctx, newj)
	if attempts != 2 {
		t.Fatal("revoked binding retried")
	}
}

func TestFingridKnownThenUncertainSendStopsAndPendingDelete(t *testing.T) {
	ctx := context.Background()
	h, _, j, hits := fingridRetryFixture(t)
	attempts := 0
	h.publishOverride = func(string, string, map[string]any, bool) error {
		attempts++
		if attempts == 1 {
			return errMQTTBeforeSend
		}
		return errors.New("uncertain send")
	}
	h.runJob(ctx, j)
	fingridRetryDue(h)
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if attempts != 2 || *hits != 1 || h.bound["retry-fi"].fingridEnd.IsZero() || !h.bound["retry-fi"].fingridRetryAt.IsZero() {
		t.Fatal("uncertain outcome retried")
	}
	h2, _, j2, _ := fingridRetryFixture(t)
	n := 0
	h2.publishOverride = func(string, string, map[string]any, bool) error { n++; return errMQTTBeforeSend }
	h2.runJob(ctx, j2)
	fingridRetryDue(h2)
	if e := h2.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "retry-fi"}); e != nil {
		t.Fatal(e)
	}
	h2.runJob(ctx, j2)
	if n != 1 {
		t.Fatal("pending revoked generation attempted")
	}
}
