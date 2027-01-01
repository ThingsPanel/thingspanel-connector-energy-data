package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/eclipse/paho.mqtt.golang/packets"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type pollState struct {
	tempo     *tempoFeed
	mu        sync.Mutex
	client    *http.Client
	next      time.Time
	seq       uint64
	failures  int
	samples   []sample
	data      *seriesData
	selection string
	err       error
}
type binding struct {
	config     energyConfig
	raw        map[string]any
	token      string
	remoteID   string
	generation uint64
	lastSeq    uint64
	// Tempo retries only when a connection failed before any MQTT send.
	tempoRetryAt    time.Time
	tempoRetryCount int
	// NESO retries are separate from the existing Tempo state.
	nesoRetryAt    time.Time
	nesoRetryCount int
	client         mqtt.Client
}
type handler struct {
	tempoFeed       *tempoFeed
	allowedCIDRs    []*net.IPNet
	info            sdk.ConnectorInfo
	mu              sync.Mutex
	bound           map[string]*binding
	states          map[string]*pollState
	active          map[string]bool
	reconcile       chan struct{}
	nextGeneration  uint64
	publishOverride func(string, string, map[string]any, bool) error
}

func newHandler(info sdk.ConnectorInfo) *handler {
	return &handler{info: info, bound: map[string]*binding{}, states: map[string]*pollState{}, active: map[string]bool{}, reconcile: make(chan struct{}, 1)}
}
func value(m map[string]any, key string) string { s, _ := m[key].(string); return strings.TrimSpace(s) }
func marshal(v any) string                      { b, _ := json.Marshal(v); return string(b) }
func clone(m map[string]any) map[string]any {
	// Preserve isolation between platform responses and poll workers.
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	if out == nil {
		return map[string]any{}
	}
	return out
}
func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	return sdk.FormConfig{
		Schema: map[string]any{
			"type": "object", "title": "能源时序数据（只读）", "properties": map[string]any{
				"energy_config":    map[string]any{"title": "能源数据源 JSON 配置", "type": "string", "description": "粘贴能源数据源 energy_config JSON；D008 API配置使用 source_id + tempo_contract 六费率选择器（无默认价，auth_type=none；旧版界面认证字段冲突待修复）；D012/D014 可粘贴 {\"profile\":\"D014/DE-LU\"} 等内置配置选择器，可选 interval_seconds 和 min_request_gap_seconds 只能降低请求频率，timeout_seconds 范围 1–30；不要填入实际密钥。"},
				"auth_type":        map[string]any{"title": "认证方式（可选覆盖模板）", "type": "string", "enum": []string{"none", "basic", "bearer", "header"}},
				"auth_username":    map[string]any{"title": "认证用户名", "type": "string"},
				"auth_password":    map[string]any{"title": "Basic 密码", "type": "string", "inputType": "password"},
				"auth_token":       map[string]any{"title": "Bearer / Header 密钥", "type": "string", "inputType": "password"},
				"auth_header_name": map[string]any{"title": "自定义认证 Header 名称", "type": "string"},
			}, "required": []string{"energy_config"}, "x-order": []string{"energy_config", "auth_type", "auth_username", "auth_password", "auth_token", "auth_header_name"},
		},
		UISchema: map[string]any{
			"energy_config": map[string]any{"ui:widget": "textarea"},
			"auth_password": map[string]any{"ui:widget": "password"},
			"auth_token":    map[string]any{"ui:widget": "password"},
		}}, nil
}
func (h *handler) FormConfigFor(ctx context.Context, req sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if req.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "能源数据源绑定", "properties": map[string]any{"remote_id": map[string]any{"type": "string", "title": "远端设备标识"}, "device_number": map[string]any{"type": "string", "title": "外部发现设备号", "readOnly": true}}, "required": []string{"remote_id"}}}, nil
	}
	return h.FormConfig(ctx)
}
func (h *handler) RawFormDataFor(_ context.Context, req sdk.FormConfigRequest) (any, bool, error) {
	if req.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}
