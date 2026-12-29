package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

const tempoSelectorFixture = `{"source_id":"tempo-a","tempo_contract":{"unit":"EUR/kWh TTC","valid_from":"2026-01-01T00:00:00Z","valid_until":"2027-01-01T00:00:00Z","prices":{"BLEU":{"hp":0.21,"hc":0.11},"BLANC":{"hp":0.42,"hc":0.22},"ROUGE":{"hp":0.88,"hc":0.33}}}}`

func tempoConfigFixture(t *testing.T, raw string) energyConfig {
	t.Helper()
	c, e := parseConfig(map[string]any{"energy_config": raw})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func clearTempoRate(t *testing.T) {
	t.Helper()
	processLimiter.mu.Lock()
	delete(processLimiter.groups, "calendrier-tempo")
	processLimiter.mu.Unlock()
	t.Cleanup(func() {
		processLimiter.mu.Lock()
		delete(processLimiter.groups, "calendrier-tempo")
		processLimiter.mu.Unlock()
	})
}
func TestTempoCompactContractOnly(t *testing.T) {
	c := tempoConfigFixture(t, tempoSelectorFixture)
	wire, e := json.Marshal(map[string]any{"energy_config": tempoSelectorFixture, "auth_type": "none", "auth_username": "", "auth_password": "", "auth_token": "", "auth_header_name": ""})
	if e != nil || len(wire) >= 999 || c.TempoContract == nil || c.Endpoint != tempoOrigin+"/api/today" || c.IntervalSeconds != 3600 || c.MinRequestGapSeconds != 60 || c.Auth.Type != "none" || !c.LockAuth {
		t.Fatal("invalid compact operator contract")
	}
	t.Logf("normal standard textarea voucher incl empty auth controls = %d bytes", len(wire))
	var obj map[string]any
	if json.Unmarshal([]byte(tempoSelectorFixture), &obj) != nil {
		t.Fatal("bad test fixture")
	}
	other, e := parseConfig(map[string]any{"energy_config": obj})
	if e != nil || !reflect.DeepEqual(other, c) || groupKey(other) != groupKey(c) {
		t.Fatal("normal object and textarea differ")
	}
	bad := []string{
		strings.Replace(tempoSelectorFixture, `"source_id":"tempo-a"`, `"source_id":"tempo-a","endpoint":"https://wrong.example"`, 1),
		strings.Replace(tempoSelectorFixture, `"source_id":"tempo-a"`, `"source_id":"tempo-a","interval_seconds":60`, 1),
		strings.Replace(tempoSelectorFixture, `"source_id":"tempo-a"`, `"source_id":"tempo-a","profile":"D014/DE-LU"`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":0.21,"hp":0.1`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"HP":0.21`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":0.21,"HP":0.1`, 1),
		strings.Replace(tempoSelectorFixture, `"tempo_contract"`, `"Tempo_Contract"`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21,`, "", 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":null`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":-1`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":1001`, 1),
		strings.Replace(tempoSelectorFixture, `"hp":0.21`, `"hp":"0.21"`, 1),
		strings.Replace(tempoSelectorFixture, `"EUR/kWh TTC"`, `"EUR/kWh"`, 1),
		strings.Replace(tempoSelectorFixture, `2027-01-01T00:00:00Z`, `2028-01-01T00:00:00Z`, 1),
	}
	for i, s := range bad {
		if _, e := parseConfig(map[string]any{"energy_config": s}); e == nil {
			t.Fatalf("invalid selector %d accepted", i)
		}
	}
	if _, e := parseConfig(map[string]any{"energy_config": tempoSelectorFixture, "auth_token": "no-key"}); e == nil {
		t.Fatal("unexpected token")
	}
	// Case-insensitive generic unmarshal cannot bypass the fixed selector.
	rawGeneric, _ := json.Marshal(c)
	aliased := strings.Replace(string(rawGeneric), `"tempo_contract"`, `"Tempo_Contract"`, 1)
	if _, e := parseConfig(map[string]any{"energy_config": aliased}); e == nil {
		t.Fatal("generic alias bypass")
	}
	tr := &tempoTransport{now: time.Now()}
	if _, e := fetchSeries(context.Background(), c, &http.Client{Transport: tr}, time.Now()); e == nil || tr.count() != 0 {
		t.Fatal("single-GET probe bypassed shared feed")
	}

	form, _ := newHandler(sdk.ConnectorInfo{}).FormConfig(context.Background())
	if !strings.Contains(marshal(form), "D008") {
		t.Fatal("selector not discoverable in existing form")
	}
	changed := tempoConfigFixture(t, strings.Replace(tempoSelectorFixture, `0.11`, `0.12`, 1))
	if groupKey(changed) == groupKey(c) {
		t.Fatal("contract price not isolated in group key")
	}
}

type tempoTransport struct {
	mu        sync.Mutex
	now       time.Time
	requests  []string
	responses map[string]string
	status    map[string]int
	headers   map[string]http.Header
}

func (t *tempoTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if req.URL.Scheme != "https" || req.URL.Host != "www.calendrier-tempo.fr" || req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("X-Api-Key") != "" || req.URL.User != nil {
		return nil, fmt.Errorf("unexpected source request")
	}
	loc, _ := time.LoadLocation("Europe/Paris")
	local := t.now.In(loc)
	path := req.URL.Path
	t.requests = append(t.requests, path)
	if path == "/api/history" && req.URL.RawQuery != "days=2" {
		return nil, fmt.Errorf("unexpected history query")
	}
	if path != "/api/history" && req.URL.RawQuery != "" {
		return nil, fmt.Errorf("unexpected query")
	}
	today := tempoDate(local)
	prev := tempoDate(local.AddDate(0, 0, -1))
	next := tempoDate(local.AddDate(0, 0, 1))
	payload := t.responses[path]
	if payload == "" {
		switch path {
		case "/api/history":
			payload = fmt.Sprintf(`{"status":"ok","history":[{"date":%q,"couleur_reelle":"BLEU"},{"date":%q,"couleur_reelle":"BLANC"}]}`, prev, today)
		case "/api/today":
			payload = fmt.Sprintf(`{"status":"ok","date":%q,"couleur":"BLANC","code":2,"tarif":{"hp":999,"hc":999}}`, today)
		case "/api/tomorrow":
			payload = fmt.Sprintf(`{"status":"ok","date":%q,"couleur":"ROUGE","code":3}`, next)
		default:
			return nil, fmt.Errorf("unexpected path")
		}
	}
	code := t.status[path]
	if code == 0 {
		code = 200
	}
	return &http.Response{StatusCode: code, Header: t.headers[path], Body: io.NopCloser(strings.NewReader(payload)), Request: req}, nil
}
func (t *tempoTransport) setNow(n time.Time) { t.mu.Lock(); defer t.mu.Unlock(); t.now = n }
func (t *tempoTransport) count() int         { t.mu.Lock(); defer t.mu.Unlock(); return len(t.requests) }
func (t *tempoTransport) paths() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.requests...)
}
func tempoStamp(t *testing.T, x string) time.Time {
	t.Helper()
	v, e := time.Parse(time.RFC3339, x)
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestTempoAliasNullDoesNotEnterGenericConfig(t *testing.T) {
	raw, e := os.ReadFile("provider-configs/v1/api-examples/D003-AT.voucher.json")
	if e != nil {
		t.Fatal(e)
	}
	var voucher map[string]any
	if json.Unmarshal(raw, &voucher) != nil {
		t.Fatal("wrong public form")
	}
	cfg, ok := voucher["energy_config"].(string)
	if !ok {
		t.Fatal("expected textarea")
	}
	var generic map[string]any
	if json.Unmarshal([]byte(cfg), &generic) != nil {
		t.Fatal("bad generic config")
	}
	generic["Tempo_Contract"] = nil
	voucher["energy_config"] = generic
	if _, e = parseConfig(voucher); e == nil {
		t.Fatal("alias null entered generic config")
	}
}
func TestTempoSharedReceiptCacheDSTAndNoExtraRequest(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	b := tempoConfigFixture(t, strings.ReplaceAll(strings.Replace(tempoSelectorFixture, "0.11", "0.12", 1), "tempo-a", "tempo-b"))
	now := tempoStamp(t, "2026-10-25T00:30:00Z")
	tr := &tempoTransport{now: now}
	client := &http.Client{Transport: tr}
	f := &tempoFeed{}
	data, e := f.series(context.Background(), c, client, now)
	if e != nil || len(data.Periods) != 1 || data.Periods[0].Value != .11 || data.Periods[0].End.Sub(data.Periods[0].Start) != 9*time.Hour || tr.count() != 1 {
		t.Fatalf("fall night, %v", e)
	}
	original := data.Fetched
	// Several concurrent contracts reuse the same anonymous receipt with distinct rates.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, e := f.series(context.Background(), b, client, now.Add(time.Second))
			if e != nil || d.Periods[0].Value != .12 || !d.Fetched.Equal(original) {
				t.Error("cache/rate isolation failed")
			}
		}()
	}
	wg.Wait()
	if tr.count() != 1 {
		t.Fatal("extra provider requests on cache/group sharing")
	}
	later := now.Add(time.Minute)
	tr.setNow(later)
	d, e := f.series(context.Background(), c, client, later)
	if e != nil || len(d.Periods) != 3 || tr.count() != 2 || !d.Fetched.Equal(original) {
		t.Fatal("today schedule after shared gap", e)
	}
	got, _ := d.sample(c, later)
	if got.Values["current_value"] != .11 || got.Values["next_value"] != .42 || got.Values["market_timezone"] != "Europe/Paris" || got.Values["source_timezone"] != "Europe/Paris" || got.Values["attribution"] != c.Attribution || got.Values["data_changes"] == nil {
		t.Fatal("wrong sample/provenance")
	}
	if !reflect.DeepEqual(tr.paths(), []string{"/api/history", "/api/today"}) {
		t.Fatal("early tomorrow request or wrong order")
	}
	// Same seq/idempotent reads do not fetch again.
	st := &pollState{tempo: f, client: client}
	_, seq, e := st.tempoSamplesDue(context.Background(), c, later)
	if e != nil {
		t.Fatal(e)
	}
	_, again, e := st.tempoSamplesDue(context.Background(), c, later.Add(time.Second))
	if e != nil || seq != again || tr.count() != 2 {
		t.Fatal("cache emitted extra sequence/request")
	}
}
func TestTempoSpringAndMissingPrevious(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	now := tempoStamp(t, "2026-03-29T00:30:00Z")
	tr := &tempoTransport{now: now}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	d, e := f.series(context.Background(), c, client, now)
	if e != nil || d.Periods[0].End.Sub(d.Periods[0].Start) != 7*time.Hour {
		t.Fatal("spring overnight", e)
	}
	// Fresh independent cache receives an explicit missing previous day.
	clearTempoRate(t)
	f = &tempoFeed{}
	tr = &tempoTransport{now: now, responses: map[string]string{"/api/history": `{"history":[{"date":"2026-03-28","couleur_reelle":null}]}`}}
	client = &http.Client{Transport: tr}
	if _, e = f.series(context.Background(), c, client, now); e == nil {
		t.Fatal("unknown previous day fabricated tariff")
	}
	after := now.Add(time.Minute)
	tr.setNow(after)
	d, e = f.series(context.Background(), c, client, after)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := d.sample(c, after)
	if got.Values["has_current"] != false || got.Values["next_value"] != .42 || tr.count() != 2 {
		t.Fatal("missing current must be unavailable")
	}
}
func TestTempoTomorrowAndFailureBackoff(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	now := tempoStamp(t, "2026-11-03T11:30:00Z")
	tr := &tempoTransport{now: now, responses: map[string]string{"/api/tomorrow": `{"status":"unavailable","code":0}`}}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	d, e := f.series(context.Background(), c, client, now)
	if e != nil || len(d.Periods) != 2 {
		t.Fatal(e)
	}
	after := now.Add(time.Minute)
	tr.setNow(after)
	d, e = f.series(context.Background(), c, client, after)
	if e != nil || len(d.Periods) != 2 || tr.count() != 2 {
		t.Fatal("unavailable tomorrow fabricated color")
	}
	// No repeat until next hourly receipt; old receipts cannot be silently reused.
	at := now.Add(2 * time.Minute)
	tr.setNow(at)
	_, _ = f.series(context.Background(), c, client, at)
	if tr.count() != 2 {
		t.Fatal("unavailable endpoint retried early")
	}
	// Provider HTTP 429 blocks all role traffic, even if separate contracts.
	clearTempoRate(t)
	f = &tempoFeed{}
	tr = &tempoTransport{now: now, status: map[string]int{"/api/today": 429}, headers: map[string]http.Header{"/api/today": {"Retry-After": []string{"172800"}}}}
	client = &http.Client{Transport: tr}
	if _, e = f.series(context.Background(), c, client, now); e == nil {
		t.Fatal("429 fabricated quote")
	}
	after = now.Add(2 * time.Hour)
	tr.setNow(after)
	if _, e = f.series(context.Background(), c, client, after); e == nil || tr.count() != 1 {
		t.Fatal("long shared Retry-After bypass")
	}
}
func TestTempoRelayNegativeAndContractBoundary(t *testing.T) {
	decodeDoc := func(s string) any {
		d := json.NewDecoder(strings.NewReader(s))
		d.UseNumber()
		var x any
		if d.Decode(&x) != nil {
			t.Fatal("invalid synthetic")
		}
		return x
	}
	for _, raw := range []string{
		`{"status":"ok","date":"2026-11-02","couleur":"BLANC","code":2}`,
		`{"status":"ok","date":"2026-11-03","couleur":"BLANC","code":3}`,
		`{"status":"ok","date":"2026-11-03","couleur":"BLANC","code":"2"}`,
		`{"status":"ok","date":"2026-11-03","couleur":"BLANC","code":2,"confirmed":false}`,
		`{"status":"unavailable","code":1}`,
	} {
		if _, e := relayTempoColor(decodeDoc(raw), "2026-11-03"); e == nil {
			t.Fatal("bad relay accepted")
		}
	}
	for _, raw := range []string{
		`{"history":[{"date":"2026-11-02","couleur_reelle":"BLEU"},{"date":"2026-11-02","couleur_reelle":"BLEU"}]}`,
		`{"history":[{"date":"2026-11-04","couleur_reelle":"ROUGE"}]}`,
		`{"history":[{"date":"2026-11-02","couleur_reelle":"PREDICTED"}]}`,
	} {
		if _, _, e := historyTempoColor(decodeDoc(raw), "2026-11-02", "2026-11-03"); e == nil {
			t.Fatal("bad history accepted")
		}
	}
	clearTempoRate(t)
	c := tempoConfigFixture(t, strings.Replace(tempoSelectorFixture, "2027-01-01T00:00:00Z", "2026-11-03T23:00:00Z", 1))
	now := tempoStamp(t, "2026-11-03T11:30:00Z")
	tr := &tempoTransport{now: now}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	if _, e := f.series(context.Background(), c, client, now); e == nil {
		t.Fatal("crossing contract end accepted")
	}
}
func TestTempoDiscoveryNativeFormCacheAndBinding(t *testing.T) {
	clearTempoRate(t)
	now := time.Now()
	// Valid synthetic contract around actual test date; no real service.
	a := now.AddDate(0, 0, -30).UTC().Format(time.RFC3339)
	b := now.AddDate(0, 0, 30).UTC().Format(time.RFC3339)
	raw := strings.Replace(strings.Replace(tempoSelectorFixture, "2026-01-01T00:00:00Z", a, 1), "2027-01-01T00:00:00Z", b, 1)
	c := tempoConfigFixture(t, raw)
	otherRaw := strings.NewReplacer("0.42", "0.43", "0.22", "0.23", "0.11", "0.12", "tempo-a", "tempo-b").Replace(raw)
	other := tempoConfigFixture(t, otherRaw)
	h := newHandler(sdk.ConnectorInfo{})
	sa, _ := h.stateFor(c)
	sb, _ := h.stateFor(other)
	if sa.tempo == nil || sa.tempo != sb.tempo || sa == sb {
		t.Fatal("shared public feed or separate contract state missing")
	}
	tr := &tempoTransport{now: now}
	client := &http.Client{Transport: tr}
	sa.client = client
	sb.client = client
	ctx := context.Background()
	for _, item := range []struct {
		raw, id string
		cfg     energyConfig
	}{{raw, "bound-a", c}, {otherRaw, "bound-b", other}} {
		voucher := map[string]any{"energy_config": item.raw}
		found, e := h.ListDevices(ctx, sdk.DeviceListRequest{Voucher: marshal(voucher)})
		if e != nil || len(found.List) != 1 {
			t.Fatal("actual SDK discovery handler", e)
		}
		d := found.List[0]
		if d.DeviceNumber != deviceNumber(item.cfg, item.cfg.SourceID) {
			t.Fatal("wrong source identity")
		}
		voucher["remote_id"] = item.cfg.SourceID
		voucher["device_number"] = d.DeviceNumber
		voucher["platform_device_number"] = "svc-" + item.id
		if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: item.id, DeviceConfig: voucher, AccessToken: "test-" + item.id}); e != nil {
			t.Fatal(e)
		}
	}
	if tr.count() != 1 {
		t.Fatal("discovery duplicate provider read")
	}
	seen := map[string]any{}
	seenPrices := map[string]any{}
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if !online || token != "test-"+id {
			t.Fatal("wrong binding")
		}
		seen[id] = payload["source_id"]
		seenPrices[id] = payload["current_value"]
		return nil
	}
	for _, j := range h.jobs() {
		h.runJob(ctx, j)
		h.runJob(ctx, j)
	}
	if !reflect.DeepEqual(seen, map[string]any{"bound-a": "tempo-a", "bound-b": "tempo-b"}) || tr.count() != 1 || seenPrices["bound-a"] == seenPrices["bound-b"] {
		t.Fatal("wrong bound sample or repeated provider GET")
	}
}

