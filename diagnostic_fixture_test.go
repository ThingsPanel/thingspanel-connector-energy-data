package main

import (
	"context"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type diagTransport func(*http.Request) (*http.Response, error)

func (f diagTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDiagnosticD006ActualFixtureRedaction(t *testing.T) {
	ctx := context.Background()
	resetProcessRates()
	defer resetProcessRates()
	bytes, e := os.ReadFile("provider-configs/review/D006-brightsky-berlin.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var voucher map[string]any
	if e = json.Unmarshal(bytes, &voucher); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(voucher)
	if e != nil || c.IntervalSeconds != 3600 {
		t.Fatal("exact profile", e)
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	path, e := exec.LookPath("mosquitto")
	if e != nil {
		t.Skip("local mosquitto missing")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mosquitto.conf")
	acl := filepath.Join(dir, "acl")
	if e = os.WriteFile(cfg, []byte(fmt.Sprintf("listener %d 127.0.0.1\nallow_anonymous true\npersistence false\nacl_file %s\nlog_type all\n", port, acl)), 0600); e != nil {
		t.Fatal(e)
	}
	start := func(allow bool) (func(), mqtt.Client, chan string) {
		rules := "user synthetic-token\ntopic write devices/status/+\n"
		if allow {
			rules += "topic write devices/telemetry\n"
		}
		rules += "user diagnostic-reader\ntopic read devices/#\n"
		if e = os.WriteFile(acl, []byte(rules), 0600); e != nil {
			t.Fatal(e)
		}
		bc, cancel := context.WithCancel(ctx)
		cmd := exec.CommandContext(bc, path, "-c", cfg)
		if e = cmd.Start(); e != nil {
			cancel()
			t.Fatal(e)
		}
		cleanup := func() { cancel(); _ = cmd.Wait() }
		deadline := time.Now().Add(5 * time.Second)
		for {
			conn, x := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if x == nil {
				conn.Close()
				break
			}
			if time.Now().After(deadline) {
				cleanup()
				t.Fatal("broker not ready")
			}
			time.Sleep(25 * time.Millisecond)
		}
		rcv := make(chan string, 10)
		sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + addr).SetClientID("diag-reader").SetUsername("diagnostic-reader").SetAutoReconnect(false))
		tok := sub.Connect()
		if !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
			cleanup()
			t.Fatal("reader connect")
		}
		st := sub.Subscribe("devices/#", 1, func(_ mqtt.Client, m mqtt.Message) { rcv <- m.Topic() + " " + string(m.Payload()) })
		if !st.WaitTimeout(3*time.Second) || st.Error() != nil {
			cleanup()
			t.Fatal("reader subscribe")
		}
		return func() { sub.Disconnect(100); cleanup() }, sub, rcv
	}
	stop, _, received := start(false)
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	h := newHandler(sdk.ConnectorInfo{MQTTBroker: "tcp://" + addr})
	h.diagnostic = &stageDiagnostic{origin: time.Now(), events: make(chan diagEvent, 512), seen: map[string]map[diagKey]map[string]bool{}}
	defer h.clearBindings()
	st, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	st.client = &http.Client{Transport: diagTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		loc, _ := time.LoadLocation("Europe/Berlin")
		now := time.Now().In(loc)
		start := now.Truncate(time.Hour)
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Host != "api.brightsky.dev" || r.URL.Path != "/weather" || q.Get("date") != now.Format("2006-01-02") || q.Get("last_date") != now.AddDate(0, 0, 2).Format("2006-01-02") || len(q) != 7 || r.Header.Get("Authorization") != "" {
			t.Fatal("wrong exact fixture route")
		}
		rows := []map[string]any{{"timestamp": start.Format(time.RFC3339), "source_id": 2, "temperature": 99}, {"timestamp": start.Format(time.RFC3339), "source_id": 1, "temperature": 0}, {"timestamp": start.Add(time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": -2.5}, {"timestamp": start.Add(2 * time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": nil}, {"timestamp": start.Add(3 * time.Hour).In(loc).Format(time.RFC3339), "source_id": 1, "temperature": 4}}
		body, _ := json.Marshal(map[string]any{"weather": rows, "sources": []map[string]any{{"id": 1, "observation_type": "forecast", "distance": 10}, {"id": 2, "observation_type": "current", "distance": 10}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body))), Header: make(http.Header)}, nil
	})}
	disco, e := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: string(bytes), Page: 1, PageSize: 10})
	if e != nil || len(disco.List) != 1 {
		t.Fatal("discovery", e)
	}
	voucher["remote_id"] = c.SourceID
	bind := func(id string) {
		if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: id, AccessToken: "synthetic-token", DeviceConfig: voucher}); e != nil {
			t.Fatal(e)
		}
	}
	bind("d006-before-scope")
	h.runJob(ctx, h.jobs()[0])
	b := h.bound["d006-before-scope"]
	if b.lastSeq == 0 || calls != 1 {
		t.Fatal("expected completed send bundle")
	}
	select {
	case msg := <-received:
		if msg != "devices/status/d006-before-scope 1" {
			t.Fatal("unexpected initial delivery")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected accepted status")
	}
	select {
	case <-received:
		t.Fatal("denied telemetry unexpectedly delivered")
	case <-time.After(300 * time.Millisecond):
	}
	t.Log("MQTT 3.1.1 QoS1 denied telemetry silently ACKed while status reached subscriber; exact production code advanced lastSeq")
	// Simulate real scope restart with authorized telemetry. No alternate auth or forced upstream fetch.
	stop()
	stop = nil
	stop, _, received = start(true)
	h.runJob(ctx, h.jobs()[0])
	select {
	case <-received:
		t.Fatal("old cached sequence unexpectedly retransmitted")
	case <-time.After(300 * time.Millisecond):
	}
	if calls != 1 || time.Until(st.next) < 3500*time.Second {
		t.Fatal("source interval changed")
	}
	t.Log("later authorized broker restart: same original binding no telemetry or status, cached original source not re-read")
	// Negative-control contrast: fresh local binding with same exact authorized profile and ordinary observer.
	bind("d006-after-scope")
	h.runJob(ctx, h.jobs()[0])
	got := map[string]bool{}
	for len(got) < 2 {
		select {
		case msg := <-received:
			if strings.HasPrefix(msg, "devices/telemetry ") && strings.Contains(msg, "\"current_value\":0") && strings.Contains(msg, "\"next_value\":-2.5") && strings.Contains(msg, "\"gap_count\":1") {
				got["telemetry"] = true
			} else if msg == "devices/status/d006-after-scope 1" {
				got["status"] = true
			} else {
				t.Fatal("unexpected message")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("positive control missing")
		}
	}
	if calls != 1 {
		t.Fatal("unexpected extra source request")
	}
	t.Log("fresh authorized control binding received actual exact D006 payload and online; one synthetic source read total")
	stages := map[string]bool{}
	for len(h.diagnostic.events) > 0 {
		v := <-h.diagnostic.events
		if v.alias != "brightsky" || !diagStages[v.stage] || v.seconds < 0 || v.attempt > 6 {
			t.Fatal("nonfixed observer fields")
		}
		stages[v.stage] = true
	}
	for _, stage := range []string{"discovery-valid", "binding-applied", "sample-valid", "connect-attempt", "connect-ok", "telemetry-attempt", "telemetry-token-ok", "status-token-ok", "delivery-marked"} {
		if !stages[stage] {
			t.Fatal("missing actual fixture stage", stage)
		}
	}
	t.Log("actual diagnostic stage stream contains only fixed alias/enum/bounded numeric fields; token success not treated as receive proof")
}