func (h *handler) stateFor(c energyConfig) (*pollState, error) {
	key := groupKey(c)
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.states[key]; s != nil {
		return s, nil
	}
	if len(h.states) >= 512 {
		// Bounded state, reclaim only idle, expired, unbound states.
		used := map[string]bool{}
		for _, b := range h.bound {
			used[groupKey(b.config)] = true
		}
		for k, s := range h.states {
			if used[k] || h.active[k] || !s.mu.TryLock() {
				continue
			}
			if time.Now().After(s.next.Add(10 * time.Minute)) {
				s.client.CloseIdleConnections()
				delete(h.states, k)
			}
			s.mu.Unlock()
		}
		if len(h.states) >= 512 {
			return nil, errors.New("poll state capacity reached")
		}
	}
	s := &pollState{client: makeHTTPClient(c, h.allowedCIDRs...)}
	if c.TempoContract != nil {
		if h.tempoFeed == nil {
			h.tempoFeed = &tempoFeed{slots: map[string]tempoSlot{}}
		}
		s.tempo = h.tempoFeed
	}
	h.states[key] = s
	return s, nil
}
func (s *pollState) samplesDue(ctx context.Context, c energyConfig) ([]sample, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.TempoContract != nil {
		return s.tempoSamplesDue(ctx, c, time.Now())
	}
	if time.Now().Before(s.next) {
		if s.data != nil && s.err == nil {
			one, selection := s.data.sample(c, time.Now())
			if selection != s.selection {
				s.samples = []sample{one}
				s.selection = selection
				s.seq++
			}
		}
		return s.samples, s.seq, s.err
	}
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	now := time.Now()
	data, err := fetchSeries(ctx, c, s.client, now)
	s.seq++
	s.samples = nil
	s.data = nil
	s.selection = ""
	s.err = err
	if err == nil {
		s.data = data
		one, selection := data.sample(c, now)
		s.samples = []sample{one}
		s.selection = selection
	}
	delay := time.Duration(c.IntervalSeconds) * time.Second
	if err != nil {
		s.failures++
		n := s.failures
		if n > 6 {
			n = 6
		}
		backoff := time.Second * time.Duration(1<<n)
		if backoff > delay {
			delay = backoff
		}
		var pe *pollError
		if errors.As(err, &pe) {
			if pe.reason == "shared provider rate limit" {
				delay = pe.retryAfter
				if delay < time.Second {
					delay = time.Second
				}
			} else if pe.retryAfter > delay {
				delay = pe.retryAfter
			}
		}
	} else {
		s.failures = 0
	}
	if delay > 24*time.Hour {
		delay = 24 * time.Hour
	}
	s.next = time.Now().Add(delay)
	return s.samples, s.seq, s.err
}
func (h *handler) ListDevices(ctx context.Context, req sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var voucher map[string]any
	if err := json.Unmarshal([]byte(req.Voucher), &voucher); err != nil {
		return sdk.DeviceListResponse{}, errors.New("invalid access-point voucher")
	}
	c, err := parseConfig(voucher)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	state, err := h.stateFor(c)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	samples, _, err := state.samplesDue(ctx, c)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	var found []sdk.DiscoveredDevice
	for _, s := range samples {
		desc := "Energy period series (read-only)"
		if s.Err != nil {
			desc += "; mapping incomplete"
		}
		// The v1.4.10 backend namespaces its stored device number. It compares
		// the discovery result to protocol_config.device_number when reporting is_bind.
		number := deviceNumber(c, s.ID)
		found = append(found, sdk.DiscoveredDevice{DeviceName: s.Name, DeviceNumber: number, Description: desc, ProtocolConfig: marshal(map[string]any{"remote_id": s.ID, "device_number": number})})
	}
	sort.Slice(found, func(i, j int) bool { return found[i].DeviceNumber < found[j].DeviceNumber })
	page, size := req.Page, req.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	if found == nil {
		found = []sdk.DiscoveredDevice{}
	}
	start := len(found)
	if page-1 <= len(found)/size {
		start = (page - 1) * size
	}
	if start > len(found) {
		start = len(found)
	}
	end := start + size
	if end > len(found) {
		end = len(found)
	}
	return sdk.DeviceListResponse{Total: len(found), List: found[start:end]}, nil
}
func (h *handler) OnDeviceAdd(_ context.Context, req sdk.DeviceAddRequest) error {
	c, err := parseConfig(req.DeviceConfig)
	if err != nil {
		return err
	}
	remote := value(req.DeviceConfig, "remote_id")
	if req.DeviceID == "" || req.AccessToken == "" || remote == "" {
		return errors.New("binding requires device ID, device MQTT credential and remote ID")
	}
	if remote != c.SourceID {
		return errors.New("energy source identity mismatch")
	}
	if strings.ContainsAny(req.DeviceID, "/# +\x00\r\n") {
		return errors.New("invalid platform device ID")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	oldKey := ""
	if old := h.bound[req.DeviceID]; old != nil {
		oldKey = groupKey(old.config)
		if old.client != nil {
			old.client.Disconnect(100)
		}
	}
	h.nextGeneration++
	h.bound[req.DeviceID] = &binding{config: c, raw: clone(req.DeviceConfig), remoteID: remote, token: req.AccessToken, generation: h.nextGeneration}
	if oldKey != "" && oldKey != groupKey(c) {
		h.dropUnusedLocked(oldKey)
	}
	return nil
}
func (h *handler) OnConfigUpdate(ctx context.Context, req sdk.ConfigUpdateRequest) error {
	h.mu.Lock()
	b := h.bound[req.DeviceID]
	token := ""
	if b != nil {
		token = b.token
	}
	h.mu.Unlock()
	if b == nil {
		return errors.New("binding not found")
	}
	if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: req.DeviceID, DeviceConfig: req.DeviceConfig, AccessToken: token}); err != nil {
		_ = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: req.DeviceID})
		return err
	}
	return nil
}
func (h *handler) OnDeviceDelete(_ context.Context, req sdk.DeviceDeleteRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.bound[req.DeviceID]
	if old != nil && old.client != nil {
		old.client.Disconnect(100)
	}
	delete(h.bound, req.DeviceID)
	if old != nil {
		h.dropUnusedLocked(groupKey(old.config))
	}
	return nil
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg := map[string]map[string]any{}
	tok := map[string]string{}
	for id, b := range h.bound {
		cfg[id] = clone(b.raw)
		tok[id] = b.token
	}
	return cfg, tok
}

