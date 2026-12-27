package main

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func base(endpoint string) energyConfig {
	return energyConfig{SourceID: "site-a-tariff", ProviderID: "local-fixture", Endpoint: endpoint, Auth: authConfig{Type: "none"}, IntervalSeconds: 300, TimeoutSeconds: 2, Timezone: "Europe/Berlin", TimestampMode: "rfc3339", Metric: "price", SeriesType: "scheduled", InputUnit: "EUR/MWh", RecordsPath: "/periods", StartPath: "/from", EndPath: "/to", ValuePath: "/price", UnitPath: "/unit", UnitValue: "EUR/MWh", SuccessPath: "/status", SuccessValue: "ok"}
}
func docAt(now time.Time) string {
	from := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	end := now.Add(time.Hour).UTC().Format(time.RFC3339)
	next := now.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	return fmt.Sprintf(`{"status":"ok","periods":[{"from":%q,"to":%q,"price":0,"unit":"EUR/MWh"},{"from":%q,"to":%q,"price":-50,"unit":"EUR/MWh"}]}`, from, end, end, next)
}
func serveJSON(doc string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		_, _ = w.Write([]byte(doc))
	}))
}
func mustConfig(t *testing.T, c energyConfig) energyConfig {
	t.Helper()
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	return c
}
func cfgVoucher(c energyConfig) map[string]any {
	return map[string]any{"energy_config": c, "remote_id": c.SourceID}
}
func decode(t *testing.T, s string) any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var a any
	if e := d.Decode(&a); e != nil {
		t.Fatal(e)
	}
	return a
}
func ts(s string) time.Time {
	v, e := time.Parse(time.RFC3339, s)
	if e != nil {
		panic(e)
	}
	return v
}
func TestIntervalNormalizationUTCAndNegativeZero(t *testing.T) {
	now := ts("2026-12-27T14:00:00Z")
	c := mustConfig(t, base("http://127.0.0.1:9999"))
	d, e := normalize(c, decode(t, `{"status":"ok","periods":[{"from":"2026-12-27T16:00:00+01:00","to":"2026-12-27T17:00:00+01:00","price":-50,"unit":"EUR/MWh"},{"from":"2026-12-27T14:00:00+01:00","to":"2026-12-27T15:00:00+01:00","price":200,"unit":"EUR/MWh"},{"from":"2026-12-27T15:00:00+01:00","to":"2026-12-27T16:00:00+01:00","price":0,"unit":"EUR/MWh"}]}`), now)
	if e != nil {
		t.Fatal(e)
	}
	if d.Unit != "EUR/kWh" || d.Gaps != 0 || !d.Periods[0].Start.Equal(now.Add(-time.Hour)) {
		t.Fatalf("incorrect normalized period: %+v", d)
	}
	at, _ := d.sample(c, now)
	if at.Values["current_value"] != 0.0 || at.Values["next_value"] != -0.05 || at.Values["has_current"] != true {
		t.Fatalf("wrong current/next %v", at.Values)
	}
	at, _ = d.sample(c, now.Add(time.Hour))
	if at.Values["current_value"] != -0.05 || at.Values["has_next"] != false {
		t.Fatal("half-open boundary failed")
	}
	at, _ = d.sample(c, now.Add(2*time.Hour))
	if at.Values["has_current"] != false || at.Values["current_value"] != nil {
		t.Fatal("expired value reused")
	}
	if !strings.Contains(at.Values["series_json"].(string), "2026-12-27T13:00:00Z") {
		t.Fatal("not UTC serialization")
	}
}
func TestDSTLocalTimestamps(t *testing.T) {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"2026-03-29T02:30:00", "2026-10-25T02:30:00"} {
		if _, e := timeValue(s, "local", loc); e == nil {
			t.Fatalf("DST gap/fold accepted: %s", s)
		}
	}
	v, e := timeValue("2026-10-25T03:30:00", "local", loc)
	if e != nil || !v.Equal(ts("2026-10-25T02:30:00Z")) {
		t.Fatalf("wrong local winter offset %v %v", v, e)
	}
	for _, s := range []string{"2026-10-25T02:30:00+02:00", "2026-10-25T02:30:00+01:00"} {
		if _, e := timeValue(s, "rfc3339", loc); e != nil {
			t.Fatal(e)
		}
	}
	for _, m := range []string{"unix", "unix_ms"} {
		raw := any(json.Number("1798380000"))
		if m == "unix_ms" {
			raw = json.Number("1798380000000")
		}
		if got, e := timeValue(raw, m, loc); e != nil || got.Unix() != 1798380000 {
			t.Fatal(m, got, e)
		}
	}
}
func TestInvalidIntervalsFailClosed(t *testing.T) {
	now := ts("2026-12-27T14:00:00Z")
	c := mustConfig(t, base("http://127.0.0.1:9999"))
	good := `{"from":"2026-12-27T13:00:00Z","to":"2026-12-27T14:00:00Z","price":0,"unit":"EUR/MWh"}`
	invalid := []string{good + "," + good, `{"from":"2026-12-27T14:00:00Z","to":"2026-12-27T14:00:00Z","price":1,"unit":"EUR/MWh"}`, strings.Replace(good, `"price":0`, `"price":null`, 1), strings.Replace(good, `"price":0`, `"price":"NaN"`, 1), strings.Replace(good, `"price":0`, `"price":1e400`, 1), strings.Replace(good, "EUR/MWh", "USD/MWh", 1), strings.Replace(good, `"from":`, `"other":`, 1), strings.Replace(good, `"to":`, `"other":`, 1)}
	for _, p := range invalid {
		if _, e := normalize(c, decode(t, `{"status":"ok","periods":[`+p+`]}`), now); e == nil {
			t.Fatalf("invalid interval accepted %s", p)
		}
	}
	if _, e := normalize(c, decode(t, `{"status":"fail","periods":[`+good+`]}`), now); e == nil {
		t.Fatal("application error accepted")
	}
	if _, e := normalize(c, decode(t, `{"status":"ok","periods":[]}`), now); e == nil {
		t.Fatal("empty series accepted")
	}
	gap := strings.ReplaceAll(strings.ReplaceAll(good, "13:00:00", "15:00:00"), "14:00:00", "16:00:00")
	d, e := normalize(c, decode(t, `{"status":"ok","periods":[`+good+","+gap+`]}`), now)
	if e != nil || d.Gaps != 1 {
		t.Fatal("gap lost", e)
	}
	x, _ := d.sample(c, now)
	if x.Values["has_current"] != false || x.Values["has_next"] != true {
		t.Fatal("gap incorrectly interpolated")
	}
	c.SeriesType = "actual"
	if _, e := normalize(c, decode(t, `{"status":"ok","periods":[`+gap+`]}`), now); e == nil {
		t.Fatal("future actual record accepted")
	}
}
func TestMetricUnitsAndTimeModes(t *testing.T) {
	for _, tc := range []struct {
		metric, in, unit string
		scale, offset    float64
	}{
		{"price", "EUR/MWh", "EUR/kWh", .001, 0}, {"price", "GBP/kWh", "GBP/kWh", 1, 0}, {"price", "USD/Wh", "USD/kWh", 1000, 0}, {"carbon_intensity", "kgCO2e/kWh", "gCO2e/kWh", 1000, 0}, {"carbon_intensity", "kgCO2/kWh", "gCO2/kWh", 1000, 0}, {"power", "kW", "W", 1000, 0}, {"energy", "Wh", "kWh", .001, 0}, {"temperature", "F", "C", 5.0 / 9, -32 * 5.0 / 9}, {"irradiance", "kW/m2", "W/m2", 1000, 0}} {
		u, s, o, e := unitConversion(tc.metric, tc.in)
		if e != nil || u != tc.unit || s != tc.scale || o != tc.offset {
			t.Fatalf("failed %v %s %v %v %v", tc, u, s, o, e)
		}
	}
	for _, pair := range [][2]string{{"carbon_intensity", "kWh"}, {"price", "cent/kWh"}, {"price", "EUR/USD"}, {"temperature", "m/s"}} {
		if _, _, _, e := unitConversion(pair[0], pair[1]); e == nil {
			t.Fatal("unsupported conversion", pair)
		}
	}
	c := base("http://127.0.0.1:9999")
	c.Metric = "power"
	c.InputUnit = "kW"
	c.UnitValue = "kW"
	c.SeriesType = "forecast"
	c.TimestampMode = "unix_ms"
	c.EndPath = ""
	c.DurationSeconds = 900
	c = mustConfig(t, c)
	now := ts("2026-12-27T14:00:00Z")
	d, e := normalize(c, decode(t, `{"status":"ok","periods":[{"from":`+strconv.FormatInt(now.UnixMilli(), 10)+`,"price":2.5,"unit":"kW"}]}`), now)
	if e != nil || d.Periods[0].Value != 2500 || d.Periods[0].End.Sub(d.Periods[0].Start) != 15*time.Minute {
		t.Fatal(d, e)
	}
}
func TestCacheRolloverCredentialIsolationAndRetry(t *testing.T) {
	now := time.Now()
	var requests atomic.Int32
	var fail atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if fail.Load() {
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(429)
			return
		}
		if r.Header.Get("Authorization") != "Bearer key-a" && r.Header.Get("Authorization") != "Bearer key-b" {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, docAt(now))
	}))
	defer s.Close()
	a := base(s.URL)
	a.Auth.Type = "bearer"
	va := cfgVoucher(a)
	va["auth_token"] = "key-a"
	a, e := parseConfig(va)
	if e != nil {
		t.Fatal(e)
	}
	vb := cfgVoucher(base(s.URL))
	vb["auth_type"] = "bearer"
	vb["auth_token"] = "key-b"
	b, e := parseConfig(vb)
	if e != nil {
		t.Fatal(e)
	}
	h := newHandler(sdk.ConnectorInfo{})
	as, _ := h.stateFor(a)
	bs, _ := h.stateFor(b)
	if as == bs || groupKey(a) == groupKey(b) {
		t.Fatal("credential isolation failed")
	}
	x, seq, e := as.samplesDue(context.Background(), a)
	if e != nil || seq != 1 || len(x) != 1 || x[0].Values["current_value"] != 0.0 {
		t.Fatal(x, seq, e)
	}
	_, seq, e = as.samplesDue(context.Background(), a)
	if e != nil || seq != 1 || requests.Load() != 1 {
		t.Fatal("cache did not avoid duplicate HTTP fetch")
	}
	// Simulate current interval boundary using cached actual state, without sleeping
	as.mu.Lock()
	as.selection = "stale-previous"
	as.mu.Unlock()
	_, seq, e = as.samplesDue(context.Background(), a)
	if e != nil || seq != 2 || requests.Load() != 1 {
		t.Fatal("selection boundary failed")
	}
	if _, _, e = bs.samplesDue(context.Background(), b); e != nil || requests.Load() != 2 {
		t.Fatal("credential-specific fetch missing")
	}
	fail.Store(true)
	as.mu.Lock()
	as.next = time.Time{}
	as.mu.Unlock()
	x, _, e = as.samplesDue(context.Background(), a)
	if e == nil || len(x) != 0 {
		t.Fatal("stale values reused after rate limit")
	}
	_, _, e = as.samplesDue(context.Background(), a)
	if e == nil || requests.Load() != 3 || time.Until(as.next) < 9*time.Minute {
		t.Fatal("retry-after ignored")
	}
}
func TestSSRFRedirectAndSecretValidation(t *testing.T) {
	for _, endpoint := range []string{"http://169.254.169.254/latest", "http://example.com", "https://user:secret@host.invalid", "https://host.invalid?api-key=x", "https://host.invalid#secret"} {
		c := base(endpoint)
		if e := c.validate(); e == nil {
			t.Fatalf("unsafe endpoint accepted %s", endpoint)
		}
	}
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer source.Close()
	c := base(source.URL)
	c.Auth.Type = "bearer"
	v := cfgVoucher(c)
	v["auth_token"] = "test-secret"
	c, e := parseConfig(v)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c), time.Now()); e == nil || leaked.Load() {
		t.Fatal("credential redirect followed")
	}
	nets, _ := parseAllowCIDRs("192.0.2.1/32")
	if _, e = fetchSeries(context.Background(), c, makeHTTPClient(c, nets...), time.Now()); e == nil {
		t.Fatal("blocked CIDR allowed")
	}
	c.Auth.Token = "bad"
	if _, e = parseConfig(cfgVoucher(c)); e == nil {
		t.Fatal("nested credential accepted")
	}
	if _, e = parseAllowCIDRs("0.0.0.0/0"); e == nil {
		t.Fatal("universal CIDR accepted")
	}
}
func TestSDKFormDiscoveryReadOnly(t *testing.T) {
	upstream := serveJSON(docAt(time.Now()))
	defer upstream.Close()
	h := newHandler(sdk.ConnectorInfo{})
	c := base(upstream.URL)
	server := httptest.NewServer(sdk.NewServer(sdk.ConnectorInfo{ServiceIdentifier: "energy-data", InstanceID: "test"}, h))
	defer server.Close()
	get := func(p string) string {
		resp, e := http.Get(server.URL + p)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var a any
		if e = json.NewDecoder(resp.Body).Decode(&a); e != nil {
			t.Fatal(e)
		}
		return marshal(a)
	}
	if !strings.Contains(get("/health"), `"status":"ok"`) || !strings.Contains(get("/api/v1/form/config"), "energy_config") || !strings.Contains(get("/api/v1/form/config?form_type=CFG"), "remote_id") {
		t.Fatal("SDK health/form fail")
	}
	result := get("/api/v1/plugin/device/list?voucher=" + url.QueryEscape(marshal(cfgVoucher(c))) + "&page=1&page_size=1")
	if !strings.Contains(result, c.SourceID) || !strings.Contains(result, "remote_id") || strings.Contains(result, "energy_config") {
		t.Fatal("SDK discovery did not expose only bound identity", result)
	}
	// Compare exact discovery number to the opaque protocol_config field,
	// matching the platform's serviceExternalDeviceNumber behavior.
	voucher := marshal(cfgVoucher(c))
	found, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: voucher, Page: 1, PageSize: 1})
	if err != nil || len(found.List) != 1 {
		t.Fatalf("discovery failed: %v", err)
	}
	d := found.List[0]
	pc := parseMap(d.ProtocolConfig)
	if d.DeviceNumber != deviceNumber(c, c.SourceID) || pc["device_number"] != d.DeviceNumber || pc["remote_id"] != c.SourceID || len(pc) != 2 {
		t.Fatal("incorrect stable external discovery identity")
	}
	repeat, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: voucher})
	if err != nil || len(repeat.List) != 1 || repeat.List[0].DeviceNumber != d.DeviceNumber {
		t.Fatal("discovery number unstable on repeated discovery")
	}
	wire := decode(t, result).(map[string]any)
	wireData, ok := wire["data"].(map[string]any)
	if !ok {
		t.Fatal("missing SDK discovery data")
	}
	wireItem := wireData["list"].([]any)[0].(map[string]any)
	if wireItem["device_number"] != parseMap(wireItem["protocol_config"])["device_number"] {
		t.Fatal("wire discovery returned mismatching external identity")
	}
	resp, e := http.Post(server.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"id","command":{"set":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		t.Fatal("control unexpectedly accepted")
	}
}
func TestMockPlatformReconcileFailureRecoveryAndUnbind(t *testing.T) {
	ctx := context.Background()
	var fail atomic.Bool
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, docAt(time.Now()))
	}))
	defer source.Close()
	c := base(source.URL)
	var mu sync.Mutex
	token := "device-a"
	present := true
	metricUnit := "EUR/MWh"
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") != "Bearer runtime-only" {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var devices []map[string]any
		if present {
			devices = append(devices, map[string]any{"id": "bound1", "device_number": "svc-platform-assigned", "protocol_config": map[string]any{"remote_id": c.SourceID, "device_number": deviceNumber(c, c.SourceID), "energy_config": "must-not-override"}, "voucher": map[string]any{"username": token}})
		}
		cfg := c
		cfg.InputUnit = metricUnit
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"voucher": cfgVoucher(cfg), "devices": devices}}})
	}))
	defer platform.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "energy-data", RuntimeToken: "runtime-only", BackendURL: platform.URL}
	h := newHandler(info)
	client := sdk.NewPlatformClient(info, nil)
	var status []bool
	var tokens []string
	h.publishOverride = func(id, tok string, payload map[string]any, online bool) error {
		if id != "bound1" {
			return fmt.Errorf("wrong binding")
		}
		status = append(status, online)
		tokens = append(tokens, tok)
		if online && (payload["current_value"] != 0.0 || payload["series_json"] == nil) {
			return fmt.Errorf("incorrect payload")
		}
		if !online && payload != nil {
			return fmt.Errorf("offline contained values")
		}
		return nil
	}
	if e := reconcileOnce(ctx, client, h); e != nil {
		t.Fatal(e)
	}
	jobs := h.jobs()
	if len(jobs) != 1 {
		t.Fatal("binding not imported")
	}
	configs, _ := h.snapshot()
	if configs["bound1"]["device_number"] != deviceNumber(c, c.SourceID) || configs["bound1"]["platform_device_number"] != "svc-platform-assigned" {
		t.Fatal("reconcile conflated upstream and platform identities")
	}
	h.runJob(ctx, jobs[0])
	if len(status) != 1 || !status[0] || tokens[0] != "device-a" {
		t.Fatal("initial zero rejected")
	}
	h.runJob(ctx, jobs[0])
	if len(status) != 1 {
		t.Fatal("duplicate cache replay")
	}
	st, _ := h.stateFor(jobs[0].cfg)
	st.mu.Lock()
	st.next = time.Time{}
	st.mu.Unlock()
	fail.Store(true)
	h.runJob(ctx, jobs[0])
	if len(status) != 2 || status[1] {
		t.Fatal("failed upstream not marked offline")
	}
	fail.Store(false)
	st.mu.Lock()
	st.next = time.Time{}
	st.mu.Unlock()
	h.runJob(ctx, jobs[0])
	if len(status) != 3 || !status[2] {
		t.Fatal("recovery failed")
	}
	mu.Lock()
	token = "device-b"
	metricUnit = "EUR/kWh"
	mu.Unlock()
	if e := reconcileOnce(ctx, client, h); e != nil {
		t.Fatal(e)
	}
	h.runJob(ctx, jobs[0])
	if len(status) != 3 {
		t.Fatal("stale binding published")
	}
	newJobs := h.jobs()
	h.runJob(ctx, newJobs[0])
	if len(status) != 4 || tokens[3] != "device-b" {
		t.Fatal("credential refresh failed")
	}
	mu.Lock()
	present = false
	mu.Unlock()
	if e := reconcileOnce(ctx, client, h); e != nil {
		t.Fatal(e)
	}
	if len(h.jobs()) != 0 {
		t.Fatal("unbind not applied")
	}
	h.runJob(ctx, newJobs[0])
	if len(status) != 4 {
		t.Fatal("deleted binding published")
	}
}
