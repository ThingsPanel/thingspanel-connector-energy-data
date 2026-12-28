package main

// Observation-only, lab opt-in. No raw provider/identity/error material enters
// the evidence stream. The bounded nonblocking queue cannot delay telemetry.
import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const diagPrefix = "P014OBS"
const diagBudget = 8

var diagStages = map[string]bool{
	"binding-applied": true, "binding-removed": true, "binding-rejected": true, "discovery-valid": true, "discovery-invalid": true,
	"sample-valid": true, "sample-invalid": true, "sample-expired": true,
	"connect-attempt": true, "connect-ok": true, "connect-timeout": true, "connect-dial-error": true, "connect-error": true, "connect-reused": true,
	"telemetry-attempt": true, "telemetry-token-ok": true, "telemetry-token-timeout": true, "telemetry-token-error": true,
	"status-attempt": true, "status-token-ok": true, "status-token-timeout": true, "status-token-error": true,
	"delivery-marked": true, "retry-expired": true,
}

type diagKey struct{ gen, seq uint64 }
type diagEvent struct {
	alias, stage     string
	key              diagKey
	seconds, attempt int
}
type stageDiagnostic struct {
	origin     time.Time
	events     chan diagEvent
	seen       map[string]map[diagKey]map[string]bool
	snapshotMu sync.Mutex
	retained   []diagEvent
}

// Only the original isolated fixture runtime identity, exact egress /32 and
// explicit opt-in can start this observer. Ordinary config keeps a nil observer.
func newLabDiagnostic(enabled, instance, cidr, rawOrigin string) *stageDiagnostic {
	if enabled != "1" || instance != "energy-data-lab-1" || cidr != "172.31.219.240/32" {
		return nil
	}
	epoch, e := strconv.ParseInt(rawOrigin, 10, 64)
	now := time.Now()
	origin := time.Unix(epoch, 0)
	if e != nil || origin.After(now) || now.Sub(origin) > time.Hour {
		return nil
	}
	d := &stageDiagnostic{origin: origin, events: make(chan diagEvent, 3*diagBudget*len(diagStages)), seen: map[string]map[diagKey]map[string]bool{}}
	go func() {
		for v := range d.events {
			d.snapshotMu.Lock()
			if len(d.retained) < cap(d.events) {
				d.retained = append(d.retained, v)
			}
			d.snapshotMu.Unlock()
		}
	}()
	return d
}

// Fixed aliases, never supplied by a provider. Exact profile identity and
// endpoint match prevent public/private operator data being emitted as aliases.
func diagnosticAlias(c energyConfig) string {
	switch {
	case c.ProviderID == "dwd-brightsky" && c.SourceID == "dwd-berlin-alex-public" && c.IntervalSeconds == 3600 && c.Endpoint == "https://api.brightsky.dev/weather?lat=52.52&lon=13.4&max_dist=15000&tz=Europe%2FBerlin&units=dwd":
		return "brightsky"
	case c.ProviderID == "fixture-only" && c.SourceID == "ci-tariff" && c.IntervalSeconds == 60 && c.Endpoint == "https://172.31.219.240:18443/api/tariff":
		return "tariff"
	case c.ProviderID == "neso" && c.SourceID == "neso-region-13" && c.IntervalSeconds == 600 && c.Endpoint == "https://api.carbonintensity.org.uk/regional/intensity/__from_utc__/fw48h/regionid/13":
		return "neso-region"
	}
	return ""
}

// Caller already holds h.mu. Never add a stage/key past the fixed bound or
// wait for the output consumer. A token-ok stage is not end-to-end ingestion.
func (d *stageDiagnostic) record(c energyConfig, gen, seq uint64, attempt int, stage string) {
	if d == nil || !diagStages[stage] || gen > 1000000 || seq > 1000000 || attempt < 0 || attempt > 6 {
		return
	}
	alias := diagnosticAlias(c)
	if alias == "" {
		return
	}
	seconds := int(time.Since(d.origin) / time.Second)
	if seconds < 0 || seconds > 3600 {
		return
	}
	key := diagKey{gen, seq}
	keys := d.seen[alias]
	if keys == nil {
		keys = map[diagKey]map[string]bool{}
		d.seen[alias] = keys
	}
	stages := keys[key]
	if stages == nil {
		if len(keys) >= diagBudget {
			return
		}
		stages = map[string]bool{}
		keys[key] = stages
	}
	if stages[stage] {
		return
	}
	stages[stage] = true
	select {
	case d.events <- diagEvent{alias, stage, key, seconds, attempt}:
	default:
	}
}

func (h *handler) observe(b *binding, seq uint64, stage string) {
	if h.diagnostic != nil {
		h.diagnostic.record(b.config, b.generation, seq, b.retryAttempts, stage)
	}
}
func diagnosticConnectOutcome(done bool, err error) string {
	if !done {
		return "connect-timeout"
	}
	if err == nil {
		return "connect-ok"
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return "connect-dial-error"
	}
	return "connect-error"
}

// The signed stock Agent deliberately disables container log collection.
// Expose only the bounded synthetic-stage snapshot inside this opt-in fixture
// container's own loopback namespace; no published port, external route,
// credentials, provider payload, or lifecycle/command operation.
func (d *stageDiagnostic) diagnosticHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != "/p014-observer" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	d.snapshotMu.Lock()
	snapshot := append([]diagEvent(nil), d.retained...)
	d.snapshotMu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	for _, v := range snapshot {
		fmt.Fprintf(w, "%s %s %s %d %d %d %d\n", diagPrefix, v.alias, v.stage, v.key.gen, v.key.seq, v.seconds, v.attempt)
	}
}

func (d *stageDiagnostic) startLocalObserver(ctx context.Context) {
	d.startLocalObserverWith(ctx, net.Listen)
}
func (d *stageDiagnostic) startLocalObserverWith(ctx context.Context, listen func(string, string) (net.Listener, error)) {
	if d == nil {
		return
	}
	l, err := listen("tcp4", "127.0.0.1:18082")
	if err != nil {
		return
	} // collector separately reports unavailable; no fallback
	server := &http.Server{Handler: http.HandlerFunc(d.diagnosticHandler), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 4096}
	go func() { _ = server.Serve(l) }()
	go func() { <-ctx.Done(); _ = server.Close() }()
}