// Caller holds h.mu. Never remove a state while a job is active.
func (h *handler) dropUnusedLocked(key string) {
	if h.active[key] {
		return
	}
	for _, b := range h.bound {
		if groupKey(b.config) == key {
			return
		}
	}
	if s := h.states[key]; s != nil && s.mu.TryLock() {
		s.client.CloseIdleConnections()
		delete(h.states, key)
		s.mu.Unlock()
	}
}

func (h *handler) clearBindings() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, b := range h.bound {
		if b.client != nil {
			b.client.Disconnect(100)
		}
		delete(h.bound, id)
	}
	for key := range h.states {
		h.dropUnusedLocked(key)
	}
}

type jobBinding struct {
	id, remote string
	generation uint64
}
type pollJob struct {
	key      string
	cfg      energyConfig
	bindings []jobBinding
}

func (h *handler) jobs() []pollJob {
	h.mu.Lock()
	defer h.mu.Unlock()
	groups := map[string]*pollJob{}
	for id, b := range h.bound {
		key := groupKey(b.config)
		if h.active[key] {
			continue
		}
		if groups[key] == nil {
			groups[key] = &pollJob{key: key, cfg: b.config}
		}
		groups[key].bindings = append(groups[key].bindings, jobBinding{id: id, remote: b.remoteID, generation: b.generation})
	}
	out := make([]pollJob, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	return out
}
func (h *handler) runTelemetry(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var workers sync.WaitGroup
	sem := make(chan struct{}, 8)
	defer func() { workers.Wait(); h.clearBindings() }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if h.info.MQTTBroker == "" && h.publishOverride == nil {
				continue
			}
			for _, j := range h.jobs() {
				select {
				case sem <- struct{}{}:
					h.mu.Lock()
					h.active[j.key] = true
					h.mu.Unlock()
					workers.Add(1)
					go func(job pollJob) {
						defer workers.Done()
						defer func() { h.mu.Lock(); delete(h.active, job.key); h.dropUnusedLocked(job.key); h.mu.Unlock(); <-sem }()
						h.runJob(ctx, job)
					}(j)
				default:
				}
			}
		}
	}
}

var errMQTTBeforeSend = errors.New("MQTT connect failed")

// A failed CONNECT cannot have delivered this sample. A PUBLISH/PUBACK
// failure (including later status failure) has an uncertain delivery outcome,
// and must not trigger a same-sequence replay.
var tempoConnectRetryDelays = [...]time.Duration{2 * time.Second, 8 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second}

// Leave conservative room for the existing bounded CONNECT (6s), telemetry
// and status sends (5s each), and guard both the source receipt and tariff
// interval. A later new sequence follows the existing normal poll path.
func tempoRetryFresh(s sample, now time.Time) bool {
	if s.Values["has_current"] != true || s.Observed.IsZero() || now.Before(s.Observed) {
		return false
	}
	untilRaw, _ := s.Values["current_valid_to"].(string)
	until, err := time.Parse(time.RFC3339Nano, untilRaw)
	const margin = 20 * time.Second
	return err == nil && now.Add(margin).Before(until) &&
		now.Add(margin).Before(s.Observed.Add(tempoPoll))
}

var nesoConnectRetryDelays = [...]time.Duration{2 * time.Second, 8 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second}