func TestTempoTomorrowConfirmedAndFreshness(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	// Winter CET: 10:59 local, still before conservative 11:00 source gate.
	now := tempoStamp(t, "2026-11-03T09:59:00Z")
	tr := &tempoTransport{now: now}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	d, e := f.series(context.Background(), c, client, now)
	if e != nil || len(d.Periods) != 2 || !reflect.DeepEqual(tr.paths(), []string{"/api/today"}) {
		t.Fatal("pre-reference future was queried")
	}
	after := now.Add(time.Minute)
	tr.setNow(after)
	d, e = f.series(context.Background(), c, client, after)
	if e != nil || len(d.Periods) != 4 || d.Periods[2].Value != .88 || d.Periods[3].Value != .33 || tr.count() != 2 {
		t.Fatal("confirmed tomorrow not mapped", e)
	}
	// A later failed today refresh must not replay prior current price;
	// fresh tomorrow may still be usable, never as current color.
	expired := now.Add(time.Hour)
	tr.setNow(expired)
	tr.mu.Lock()
	tr.status = map[string]int{"/api/today": 503}
	tr.mu.Unlock()
	d, e = f.series(context.Background(), c, client, expired)
	if e != nil {
		t.Fatal("independent verified tomorrow unexpectedly lost", e)
	}
	got, _ := d.sample(c, expired)
	if got.Values["has_current"] != false || got.Values["next_value"] != .88 || tr.count() != 3 {
		t.Fatal("stale or fabricated current price")
	}
	expired = expired.Add(time.Minute)
	tr.setNow(expired)
	if _, e = f.series(context.Background(), c, client, expired); e == nil || tr.count() != 3 {
		t.Fatal("expired color receipt reused or extra GET after service failure")
	}
}
func TestTempoConflictAndStrictBody(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	now := tempoStamp(t, "2026-10-25T00:30:00Z")
	tr := &tempoTransport{now: now, responses: map[string]string{"/api/today": `{"status":"ok","date":"2026-10-25","couleur":"ROUGE","code":3}`}}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	if _, e := f.series(context.Background(), c, client, now); e != nil {
		t.Fatal(e)
	}
	after := now.Add(time.Minute)
	tr.setNow(after)
	if _, e := f.series(context.Background(), c, client, after); e == nil {
		t.Fatal("contradictory historical today cross-check not rejected")
	}
	for _, payload := range []string{
		`{"status":"ok","date":"2026-11-03","couleur":"BLANC","couleur":"ROUGE","code":3}`,
		strings.Repeat(" ", 64*1024) + `{"status":"ok","date":"2026-11-03","couleur":"BLANC","code":2}`,
	} {
		clearTempoRate(t)
		now = tempoStamp(t, "2026-11-03T11:30:00Z")
		tr = &tempoTransport{now: now, responses: map[string]string{"/api/today": payload}}
		f = &tempoFeed{}
		client = &http.Client{Transport: tr}
		if _, e := f.series(context.Background(), c, client, now); e == nil {
			t.Fatal("duplicate/oversized source envelope accepted")
		}
		after = now.Add(time.Minute)
		tr.setNow(after)
		if _, e := f.series(context.Background(), c, client, after); e == nil || tr.count() != 1 {
			t.Fatal("malformed envelope fetched again within shared pause")
		}
	}
}

