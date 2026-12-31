package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

// Real discovery/cache/binding, mock upstream, no provider/broker access.
func nesoRetryBoundFixture(t *testing.T, profile string, current int) (*handler, *pollState, pollJob, *int) {
	t.Helper()
	resetProcessRates()
	t.Cleanup(resetProcessRates)
	v, c := nesoVoucher(t, profile)
	now := time.Now().UTC()
	anchor := now.Truncate(30 * time.Minute)
	if anchor.Add(30*time.Minute).Sub(now) < 2*time.Minute {
		t.Skip("avoid crossing cache selection or freshness margin")
	}
	h := newHandler(sdk.ConnectorInfo{})
	st, err := h.stateFor(c)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	exact := strings.Replace(c.Endpoint, nesoRollingMarker, "/"+anchor.Format("2006-01-02T15:04Z")+"/", 1)
	st.client = &http.Client{Transport: rateReviewTransport(func(req *http.Request) (*http.Response, error) {
		hits++
		if req.Method != "GET" || req.URL.String() != exact || req.Body != nil {
			return nil, fmt.Errorf("unexpected fixture request")
		}
		rows := []any{}
		for _, item := range []struct{ offset, value int }{{0, current}, {1, 11}, {3, 33}} {
			from := anchor.Add(time.Duration(item.offset) * 30 * time.Minute)
			rows = append(rows, map[string]any{"from": from.Format("2006-01-02T15:04Z"), "to": from.Add(30 * time.Minute).Format("2006-01-02T15:04Z"), "intensity": map[string]any{"forecast": item.value, "actual": 999}})
		}
		doc := nesoBody(c, rows)
		body, e := json.Marshal(doc)
		if e != nil {
			return nil, e
		}
		return d014RateResp(200, "", string(body)), nil
	})}
	ctx := context.Background()
	found, err := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: marshal(v)})
	if err != nil || found.Total != 1 || hits != 1 || st.seq != 1 || len(st.samples) != 1 {
		t.Fatalf("fixture discovery: hit=%d seq=%d err=%v", hits, st.seq, err)
	}
	v["remote_id"] = c.SourceID
	v["device_number"] = deviceNumber(c, c.SourceID)
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "fixture", AccessToken: "fixture-only", DeviceConfig: v}); err != nil {
		t.Fatal(err)
	}
	return h, st, h.jobs()[0], &hits
}

func forceNESORetryDue(h *handler) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound["fixture"].nesoRetryAt = time.Now().Add(-time.Millisecond)
}

func TestNESOSameEnvelopeKnownBeforeSendRetryOnce(t *testing.T) {
	for _, profile := range nesoProfiles {
		for _, current := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s/%d", profile, current), func(t *testing.T) {
				h, st, j, hits := nesoRetryBoundFixture(t, profile, current)
				ctx := context.Background()
				selection := st.selection
				attempts := 0
				var first string
				h.publishOverride = func(id, token string, p map[string]any, online bool) error {
					if !online || id != "fixture" || token != "fixture-only" || p["current_value"] != float64(current) || p["has_current"] != true {
						t.Fatal("unexpected scoped telemetry")
					}
					attempts++
					if attempts == 1 {
						first = marshal(p)
						return errMQTTBeforeSend
					}
					if marshal(p) != first {
						t.Fatal("cached sample changed")
					}
					return nil
				}
				h.runJob(ctx, j)
				h.runJob(ctx, j)
				b := h.bound["fixture"]
				if attempts != 1 || b.nesoRetryAt.IsZero() || b.nesoRetryCount != 1 || !b.tempoRetryAt.IsZero() || st.seq != 1 {
					t.Fatal("no bounded retry or immediate duplicate")
				}
				if b.nesoRetryAt.Before(time.Now().Add(time.Second)) {
					t.Fatal("first retry not delayed")
				}
				forceNESORetryDue(h)
				h.runJob(ctx, j)
				h.runJob(ctx, j)
				if attempts != 2 || *hits != 1 || st.seq != 1 || st.selection != selection || !b.nesoRetryAt.IsZero() {
					t.Fatalf("bad success/dedup attempts=%d hits=%d", attempts, *hits)
				}
				t.Logf("exact scoped profile %s current=%d: discovery once, known pre-send failure, one delayed same-sample retry, no additional GET or success replay", profile, current)
			})
		}
	}
}

