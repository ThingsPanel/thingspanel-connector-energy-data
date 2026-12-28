package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticDisabledAndBounded(t *testing.T) {
	origin := strconv.FormatInt(time.Now().Unix(), 10)
	for _, args := range [][]string{{"", "energy-data-lab-1", "172.31.219.240/32", origin}, {"1", "production", "172.31.219.240/32", origin}, {"1", "energy-data-lab-1", "0.0.0.0/0", origin}, {"1", "energy-data-lab-1", "172.31.219.240/32", "0"}} {
		if d := newLabDiagnostic(args[0], args[1], args[2], args[3]); d != nil {
			t.Fatal("observer enabled outside isolated opt-in")
		}
	}
	b, e := os.ReadFile("provider-configs/review/D006-brightsky-berlin.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var v map[string]any
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(v)
	if e != nil {
		t.Fatal(e)
	}
	if diagnosticAlias(c) != "brightsky" {
		t.Fatal("exact profile alias not matched")
	}
	d := &stageDiagnostic{origin: time.Now(), events: make(chan diagEvent, 512), seen: map[string]map[diagKey]map[string]bool{}}
	secret := c
	secret.Endpoint += "&token=synthetic-secret"
	d.record(secret, 1, 1, 1, "sample-valid")
	for i := uint64(1); i <= 20; i++ {
		d.record(c, 1, i, 1, "sample-valid")
		d.record(c, 1, i, 1, "sample-valid")
		d.record(c, 1, i, 1, "synthetic-secret")
	}
	if len(d.events) != diagBudget || len(d.seen["brightsky"]) != diagBudget {
		t.Fatal("observer cap/dedup")
	}
	for len(d.events) > 0 {
		event := <-d.events
		if event.alias != "brightsky" || event.stage != "sample-valid" || event.key.seq > diagBudget {
			t.Fatal("bad bounded output")
		}
	}
	// Queue fullness cannot block telemetry thread.
	blocked := &stageDiagnostic{origin: time.Now(), events: make(chan diagEvent), seen: map[string]map[diagKey]map[string]bool{}}
	blocked.record(c, 1, 1, 0, "sample-valid")
	if len(blocked.seen["brightsky"]) != 1 {
		t.Fatal("nonblocking observer")
	}
	var absent *stageDiagnostic
	absent.record(c, 1, 1, 0, "sample-valid")
}

func TestDiagnosticPrivateLoopbackSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var disabled *stageDiagnostic
	disabled.startLocalObserverWith(ctx, func(string, string) (net.Listener, error) {
		t.Fatal("disabled observer attempted listener")
		return nil, nil
	})
	d := newLabDiagnostic("1", "energy-data-lab-1", "172.31.219.240/32", strconv.FormatInt(time.Now().Unix(), 10))
	if d == nil {
		t.Fatal("valid fixture didn't enable")
	}
	var addr string
	d.startLocalObserverWith(ctx, func(network, requested string) (net.Listener, error) {
		if network != "tcp4" || requested != "127.0.0.1:18082" {
			t.Fatal("observer tried nonprivate listener")
		}
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e == nil {
			addr = l.Addr().String()
		}
		return l, e
	})
	if addr == "" {
		t.Fatal("fixture test listener absent")
	}
	raw, e := os.ReadFile("provider-configs/review/D006-brightsky-berlin.candidate.json")
	if e != nil {
		t.Fatal(e)
	}
	var v map[string]any
	if e = json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	cfg, e := parseConfig(v)
	if e != nil {
		t.Fatal(e)
	}
	secret := cfg
	secret.Endpoint += "&token=synthetic-secret"
	d.record(secret, 1, 1, 1, "sample-valid")
	d.record(cfg, 1, 1, 1, "synthetic-secret")
	d.record(cfg, 1, 1, 1, "telemetry-token-ok")
	httpClient := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer httpClient.CloseIdleConnections()
	request := func(method, path string) (int, string) {
		r, e := http.NewRequest(method, "http://"+addr+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		resp, e := httpClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		body, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Fatal(e)
		}
		return resp.StatusCode, string(body)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		status, body := request("GET", "/p014-observer")
		if status != 200 {
			t.Fatal("observer status", status)
		}
		if strings.Contains(body, "secret") {
			t.Fatal("observer leaked unsafe data")
		}
		if body != "" {
			if body != "P014OBS brightsky telemetry-token-ok 1 1 0 1\n" && body != "P014OBS brightsky telemetry-token-ok 1 1 1 1\n" {
				t.Fatal("non-fixed snapshot", body)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no snapshot emitted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, bad := range []struct{ method, path string }{{"POST", "/p014-observer"}, {"GET", "/p014-observer?secret=bad"}, {"GET", "/other"}} {
		status, body := request(bad.method, bad.path)
		if status != 404 || strings.Contains(body, "secret") || strings.Contains(body, "P014OBS") {
			t.Fatal("non-allowlisted route accepted")
		}
	}
}