func TestTempoMidnightReusesFreshPriorReceiptAndExpiredNoGET(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	now := tempoStamp(t, "2026-11-03T22:30:00Z") // France 23:30
	tr := &tempoTransport{now: now}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	d, e := f.series(context.Background(), c, client, now)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := d.sample(c, now)
	if got.Values["current_value"] != .22 || tr.count() != 1 {
		t.Fatal("late civil day wrong")
	}
	after := tempoStamp(t, "2026-11-03T23:00:00Z") // France 00:00 next day
	tr.setNow(after)
	d, e = f.series(context.Background(), c, client, after)
	if e != nil {
		t.Fatal(e)
	}
	got, _ = d.sample(c, after)
	if got.Values["current_value"] != .22 || !reflect.DeepEqual(tr.paths(), []string{"/api/today", "/api/today"}) {
		t.Fatal("unnecessary history GET or previous day rate missing")
	}
	// Expired contracts and canceled callers do not initiate provider GET.
	expired := tempoStamp(t, "2027-01-01T00:00:00Z")
	if _, e = f.series(context.Background(), c, client, expired); e == nil || tr.count() != 2 {
		t.Fatal("expired contract fetched")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = f.series(ctx, c, client, after); e == nil || tr.count() != 2 {
		t.Fatal("canceled contract fetched")
	}
}

// Private synthetic fixture uses the exact documented hostname + ordinary TLS
// certificate verification, with an ephemeral test-only CA and loopback dial.
// Production's fixed URL and normal guarded makeHTTPClient are not rewritten.
func TestTempoPrivateNormalTLSFixture(t *testing.T) {
	clearTempoRate(t)
	c := tempoConfigFixture(t, tempoSelectorFixture)
	wall := time.Now()
	caPub, caKey, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Tempo private synthetic CA"}, NotBefore: wall.Add(-time.Hour), NotAfter: wall.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	caDER, e := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, caPub, caKey)
	if e != nil {
		t.Fatal(e)
	}
	ca, e := x509.ParseCertificate(caDER)
	if e != nil {
		t.Fatal(e)
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	leafTemplate := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "www.calendrier-tempo.fr"}, DNSNames: []string{"www.calendrier-tempo.fr"}, NotBefore: wall.Add(-time.Hour), NotAfter: wall.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leaf, e := x509.CreateCertificate(rand.Reader, leafTemplate, ca, pub, caKey)
	if e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	requests := 0
	fixture := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		if r.Host != "www.calendrier-tempo.fr" || r.URL.Path != "/api/today" || r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		fmt.Fprint(w, `{"status":"ok","date":"2026-11-03","couleur":"BLANC","code":2,"tarif":{"hp":999,"hc":999}}`)
	}))
	fixture.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	fixture.StartTLS()
	defer fixture.Close()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	dial := func(ctx context.Context, network, target string) (net.Conn, error) {
		if target != "www.calendrier-tempo.fr:443" {
			return nil, fmt.Errorf("unexpected fixture target")
		}
		return (&net.Dialer{}).DialContext(ctx, network, fixture.Listener.Addr().String())
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DialContext: dial}
	defer tr.CloseIdleConnections()
	now := tempoStamp(t, "2026-11-03T11:30:00Z")
	f := &tempoFeed{}
	d, e := f.series(context.Background(), c, &http.Client{Transport: tr}, now)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := d.sample(c, now)
	if got.Values["current_value"] != .42 {
		t.Fatal("incorrect user rate from TLS fixture")
	}
	mu.Lock()
	count := requests
	mu.Unlock()
	if count != 1 {
		t.Fatal("unexpected fixture requests")
	}
	// Independent untrusted standard TLS client must reject test-only CA.
	clearTempoRate(t)
	untrusted := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}, DialContext: dial}
	defer untrusted.CloseIdleConnections()
	if _, e = (&tempoFeed{}).series(context.Background(), c, &http.Client{Transport: untrusted}, now); e == nil {
		t.Fatal("private CA unexpectedly trusted")
	}
	mu.Lock()
	count = requests
	mu.Unlock()
	if count != 1 {
		t.Fatal("untrusted client delivered fixture request")
	}
}

func TestTempoStockFixtureIdentityContract(t *testing.T) {
	for _, x := range []struct{ id, number string }{{"ci-tempo-a", "energy-cf58d4604f015e55cd593486"}, {"ci-tempo-b", "energy-c483cd1cb30f5ae914710d24"}} {
		c := tempoConfigFixture(t, strings.Replace(tempoSelectorFixture, "tempo-a", x.id, 1))
		if deviceNumber(c, c.SourceID) != x.number {
			t.Fatal("stock fixture identity drift")
		}
	}
}