func TestNESORetryDeniedUncertainAndBounded(t *testing.T) {
	for _, fail := range []error{errMQTTBeforeSend, errors.New("MQTT publish failed"), nesoConnectFailure(true, packets.ErrorRefusedNotAuthorised)} {
		h, st, j, hits := nesoRetryBoundFixture(t, "D033-national", 0)
		ctx := context.Background()
		attempts := 0
		h.publishOverride = func(string, string, map[string]any, bool) error { attempts++; return fail }
		h.runJob(ctx, j)
		for i := 0; i < 8; i++ {
			b := h.bound["fixture"]
			if !b.nesoRetryAt.IsZero() {
				forceNESORetryDue(h)
			}
			h.runJob(ctx, j)
		}
		want := 1
		if errors.Is(fail, errMQTTBeforeSend) {
			want += 5
		}
		if attempts != want || *hits != 1 || st.seq != 1 || !h.bound["fixture"].nesoRetryAt.IsZero() {
			t.Fatalf("unbounded/uncertain/denied retry: %v attempts=%d hits=%d", fail, attempts, *hits)
		}
	}
	// Missing broker/token must not arm a retry on the real publish path.
	for _, missingToken := range []bool{false, true} {
		h, _, j, hits := nesoRetryBoundFixture(t, "D033-national", 0)
		if missingToken {
			h.info.MQTTBroker = "tcp://127.0.0.1:1" // never contacted without token
			h.bound["fixture"].token = ""
		}
		h.runJob(context.Background(), j)
		if !h.bound["fixture"].nesoRetryAt.IsZero() || *hits != 1 {
			t.Fatal("missing authorization armed retry")
		}
	}
}

func TestNESORetryExpiryGateAndRevocation(t *testing.T) {
	h, st, j, hits := nesoRetryBoundFixture(t, "D033-national", 0)
	ctx := context.Background()
	attempts := 0
	h.publishOverride = func(string, string, map[string]any, bool) error { attempts++; return errMQTTBeforeSend }
	h.runJob(ctx, j)
	forceNESORetryDue(h)
	// Artificially age the local cached observation without dispatching
	// another HTTP request or changing selected interval.
	st.samples[0].Observed = time.Now().Add(-time.Hour)
	h.runJob(ctx, j)
	if attempts != 1 || !h.bound["fixture"].nesoRetryAt.IsZero() || *hits != 1 {
		t.Fatal("expired cached observation replay")
	}
	h, _, j, hits = nesoRetryBoundFixture(t, "D033-national", 0)
	attempts = 0
	h.publishOverride = func(string, string, map[string]any, bool) error { attempts++; return errMQTTBeforeSend }
	h.runJob(ctx, j)
	forceNESORetryDue(h)
	raw := h.bound["fixture"].raw
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "fixture", AccessToken: "rotated-fixture", DeviceConfig: raw}); err != nil {
		t.Fatal(err)
	}
	h.runJob(ctx, j)
	if attempts != 1 || !h.bound["fixture"].nesoRetryAt.IsZero() {
		t.Fatal("stale generation retried")
	}
	newJ := h.jobs()[0]
	h.runJob(ctx, newJ)
	if attempts != 2 {
		t.Fatal("new generation did not independently publish")
	}
	forceNESORetryDue(h)
	if err := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "fixture"}); err != nil {
		t.Fatal(err)
	}
	// A stale queued job must not recreate the state, refetch, or send.
	h.runJob(ctx, newJ)
	if len(h.jobs()) != 0 || h.bound["fixture"] != nil || h.states[newJ.key] != nil || attempts != 2 || *hits != 1 {
		t.Fatal("revocation retained retry or recreated poll state")
	}
}

func TestNESORetryFreshExactBoundaries(t *testing.T) {
	_, c := nesoVoucher(t, "D033-national")
	now := ts("2026-12-31T04:10:00Z")
	sm := sample{Observed: now, Values: map[string]any{"has_current": true, "current_value": float64(0), "current_valid_from": "2026-12-31T04:00:00Z", "current_valid_to": "2026-12-31T04:30:00Z"}}
	if !nesoRetryFresh(c, sm, now) || !nesoRetryFresh(c, sm, now.Add(19*time.Minute)) {
		t.Fatal("valid zero not retryable")
	}
	for _, at := range []time.Time{now.Add(-time.Second), now.Add(19*time.Minute + 40*time.Second), now.Add(20 * time.Minute)} {
		if nesoRetryFresh(c, sm, at) {
			t.Fatal("future/expired/margin retry accepted", at)
		}
	}
	sm.Observed = now.Add(-time.Hour + 20*time.Second)
	if nesoRetryFresh(c, sm, now) {
		t.Fatal("fetch cadence margin accepted")
	}
	sm.Observed = now
	for _, invalid := range []any{nil, "0", false, float64(-1)} {
		sm.Values["current_value"] = invalid
		if nesoRetryFresh(c, sm, now) {
			t.Fatal("invalid current accepted")
		}
	}
	sm.Values["current_value"] = float64(0)
	sm.Values["has_current"] = false
	if nesoRetryFresh(c, sm, now) {
		t.Fatal("inactive sample accepted")
	}
}

