package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type rateReviewTransport func(*http.Request) (*http.Response, error)

func (f rateReviewTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func d014RateFixture(now time.Time) string {
	a := now.UTC().Truncate(15 * time.Minute)
	return fmt.Sprintf(`{"license_info":%q,"unit":"EUR / MWh","deprecated":false,"unix_seconds":[%d,%d],"price":[10,20]}`, smardLicenseV1, a.Unix(), a.Add(15*time.Minute).Unix())
}
func d014RateResp(status int, retry, body string) *http.Response {
	h := make(http.Header)
	if retry != "" {
		h.Set("Retry-After", retry)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}
func d014RateProfiles(t *testing.T) []energyConfig {
	t.Helper()
	var cs []energyConfig
	for _, entry := range loadProviders(t) {
		if entry.Task != "D014" {
			continue
		}
		v, _ := loadProvider(t, entry)
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		compact, e := parseConfig(map[string]any{"energy_config": fmt.Sprintf(`{"profile":"D014/%s"}`, entry.Region)})
		if e != nil || groupKey(compact) != groupKey(c) {
			t.Fatal("compact changed rate scope", entry.Region, e)
		}
		if c.IntervalSeconds != 3600 || c.MinRequestGapSeconds != 60 || c.RateGroup != "energy-charts" {
			t.Fatal("effective profile schedule changed", entry.Region)
		}
		cs = append(cs, c)
	}
	if len(cs) != 15 {
		t.Fatal("D014 scope", len(cs))
	}
	return cs
}
func TestD014RateReviewFifteenConcurrentColdStart(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	cs := d014RateProfiles(t)
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	type event struct {
		at     time.Time
		region string
	}
	var mu sync.Mutex
	var calls []event
	pending := append([]energyConfig(nil), cs...)
	for slot := 0; slot < 15; slot++ {
		now := start.Add(time.Duration(slot) * time.Minute)
		var wg sync.WaitGroup
		gate := make(chan struct{})
		done := make(chan string, len(pending))
		for _, cfg := range pending {
			c := cfg
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				cli := &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
					if req.Method != "GET" || req.URL.Host != "api.energy-charts.info" || req.URL.Path != "/price" || req.URL.Query().Get("bzn") != c.Region {
						t.Error("incorrect official source request")
					}
					mu.Lock()
					calls = append(calls, event{now, c.Region})
					mu.Unlock()
					return d014RateResp(200, "", d014RateFixture(now)), nil
				})}
				d, e := fetchSeries(context.Background(), c, cli, now)
				if e == nil && d != nil {
					done <- c.Region
					return
				}
				pe, ok := e.(*pollError)
				if !ok || pe.reason != "shared provider rate limit" || pe.retryAfter != time.Minute {
					t.Errorf("unexpected blocked startup %s: %v", c.Region, e)
				}
			}()
		}
		close(gate)
		wg.Wait()
		close(done)
		successes := map[string]bool{}
		for id := range done {
			successes[id] = true
		}
		if len(successes) != 1 {
			t.Fatalf("slot %d reached %d zones instead of one", slot, len(successes))
		}
		next := []energyConfig{}
		for _, c := range pending {
			if !successes[c.Region] {
				next = append(next, c)
			}
		}
		pending = next
	}
	if len(pending) != 0 || len(calls) != 15 {
		t.Fatal("cold startup requests", len(pending), len(calls))
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].at.Before(calls[j].at) })
	regions := map[string]bool{}
	for i, c := range calls {
		regions[c.region] = true
		if i > 0 && c.at.Sub(calls[i-1].at) < time.Minute {
			t.Fatal("aggregate gap breached")
		}
	}
	if len(regions) != 15 || calls[14].at.Sub(calls[0].at) != 14*time.Minute {
		t.Fatal("cold start evidence")
	}
	t.Log("15 simultaneous canonical zones: one actual mock transport request each virtual 60s slot, 15 unique zones in 14 minutes from first to last; no network")
}
func TestD014RateReviewSharedRetryAndSlowerConfig(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	cs := d014RateProfiles(t)
	base := time.Now().UTC()
	var hit atomic.Int32
	cli := &http.Client{Transport: rateReviewTransport(func(*http.Request) (*http.Response, error) {
		hit.Add(1)
		return d014RateResp(429, "180", ""), nil
	})}
	at := func(c energyConfig, dt time.Duration) error {
		_, e := fetchSeries(context.Background(), c, cli, base.Add(dt))
		return e
	}
	if e := at(cs[0], 0); e == nil || hit.Load() != 1 {
		t.Fatal("expected actual synthetic 429", e)
	}
	for _, c := range cs[1:] {
		if e := at(c, 2*time.Minute); e == nil || hit.Load() != 1 {
			t.Fatal("429 Retry-After shared gate breached", e)
		}
	}
	// Reset isolated fake provider for an independent HTTP-date case. Actual
	// fetchSeries extends against wall clock, so anchor the initial call to
	// that same wall clock, then use fake future times only for denied checks.
	resetProcessRates()
	base = time.Now().UTC()
	expectedDate := base.Add(12 * time.Minute).Truncate(time.Second)
	cli.Transport = rateReviewTransport(func(*http.Request) (*http.Response, error) {
		hit.Add(1)
		return d014RateResp(503, expectedDate.Format(http.TimeFormat), ""), nil
	})
	if e := at(cs[1], 0); e == nil || hit.Load() != 2 {
		t.Fatal("expected synthetic 503", e)
	}
	processLimiter.mu.Lock()
	deadline := processLimiter.groups["energy-charts"].next
	processLimiter.mu.Unlock()
	if deadline.Before(expectedDate) || deadline.After(expectedDate.Add(2*time.Second)) {
		t.Fatal("HTTP-date Retry-After deadline mismatch", deadline, expectedDate)
	}
	for _, c := range cs {
		if e := at(c, expectedDate.Add(-time.Second).Sub(base)); e == nil || hit.Load() != 2 {
			t.Fatal("503 shared Retry-After gate breached", e)
		}
	}
	// Independently reset virtual state for the slower operator configuration,
	// not production.
	resetProcessRates()
	cli.Transport = rateReviewTransport(func(*http.Request) (*http.Response, error) {
		hit.Add(1)
		return d014RateResp(200, "", d014RateFixture(base.Add(22*time.Minute))), nil
	})
	slower, e := parseConfig(map[string]any{"energy_config": fmt.Sprintf(`{"profile":"D014/%s","interval_seconds":7200,"min_request_gap_seconds":120,"timeout_seconds":17}`, cs[2].Region)})
	if e != nil || slower.RateGroup != cs[2].RateGroup {
		t.Fatal("slower profile scope", e)
	}
	if e := at(slower, 22*time.Minute); e != nil || hit.Load() != 3 {
		t.Fatal("expected slower allowed", e)
	}
	if e := at(cs[3], 23*time.Minute); e == nil || hit.Load() != 3 {
		t.Fatal("default zone bypassed stricter existing shared gap", e)
	}
	t.Log("429 delta Retry-After shared across 15 zones; 503 HTTP-date anchored to real clock exact deadline shared; slower config retains group and existing stricter gap")
}

