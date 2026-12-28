package main

import (
	"encoding/json"
	"io"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestDiagnosticDisabledAndBounded(t *testing.T) {
	origin := strconv.FormatInt(time.Now().Unix(), 10)
	for _, args := range [][]string{{"", "energy-data-lab-1", "172.31.219.240/32", origin}, {"1", "production", "172.31.219.240/32", origin}, {"1", "energy-data-lab-1", "0.0.0.0/0", origin}, {"1", "energy-data-lab-1", "172.31.219.240/32", "0"}} {
		if d := newLabDiagnostic(args[0], args[1], args[2], args[3], io.Discard); d != nil {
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
