package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type authConfig struct {
	Type       string `json:"type"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Token      string `json:"token,omitempty"`
	HeaderName string `json:"header_name,omitempty"`
}
type responseGuard struct {
	Path     string          `json:"path"`
	Equals   json.RawMessage `json:"equals,omitempty"`
	Contains string          `json:"contains,omitempty"`
}
type queryWindow struct {
	Mode            string `json:"mode"`
	StartOffsetDays int    `json:"start_offset_days"`
	EndOffsetDays   int    `json:"end_offset_days"`
	StartParam      string `json:"start_param,omitempty"`
	EndParam        string `json:"end_param,omitempty"`
}
type energyConfig struct {
	RollingFromUTC       bool            `json:"rolling_from_utc,omitempty"`
	BrightSkyForecast    bool            `json:"brightsky_forecast,omitempty"`
	TempoContract        *tempoContract  `json:"tempo_contract,omitempty"`
	LockAuth             bool            `json:"lock_auth,omitempty"`
	SourceID             string          `json:"source_id"`
	ProviderID           string          `json:"provider_id"`
	Endpoint             string          `json:"endpoint"`
	Auth                 authConfig      `json:"auth"`
	IntervalSeconds      int             `json:"interval_seconds"`
	TimeoutSeconds       int             `json:"timeout_seconds,omitempty"`
	Timezone             string          `json:"timezone"`
	TimestampMode        string          `json:"timestamp_mode"`
	Metric               string          `json:"metric"`
	SeriesType           string          `json:"series_type"`
	InputUnit            string          `json:"input_unit"`
	RecordsPath          string          `json:"records_path"`
	StartPath            string          `json:"start_path"`
	EndPath              string          `json:"end_path,omitempty"`
	DurationSeconds      int             `json:"duration_seconds,omitempty"`
	ValuePath            string          `json:"value_path"`
	UnitPath             string          `json:"unit_path,omitempty"`
	UnitValue            string          `json:"unit_value,omitempty"`
	SuccessPath          string          `json:"success_path,omitempty"`
	SuccessValue         string          `json:"success_value,omitempty"`
	Region               string          `json:"region,omitempty"`
	MarketTimezone       string          `json:"market_timezone,omitempty"`
	RecordMode           string          `json:"record_mode,omitempty"`
	QueryWindow          *queryWindow    `json:"query_window,omitempty"`
	RootGuards           []responseGuard `json:"root_guards,omitempty"`
	RecordGuards         []responseGuard `json:"record_guards,omitempty"`
	RateGroup            string          `json:"rate_group,omitempty"`
	MinRequestGapSeconds int             `json:"min_request_gap_seconds,omitempty"`
	Attribution          string          `json:"attribution,omitempty"`
	DataLicense          string          `json:"data_license,omitempty"`
	DataSourceURL        string          `json:"data_source_url,omitempty"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,95}$`)
var headerToken = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
var currencyUnit = regexp.MustCompile(`^([A-Z]{3})/(kWh|MWh|Wh)$`)

func parseConfig(voucher map[string]any) (energyConfig, error) {
	var c energyConfig
	v, ok := voucher["energy_config"]
	if !ok {
		return c, errors.New("energy_config is required")
	}
	var b []byte
	switch x := v.(type) {
	case string:
		b = []byte(x)
	default:
		var e error
		b, e = json.Marshal(x)
		if e != nil {
			return c, errors.New("invalid energy_config")
		}
	}
	if len(b) > 16384 {
		return c, errors.New("energy_config exceeds size limit")
	}
	tempo, selected, tempoErr := compactTempoConfig(b)
	if tempoErr != nil {
		return c, tempoErr
	}
	profile, compact, compactErr := compactReviewedProfile(b)
	if compactErr != nil {
		return c, compactErr
	}
	if selected {
		if e := validateTempoEnvelope(voucher); e != nil {
			return c, e
		}
		c = tempo
	} else if compact {
		if e := validateCompactEnvelope(voucher); e != nil {
			return c, e
		}
		var e error
		c, e = reviewedProfile(profile.ID)
		if e != nil {
			return c, e
		}
		profile.apply(&c)
	} else {
		d := json.NewDecoder(strings.NewReader(string(b)))
		d.DisallowUnknownFields()
		if e := d.Decode(&c); e != nil {
			return c, errors.New("invalid energy_config fields or syntax")
		}
		if e := d.Decode(new(any)); e != io.EOF {
			return c, errors.New("energy_config must be one JSON object")
		}
	}
	if !selected && c.TempoContract != nil {
		return c, errors.New("Tempo contract must use the exact opt-in selector")
	}
	// Secrets supplied via protected tenant voucher fields only. Reject credentials embedded into config.
	if c.Auth.Username != "" || c.Auth.Password != "" || c.Auth.Token != "" {
		return c, errors.New("credentials must be separate protected voucher fields")
	}
	if a, ok := voucher["auth_type"].(string); ok && strings.TrimSpace(a) != "" {
		if c.LockAuth && c.Auth.Type != strings.TrimSpace(a) {
			return c, errors.New("provider requires configured authentication type")
		}
		c.Auth.Type = strings.TrimSpace(a)
	}
	c.Auth.Username = secret(voucher, "auth_username")
	c.Auth.Password = secret(voucher, "auth_password")
	c.Auth.Token = secret(voucher, "auth_token")
	if x := secret(voucher, "auth_header_name"); x != "" {
		if c.LockAuth && !strings.EqualFold(c.Auth.HeaderName, x) {
			return c, errors.New("provider requires configured authentication header")
		}
		c.Auth.HeaderName = x
	}
	if e := c.validate(); e != nil {
		return c, e
	}
	if e := validateReviewedConfig(c); e != nil {
		return c, e
	}
	return c, nil
}
func (c *energyConfig) validate() error {
	if !idPattern.MatchString(c.SourceID) || !idPattern.MatchString(c.ProviderID) {
		return errors.New("source_id and provider_id require 1..96 stable identifier characters")
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Fragment != "" {
		return errors.New("endpoint must be absolute HTTP(S) without user info/fragment")
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if ip == nil || !ip.IsLoopback() {
			return errors.New("HTTPS is required except literal loopback test fixtures")
		}
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && blockedAddress(ip) {
		return errors.New("endpoint address is forbidden")
	}
	for k := range u.Query() {
		s := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
		if strings.Contains(s, "token") || strings.Contains(s, "password") || strings.Contains(s, "apikey") || strings.Contains(s, "secret") || s == "key" || strings.Contains(s, "credential") || strings.Contains(s, "accesskey") || s == "auth" {
			return errors.New("endpoint query may not include credentials")
		}
	}
	if c.IntervalSeconds == 0 {
		c.IntervalSeconds = 300
	}
	if c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 {
		return errors.New("interval_seconds must be 60..86400")
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 10
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 30 {
		return errors.New("timeout_seconds must be 1..30")
	}
	if c.Auth.Type == "" {
		c.Auth.Type = "none"
	}
	switch c.Auth.Type {
	case "none":
		if c.Auth.Username+c.Auth.Password+c.Auth.Token != "" {
			return errors.New("unexpected credentials for unauthenticated request")
		}
	case "basic":
		if c.Auth.Username == "" || strings.Contains(c.Auth.Username, ":") || c.Auth.Password == "" || c.Auth.Token != "" {
			return errors.New("invalid basic authentication fields")
		}
	case "bearer":
		if c.Auth.Token == "" || c.Auth.Username+c.Auth.Password != "" {
			return errors.New("invalid bearer authentication fields")
		}
	case "header":
		if !headerToken.MatchString(c.Auth.HeaderName) || c.Auth.Token == "" || c.Auth.Username+c.Auth.Password != "" {
			return errors.New("invalid header authentication fields")
		}
		switch strings.ToLower(c.Auth.HeaderName) {
		case "host", "cookie", "set-cookie", "content-length", "transfer-encoding", "connection", "proxy-authorization", "proxy-authenticate", "accept", "user-agent", "referer", "origin":
			return errors.New("forbidden auth header")
		}
	default:
		return errors.New("unsupported authentication type")
	}
	if strings.ContainsAny(c.Auth.Username+c.Auth.Password+c.Auth.Token, "\r\n") {
		return errors.New("credential control characters forbidden")
	}
	if len(c.Auth.Password)+len(c.Auth.Token)+len(c.Auth.Username) > 8192 {
		return errors.New("credential too long")
	}
	if c.Timezone == "" || c.Timezone == "Local" {
		return errors.New("explicit IANA timezone or UTC is required")
	}
	if _, e := time.LoadLocation(c.Timezone); e != nil {
		return errors.New("invalid IANA timezone")
	}
	if c.Region != "" && !idPattern.MatchString(c.Region) {
		return errors.New("invalid region identifier")
	}
	if c.MarketTimezone != "" {
		if c.MarketTimezone == "Local" {
			return errors.New("market timezone must be explicit")
		}
		if _, err := time.LoadLocation(c.MarketTimezone); err != nil {
			return errors.New("invalid market timezone")
		}
	}
	if (c.RateGroup == "") != (c.MinRequestGapSeconds == 0) {
		return errors.New("rate group and min request gap must be provided together")
	}
	if c.RateGroup != "" && (!idPattern.MatchString(c.RateGroup) || c.MinRequestGapSeconds < 1 || c.MinRequestGapSeconds > 86400) {
		return errors.New("invalid process rate limit")
	}
	if len(c.Attribution) > 256 || len(c.DataLicense) > 256 || len(c.DataSourceURL) > 512 {
		return errors.New("attribution metadata too long")
	}
	if c.DataSourceURL != "" {
		u, e := url.Parse(c.DataSourceURL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("invalid provenance URL")
		}
	}
	if c.RecordMode == "" {
		c.RecordMode = "array"
	}
	switch c.RecordMode {
	case "array", "object":
	case "timestamp_map":
		if c.ProviderID != "forecast-solar" {
			return errors.New("timestamp_map is restricted to the reviewed Forecast.Solar end-key contract")
		}
	case "parallel_arrays":
		if c.RecordsPath != "" || c.EndPath != "" || c.UnitPath != "" || len(c.RecordGuards) > 0 {
			return errors.New("parallel_arrays require root start/value arrays, explicit duration and root unit guard")
		}
	default:
		return errors.New("invalid record_mode")
	}
	if c.QueryWindow != nil {
		w := c.QueryWindow
		if w.Mode != "local_date" && w.Mode != "unix_ms" && !(c.ProviderID == "octopus" && w.Mode == "rfc3339" && w.StartParam == "period_from" && w.EndParam == "period_to") {
			return errors.New("unsupported query window")
		}
		if w.StartOffsetDays < -7 || w.EndOffsetDays > 7 || w.StartOffsetDays >= w.EndOffsetDays || w.EndOffsetDays-w.StartOffsetDays > 7 {
			return errors.New("invalid day window")
		}
		if (w.Mode != "rfc3339" && (w.StartParam != "" || w.EndParam != "")) || u.Query().Has("start") || u.Query().Has("end") || (w.Mode == "rfc3339" && (u.Query().Has("period_from") || u.Query().Has("period_to"))) {
			return errors.New("dynamic query window conflicts with static query")
		}
	}
	if c.BrightSkyForecast {
		if e := validateBrightSky(c, u); e != nil {
			return e
		}
	}
	if len(c.RootGuards) > 16 || len(c.RecordGuards) > 16 {
		return errors.New("too many response guards")
	}
	for _, g := range append(append([]responseGuard{}, c.RootGuards...), c.RecordGuards...) {
		if g.Path == "" || !validPointer(g.Path) || len(g.Path) > 512 || (len(g.Equals) == 0) == (g.Contains == "") || len(g.Contains) > 256 {
			return errors.New("invalid response guard")
		}
		if len(g.Equals) > 0 {
			var value any
			if json.Unmarshal(g.Equals, &value) != nil {
				return errors.New("invalid response guard expected value")
			}
			switch value.(type) {
			case string, bool, float64:
			case nil:
				if c.ProviderID != "octopus" || (g.Path != "/next" && g.Path != "/payment_method") {
					return errors.New("null guard restricted to reviewed Octopus rate profile")
				}
			default:
				return errors.New("guard equality must compare scalar string/boolean/number")
			}
		}
	}
	if c.TimestampMode == "" {
		c.TimestampMode = "rfc3339"
	}
	switch c.TimestampMode {
	case "rfc3339", "iso_minute", "unix", "unix_ms", "local":
	default:
		return errors.New("unsupported timestamp mode")
	}
	switch c.SeriesType {
	case "actual", "forecast", "scheduled":
	default:
		return errors.New("series_type must be actual, forecast or scheduled")
	}
	if c.InputUnit == "GBp/kWh" && c.ProviderID != "octopus" {
		return errors.New("GBp conversion restricted to reviewed Octopus profile")
	}
	if _, _, _, e := unitConversion(c.Metric, c.InputUnit); e != nil {
		return e
	}
	if c.StartPath == "" || c.ValuePath == "" {
		return errors.New("start_path and value_path required")
	}
	if (c.EndPath != "") == (c.DurationSeconds != 0) {
		return errors.New("exactly one end_path or duration_seconds required")
	}
	if c.DurationSeconds != 0 && (c.DurationSeconds < 60 || c.DurationSeconds > 604800) {
		return errors.New("duration_seconds must be 60..604800")
	}
	if (c.UnitPath == "") != (c.UnitValue == "") {
		return errors.New("unit_path and unit_value must be provided together")
	}
	if (c.SuccessPath == "") != (c.SuccessValue == "") {
		return errors.New("success_path and success_value must be provided together")
	}
	for _, p := range []string{c.RecordsPath, c.StartPath, c.EndPath, c.ValuePath, c.UnitPath, c.SuccessPath} {
		if !validPointer(p) || len(p) > 512 {
			return errors.New("invalid JSON pointer")
		}
	}
	if c.ProviderID == "forecast-solar" {
		if e := validateForecastSolar(*c, u); e != nil {
			return e
		}
	}
	return validateNESORolling(*c, u)
}
func unitConversion(metric, input string) (unit string, scale, offset float64, err error) {
	fail := errors.New("unsupported or mismatched metric/unit; no implicit currency or CO2 basis conversion")
	switch metric {
	case "price":
		if input == "GBp/kWh" {
			return "GBP/kWh", .01, 0, nil
		}
		m := currencyUnit.FindStringSubmatch(input)
		if m == nil {
			return "", 0, 0, fail
		}
		scale = 1
		switch m[2] {
		case "MWh":
			scale = .001
		case "Wh":
			scale = 1000
		}
		return m[1] + "/kWh", scale, 0, nil
	case "carbon_intensity":
		switch input {
		case "gCO2e/kWh", "gCO2/kWh":
			return input, 1, 0, nil
		case "kgCO2e/kWh":
			return "gCO2e/kWh", 1000, 0, nil
		case "kgCO2/kWh":
			return "gCO2/kWh", 1000, 0, nil
		}
	case "power":
		switch input {
		case "W":
			return "W", 1, 0, nil
		case "kW":
			return "W", 1000, 0, nil
		case "MW":
			return "W", 1e6, 0, nil
		}
	case "energy":
		switch input {
		case "Wh":
			return "kWh", .001, 0, nil
		case "kWh":
			return "kWh", 1, 0, nil
		case "MWh":
			return "kWh", 1000, 0, nil
		}
	case "temperature":
		switch input {
		case "C":
			return "C", 1, 0, nil
		case "F":
			return "C", 5.0 / 9, -32 * 5.0 / 9, nil
		case "K":
			return "C", 1, -273.15, nil
		}
	case "irradiance":
		switch input {
		case "W/m2":
			return "W/m2", 1, 0, nil
		case "kW/m2":
			return "W/m2", 1000, 0, nil
		}
	}
	return "", 0, 0, fail
}
func groupKey(c energyConfig) string {
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func deviceNumber(c energyConfig, id string) string {
	u, _ := url.Parse(c.Endpoint)
	sum := sha256.Sum256([]byte(c.ProviderID + "\x00" + id + "\x00" + strings.ToLower(u.Host) + "\x00" + u.EscapedPath()))
	return "energy-" + hex.EncodeToString(sum[:12])
}