func TestD014RateReviewMissingAndInvalidRetryAfterFallback(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	cs := d014RateProfiles(t)
	now := time.Now().UTC()
	var hits atomic.Int32
	cli := &http.Client{Transport: rateReviewTransport(func(*http.Request) (*http.Response, error) {
		count := hits.Add(1)
		if count == 1 {
			return d014RateResp(429, "", ""), nil
		}
		if count == 2 {
			return d014RateResp(429, "invalid", ""), nil
		}
		return d014RateResp(200, "", d014RateFixture(now)), nil
	})}
	if _, e := fetchSeries(context.Background(), cs[0], cli, now); e == nil || hits.Load() != 1 {
		t.Fatal("expected synthetic 429")
	}
	processLimiter.mu.Lock()
	rec := processLimiter.groups["energy-charts"]
	processLimiter.mu.Unlock()
	if rec.gap != 120*time.Second {
		t.Fatal("first fallback not 120s", rec)
	}
	for _, c := range cs {
		if _, e := fetchSeries(context.Background(), c, cli, rec.next.Add(-time.Second)); e == nil || hits.Load() != 1 {
			t.Fatal("120s fallback breached", e)
		}
	}
	// Actual fallback uses wall time. Move only reservation deadline to a
	// virtual completed wait, retaining prior gap, to avoid sleeping or skewing
	// the actual response wall-clock calculation.
	processLimiter.mu.Lock()
	rec.next = time.Now().Add(-time.Second)
	processLimiter.groups["energy-charts"] = rec
	processLimiter.mu.Unlock()
	now = time.Now().UTC()
	if _, e := fetchSeries(context.Background(), cs[1], cli, now); e == nil || hits.Load() != 2 {
		t.Fatal("expected invalid-header 429")
	}
	processLimiter.mu.Lock()
	rec = processLimiter.groups["energy-charts"]
	processLimiter.mu.Unlock()
	if rec.gap != 240*time.Second {
		t.Fatal("second fallback not 240s", rec)
	}
	for _, c := range cs {
		if _, e := fetchSeries(context.Background(), c, cli, rec.next.Add(-time.Second)); e == nil || hits.Load() != 2 {
			t.Fatal("240s fallback breached", e)
		}
	}
	now = rec.next
	if _, e := fetchSeries(context.Background(), cs[2], cli, now); e != nil || hits.Load() != 3 {
		t.Fatal("successful later voucher", e)
	}
	processLimiter.mu.Lock()
	rec = processLimiter.groups["energy-charts"]
	processLimiter.mu.Unlock()
	if rec.gap != 240*time.Second {
		t.Fatal("unrelated successful zone reset shared fallback")
	}
	// Repeated quotas remain conservative, bounded and scoped; no raw HTTP.
	for i := 0; i < 15; i++ {
		reviewedD014FallbackRate(cs[0], now)
	}
	processLimiter.mu.Lock()
	rec = processLimiter.groups["energy-charts"]
	processLimiter.mu.Unlock()
	if rec.gap != 24*time.Hour {
		t.Fatal("fallback cap", rec)
	}
	t.Log("all 15 D014 zones share 120s then 240s fallback after missing/invalid 429 header; successful other zone retains stricter gap; repeated fallback capped at 24h")
}
func TestD014RateReviewLongValidAndOtherProviderUnaffected(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	cs := d014RateProfiles(t)
	now := time.Now().UTC()
	cli := &http.Client{Transport: rateReviewTransport(func(*http.Request) (*http.Response, error) { return d014RateResp(429, "172800", ""), nil })}
	_, e := fetchSeries(context.Background(), cs[0], cli, now)
	pe, ok := e.(*pollError)
	if !ok || pe.retryAfter != 48*time.Hour {
		t.Fatal("valid longer delay shortened", e)
	}
	processLimiter.mu.Lock()
	rec := processLimiter.groups["energy-charts"]
	processLimiter.mu.Unlock()
	if rec.next.Before(now.Add(48 * time.Hour)) {
		t.Fatal("shared longer delay shortened")
	}
	// Unrelated generic source retains pre-existing no-header behavior.
	other := base("http://127.0.0.1:1")
	other.RateGroup = "unrelated-review"
	other.MinRequestGapSeconds = 60
	other = mustConfig(t, other)
	cli.Transport = rateReviewTransport(func(*http.Request) (*http.Response, error) { return d014RateResp(429, "", ""), nil })
	_, e = fetchSeries(context.Background(), other, cli, now)
	pe, ok = e.(*pollError)
	if !ok || pe.retryAfter != 0 {
		t.Fatal("unrelated provider fallback changed", e)
	}
	processLimiter.mu.Lock()
	rec = processLimiter.groups[other.RateGroup]
	processLimiter.mu.Unlock()
	if rec.gap != 60*time.Second {
		t.Fatal("unrelated group gap changed")
	}
	t.Log("valid D014 48h Retry-After not shortened; unrelated provider no-header behavior unchanged")
}
func TestD014RateReviewDeliveryCacheAndDiscovery(t *testing.T) {
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	c := d014RateProfiles(t)[0]
	now := time.Now().UTC()
	var hit atomic.Int32
	h := newHandler(sdk.ConnectorInfo{})
	s, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	s.client = &http.Client{Transport: rateReviewTransport(func(*http.Request) (*http.Response, error) {
		hit.Add(1)
		return d014RateResp(200, "", d014RateFixture(now)), nil
	})}
	compact, e := parseConfig(map[string]any{"energy_config": fmt.Sprintf(`{"profile":"D014/%s"}`, c.Region), "remote_id": c.SourceID})
	if e != nil {
		t.Fatal(e)
	}
	other, e := h.stateFor(compact)
	if e != nil || s != other {
		t.Fatal("discovery and binding cache not shared", e)
	}
	_, seq, e := s.samplesDue(context.Background(), c)
	if e != nil || seq != 1 || hit.Load() != 1 {
		t.Fatal("initial transport", e)
	}
	if wait := time.Until(s.next); wait < 3590*time.Second || wait > 3600*time.Second {
		t.Fatal("actual D014 next not 3600 seconds", wait)
	}
	for i := 0; i < 300; i++ {
		if _, _, e := other.samplesDue(context.Background(), compact); e != nil || hit.Load() != 1 {
			t.Fatal("delivery cache triggered network", e)
		}
	}
	s.mu.Lock()
	s.selection = "synthetic-previous-period"
	s.mu.Unlock()
	_, seq, e = s.samplesDue(context.Background(), c)
	if e != nil || seq != 2 || hit.Load() != 1 {
		t.Fatal("cache interval transition triggered external request", e)
	}
	t.Log("actual pollState: profile next=3600s, compact/full shared cache, 300 repeated delivery evaluations plus simulated period transition (no time advance) consumed no extra transport request")
}