// Local MQTT stub emits a single typed refusal and no telemetry. Verify
// explicit 3.1.1 CONNECT preserves the observed refusal with no fallback.
// This does not exercise an actual ThingsPanel broker or network credentials.
func TestNESOConnectRefusalClassification(t *testing.T) {
	for _, tc := range []struct {
		code  byte
		retry bool
	}{{packets.ErrRefusedServerUnavailable, true}, {packets.ErrRefusedBadUsernameOrPassword, false}, {packets.ErrRefusedNotAuthorised, false}, {packets.ErrRefusedIDRejected, false}} {
		t.Run(fmt.Sprintf("code%d", tc.code), func(t *testing.T) {
			l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP("127.0.0.1")})
			if e != nil {
				t.Fatal(e)
			}
			defer l.Close()
			done := make(chan error, 1)
			go func() {
				l.SetDeadline(time.Now().Add(3 * time.Second))
				conn, e := l.AcceptTCP()
				if e != nil {
					done <- e
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				p, e := packets.ReadPacket(conn)
				if e != nil {
					done <- e
					return
				}
				connect, ok := p.(*packets.ConnectPacket)
				if !ok || connect.ProtocolVersion != 4 {
					done <- errors.New("unexpected CONNECT protocol")
					return
				}
				reply := packets.NewControlPacket(packets.Connack).(*packets.ConnackPacket)
				reply.ReturnCode = tc.code
				if e = reply.Write(conn); e != nil {
					done <- e
					return
				}
				done <- nil
			}()
			_, c := nesoVoucher(t, "D033-national")
			h := newHandler(sdk.ConnectorInfo{MQTTBroker: "tcp://" + l.Addr().String()})
			b := &binding{config: c, token: "fixture-only"}
			e = h.publishLocked("fixture", b, map[string]any{"current_value": 0}, true)
			if e == nil || errors.Is(e, errMQTTBeforeSend) != tc.retry || b.client != nil {
				t.Fatal("incorrect refusal classification", e)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
	if errors.Is(nesoConnectFailure(false, packets.ErrorRefusedServerUnavailable), errMQTTBeforeSend) ||
		errors.Is(nesoConnectFailure(true, errors.New("unexpected")), errMQTTBeforeSend) ||
		errors.Is(nesoConnectFailure(true, fmt.Errorf("local: %w", packets.ErrorNetworkError)), errMQTTBeforeSend) ||
		errors.Is(nesoConnectFailure(true, fmt.Errorf("%w: %w", packets.ErrorNetworkError, syscall.EACCES)), errMQTTBeforeSend) ||
		!errors.Is(nesoConnectFailure(true, fmt.Errorf("%w: %w", packets.ErrorNetworkError, syscall.ECONNREFUSED)), errMQTTBeforeSend) {
		t.Fatal("incorrect completed typed transient classification")
	}
}

func TestNESORetryCrossScopeEntryDenied(t *testing.T) {
	h, _, j, hits := nesoRetryBoundFixture(t, "D033-national", 0)
	ctx := context.Background()
	v, c := nesoVoucher(t, "D033-region13")
	v["remote_id"] = c.SourceID
	v["device_number"] = deviceNumber(c, c.SourceID)
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "cross-scope", DeviceConfig: v, AccessToken: "other-fixture"}); err != nil {
		t.Fatal(err)
	}
	j.bindings = append(j.bindings,
		jobBinding{id: "cross-scope", remote: c.SourceID, generation: h.bound["cross-scope"].generation},
		jobBinding{id: "fixture", remote: c.SourceID, generation: h.bound["fixture"].generation})
	attempts := 0
	h.publishOverride = func(id, token string, p map[string]any, online bool) error {
		if !online || id != "fixture" || token != "fixture-only" || p["source_id"] != "neso-gb-national" {
			t.Fatal("wrong scope or token attempted")
		}
		attempts++
		if attempts == 1 {
			return errMQTTBeforeSend
		}
		return nil
	}
	h.runJob(ctx, j)
	forceNESORetryDue(h)
	h.runJob(ctx, j)
	h.runJob(ctx, j)
	if attempts != 2 || *hits != 1 || h.bound["cross-scope"].lastSeq != 0 || !h.bound["cross-scope"].nesoRetryAt.IsZero() {
		t.Fatal("cross-scope entry sent or retried")
	}
}