// Require the exact reviewed opt-ins with an active numeric interval and
// fresh cached fetch. Reserve 20 seconds for the bounded CONNECT/telemetry/
// status operations. This is a publish retry, not a provider retry.
func nesoRetryFresh(c energyConfig, s sample, now time.Time) bool {
	if !c.RollingFromUTC || c.ProviderID != "neso" || c.TimestampMode != "iso_minute" ||
		c.IntervalSeconds < 600 || s.Values["has_current"] != true || s.Observed.IsZero() ||
		now.Before(s.Observed) {
		return false
	}
	n, valid := s.Values["current_value"].(float64)
	if !valid || !finite(n) || n < 0 {
		return false
	}
	fromRaw, _ := s.Values["current_valid_from"].(string)
	untilRaw, _ := s.Values["current_valid_to"].(string)
	from, fromErr := time.Parse(time.RFC3339Nano, fromRaw)
	until, untilErr := time.Parse(time.RFC3339Nano, untilRaw)
	const margin = 20 * time.Second
	return fromErr == nil && untilErr == nil && !now.Before(from) &&
		now.Add(margin).Before(until) &&
		now.Add(margin).Before(s.Observed.Add(time.Duration(c.IntervalSeconds)*time.Second))
}

// Paho's exact typed connection result is known for completed CONNECTs.
// Never treat authentication, other refusal, or an unclassified/unfinished
// CONNECT as transient. Do not expose the broker's raw error.
func nesoConnectFailure(completed bool, err error) error {
	if completed && errors.Is(err, packets.ErrorRefusedServerUnavailable) {
		return errMQTTBeforeSend
	}
	if completed && errors.Is(err, packets.ErrorNetworkError) {
		// The SDK's generic network wrapper can also contain invalid
		// CONNACK/TLS/other persistent faults. Retry only a recognized
		// transport error, not a bare or opaque network wrapper.
		var ne net.Error
		if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
			errors.Is(err, syscall.ETIMEDOUT) || errors.Is(err, syscall.EHOSTUNREACH) ||
			errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EPIPE) ||
			(errors.As(err, &ne) && ne.Timeout()) {
			return errMQTTBeforeSend
		}
	}
	return errors.New("MQTT connect not retryable")
}

