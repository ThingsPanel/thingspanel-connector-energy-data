package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestBoundedCachedDeliveryRetry(t *testing.T) {
	ctx := context.Background()
	requests := 0
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++; fmt.Fprint(w, docAt(time.Now())) }))
	defer src.Close()
	c := base(src.URL)
	c.IntervalSeconds = 600
	h := newHandler(sdk.ConnectorInfo{})
	bind := func(token string) pollJob {
		v := cfgVoucher(c)
		v["remote_id"] = c.SourceID
		if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "device", AccessToken: token, DeviceConfig: v}); err != nil {
			t.Fatal(err)
		}
		jobs := h.jobs()
		if len(jobs) != 1 {
			t.Fatal("binding missing")
		}
		return jobs[0]
	}
	job := bind("first-token")
	var attempts []string
	var original []byte
	fail := true
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if id != "device" || !online {
			t.Fatal("wrong cached binding/status")
		}
		b, _ := json.Marshal(payload)
		if original == nil {
			original = b
		} else if string(original) != string(b) {
			t.Fatal("same sample payload changed before retry")
		}
		attempts = append(attempts, token)
		if fail {
			return errors.New("simulated uncertain transport failure")
		}
		return nil
	}
	nextRetry := func() { h.bound["device"].retryAfter = time.Now().Add(-time.Second) }
	h.runJob(ctx, job)
	if len(attempts) != 1 || requests != 1 || h.bound["device"].lastSeq != 0 {
		t.Fatal("failed send advanced or invalid initial fetch")
	}
	h.runJob(ctx, job)
	if len(attempts) != 1 {
		t.Fatal("unbounded immediate retry")
	}
	fail = false
	nextRetry()
	h.runJob(ctx, job)
	h.runJob(ctx, job)
	if len(attempts) != 2 || requests != 1 || h.bound["device"].lastSeq == 0 {
		t.Fatal("cached retry or definitive success suppression failed")
	}
	// Another generation must never inherit old retries; new sample allowed only
	// under new binding token. Revocation invalidates earlier job snapshots.
	old := job
	job = bind("second-token")
	h.runJob(ctx, old)
	if len(attempts) != 2 {
		t.Fatal("old generation replayed")
	}
	fail = true
	for i := 0; i < 8; i++ {
		nextRetry()
		h.runJob(ctx, job)
	}
	if len(attempts) != 8 || requests != 1 {
		t.Fatalf("limit exceeded or forced fetch %d %d", len(attempts), requests)
	}
	for _, a := range attempts[2:] {
		if a != "second-token" {
			t.Fatal("old credential reused")
		}
	}
	// New generation's retry deadline expires before another attempt.
	job = bind("third-token")
	h.runJob(ctx, job)
	nextRetry()
	h.bound["device"].retryDeadline = time.Now().Add(-time.Second)
	h.runJob(ctx, job)
	if len(attempts) != 9 || requests != 1 {
		t.Fatal("retry deadline ignored")
	}
	// A stale cached observation cannot be retransmitted by a new binding.
	job = bind("stale-token")
	st, err := h.stateFor(job.cfg)
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	oldObserved := st.data.Fetched
	st.data.Fetched = time.Now().Add(-time.Hour)
	st.samples[0].Observed = st.data.Fetched
	st.mu.Unlock()
	h.runJob(ctx, job)
	if len(attempts) != 9 || requests != 1 {
		t.Fatal("stale observation published or provider read forced")
	}
	st.mu.Lock()
	st.data.Fetched = oldObserved
	st.samples[0].Observed = oldObserved
	st.mu.Unlock()
	if err := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "device"}); err != nil {
		t.Fatal(err)
	}
	h.runJob(ctx, job)
	if len(attempts) != 9 || requests != 1 {
		t.Fatal("revoked binding delivered or fetched")
	}
}