func (h *handler) runJob(ctx context.Context, j pollJob) {
	if j.cfg.RollingFromUTC {
		// A queued NESO job whose entire scope was revoked or replaced
		// must not recreate its dropped state or fetch on the stale job.
		h.mu.Lock()
		currentBinding := false
		for _, entry := range j.bindings {
			b := h.bound[entry.id]
			if b != nil && b.generation == entry.generation && b.token != "" &&
				b.remoteID == entry.remote && groupKey(b.config) == j.key {
				currentBinding = true
				break
			}
		}
		h.mu.Unlock()
		if !currentBinding || ctx.Err() != nil {
			return
		}
	}
	st, err := h.stateFor(j.cfg)
	if err != nil {
		return
	}
	samples, seq, problem := st.samplesDue(ctx, j.cfg)
	if ctx.Err() != nil || seq == 0 {
		return
	}
	byID := map[string]sample{}
	for _, s := range samples {
		byID[s.ID] = s
	}
	for _, entry := range j.bindings {
		s, found := byID[entry.remote]
		online := problem == nil && found && s.Err == nil
		var payload map[string]any
		if online {
			payload = map[string]any{}
			for k, v := range s.Values {
				payload[k] = v
			}
			payload["observed_at"] = s.Observed.UTC().Format(time.RFC3339Nano)
		}
		h.mu.Lock()
		b := h.bound[entry.id]
		if b != nil && b.generation == entry.generation &&
			(!j.cfg.RollingFromUTC || (b.token != "" && b.remoteID == entry.remote && groupKey(b.config) == j.key)) {
			now := time.Now()
			freshTempoCurrent := j.cfg.TempoContract != nil && online &&
				tempoRetryFresh(s, now)
			freshNESOCurrent := j.cfg.RollingFromUTC && online && b.token != "" && ctx.Err() == nil &&
				(h.info.MQTTBroker != "" || h.publishOverride != nil) && nesoRetryFresh(j.cfg, s, now)
			newSeq := b.lastSeq != seq
			if newSeq {
				b.tempoRetryAt = time.Time{}
				b.tempoRetryCount = 0
				b.nesoRetryAt = time.Time{}
				b.nesoRetryCount = 0
			}
			retry := !newSeq && freshTempoCurrent && !b.tempoRetryAt.IsZero() && !now.Before(b.tempoRetryAt)
			nesoRetry := !newSeq && freshNESOCurrent && !b.nesoRetryAt.IsZero() && !now.Before(b.nesoRetryAt)
			if !freshTempoCurrent {
				b.tempoRetryAt = time.Time{}
			}
			if !freshNESOCurrent {
				b.nesoRetryAt = time.Time{}
			}
			if newSeq || retry || nesoRetry {
				// Preserve the existing once-per-sequence behavior for all other
				// providers, successes, and uncertain MQTT sends.
				b.lastSeq = seq
				b.tempoRetryAt = time.Time{}
				b.nesoRetryAt = time.Time{}
				if online {
					d033Stage(j.cfg, "sample-mapped")
				} else {
					d033Stage(j.cfg, "sample-unavailable")
				}
				d033Stage(j.cfg, "publish-enter")
				if err := h.publishLocked(entry.id, b, payload, online); err != nil {
					if freshTempoCurrent && errors.Is(err, errMQTTBeforeSend) && b.tempoRetryCount < len(tempoConnectRetryDelays) {
						b.tempoRetryAt = time.Now().Add(tempoConnectRetryDelays[b.tempoRetryCount])
						b.tempoRetryCount++
					}
					if freshNESOCurrent && errors.Is(err, errMQTTBeforeSend) &&
						b.nesoRetryCount < len(nesoConnectRetryDelays) {
						at := time.Now().Add(nesoConnectRetryDelays[b.nesoRetryCount])
						if nesoRetryFresh(j.cfg, s, at) {
							b.nesoRetryAt = at
							b.nesoRetryCount++
						}
					}
					slog.Warn("MQTT telemetry/status publish failed")
				} else if !online {
					slog.Warn("upstream poll or mapping unavailable")
				}
			}
		}
		h.mu.Unlock()
	}
}
func (h *handler) publishLocked(id string, b *binding, payload map[string]any, online bool) error {
	if h.publishOverride != nil {
		return h.publishOverride(id, b.token, payload, online)
	}
	if h.info.MQTTBroker == "" || b.token == "" {
		d033Stage(b.config, "broker-or-token-missing")
		return errors.New("MQTT unavailable")
	}
	if b.client == nil || !b.client.IsConnected() {
		if b.client != nil {
			b.client.Disconnect(100)
			b.client = nil
		}
		opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("energy-data-" + id).SetUsername(b.token).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
		if b.config.RollingFromUTC {
			// Explicit MQTT 3.1.1 prevents Paho's automatic legacy CONNECT
			// fallback from masking a real CONNACK authorization refusal.
			opts.SetProtocolVersion(4)
		}
		c := mqtt.NewClient(opts)
		d033Stage(b.config, "connect-attempt")
		tok := c.Connect()
		completed := tok.WaitTimeout(6 * time.Second)
		if !completed || tok.Error() != nil {
			if !completed {
				d033Stage(b.config, "connect-timeout")
			} else if errors.Is(tok.Error(), packets.ErrorRefusedNotAuthorised) {
				d033Stage(b.config, "connect-not-authorized")
			} else {
				d033Stage(b.config, "connect-failed")
			}
			if b.config.RollingFromUTC {
				var connectErr error
				if completed {
					connectErr = tok.Error()
				}
				c.Disconnect(100)
				return nesoConnectFailure(completed, connectErr)
			}
			c.Disconnect(100)
			return errMQTTBeforeSend
		}
		d033Stage(b.config, "connect-ok")
		b.client = c
	}
	send := func(topic string, msg []byte) error {
		telemetry := topic == "devices/telemetry"
		if telemetry {
			d033Stage(b.config, "telemetry-send")
		} else {
			d033Stage(b.config, "status-send")
		}
		t := b.client.Publish(topic, 1, false, msg)
		if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			if telemetry {
				d033Stage(b.config, "telemetry-uncertain")
			} else {
				d033Stage(b.config, "status-uncertain")
			}
			b.client.Disconnect(100)
			b.client = nil
			return errors.New("MQTT publish failed")
		}
		if telemetry {
			d033Stage(b.config, "telemetry-puback")
		} else {
			d033Stage(b.config, "status-puback")
		}
		return nil
	}
	status := []byte("0")
	if online {
		body, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("invalid telemetry")
		}
		if err := send("devices/telemetry", body); err != nil {
			return err
		}
		status = []byte("1")
	}
	return send("devices/status/"+id, status)
}

// Diagnostic build only. Static labels, no payloads or identities.
func d033Stage(c energyConfig, label string) {
	if c.RollingFromUTC && c.ProviderID == "neso" && c.SourceID == "neso-gb-national" {
		d033DiagnosticState.mark(label)
	}
}
