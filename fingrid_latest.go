package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"reflect"
	"strings"
	"time"
)

const fingridProvider = "fingrid-co2"
const fingridEndpoint = "https://data.fingrid.fi/api/datasets/265/data/latest"
const fingridPeriod = 3 * time.Minute

// Local conservative freshness policy, not a promise about provider delivery.
// Two documented update intervals allow one missed publication.
const fingridMaxAge = 2 * fingridPeriod

func validateFingrid(c energyConfig, u *url.URL) error {
	if c.ProviderID != fingridProvider && !(strings.EqualFold(u.Hostname(), "data.fingrid.fi") && u.Path == "/api/datasets/265/data/latest") {
		return nil
	}
	expected := energyConfig{
		ProviderID: fingridProvider, SourceID: "fingrid-co2-fi", Region: "FI",
		Endpoint: fingridEndpoint, Auth: authConfig{Type: "header", HeaderName: "x-api-key", Token: c.Auth.Token}, LockAuth: true,
		IntervalSeconds: c.IntervalSeconds, TimeoutSeconds: c.TimeoutSeconds, Timezone: "UTC", MarketTimezone: "Europe/Helsinki",
		TimestampMode: "rfc3339", Metric: "carbon_intensity", SeriesType: "actual", InputUnit: "gCO2/kWh",
		StartPath: "/startTime", EndPath: "/endTime", ValuePath: "/value", RateGroup: "fingrid-co2", MinRequestGapSeconds: c.MinRequestGapSeconds,
		RecordMode: "object", RecordGuards: []responseGuard{{Path: "/datasetId", Equals: json.RawMessage("265")}},
		Attribution: "Fingrid Open Data, dataset 265", DataLicense: "CC BY 4.0; registration/terms and API key required",
		DataSourceURL: "https://data.fingrid.fi/en/datasets/265",
	}
	// Header names are case insensitive: canonicalize for equality.
	c.Auth.HeaderName = strings.ToLower(c.Auth.HeaderName)
	if c.DataLicense == "CC BY 4.0; own key and terms" {
		c.DataLicense = expected.DataLicense
	}
	if c.Auth.Token == "" || c.IntervalSeconds < 180 || c.MinRequestGapSeconds < 10 || !reflect.DeepEqual(c, expected) {
		return errors.New("Fingrid 265 exact source, owner header credential, time and attribution contract required")
	}
	return nil
}

func fingridResponse(doc any, items []any) error {
	if len(items) != 1 {
		return errors.New("Fingrid latest expected one object")
	}
	if _, ok := doc.(map[string]any); !ok {
		return errors.New("Fingrid latest expected root object")
	}
	v, ok := lookup(doc, "/datasetId")
	n, valid := numeric(v)
	if !ok || !valid || !jsonNumeric(v) || n != 265 {
		return errors.New("Fingrid unexpected dataset")
	}
	v, ok = lookup(doc, "/value")
	n, valid = numeric(v)
	if !ok || !valid || !jsonNumeric(v) || n < 0 {
		return errors.New("Fingrid invalid carbon factor")
	}
	for _, path := range []string{"/startTime", "/endTime"} {
		raw, ok := lookup(doc, path)
		s, valid := raw.(string)
		if !ok || !valid || !strings.HasSuffix(s, "Z") {
			return errors.New("Fingrid expected source UTC timestamp")
		}
	}
	return nil
}

func fingridPeriodCheck(from, to, now time.Time) error {
	if to.Sub(from) != fingridPeriod || to.After(now) || now.Sub(to) > fingridMaxAge {
		return errors.New("Fingrid interval must be complete, exactly 180 seconds and within local freshness window")
	}
	return nil
}

// One in-memory rate group per owner credential, not per binding or tenant alias.
// Never log, expose or persist the digest. Other provider rate groups unchanged.
func effectiveRateGroup(c energyConfig) string {
	if c.ProviderID != fingridProvider || c.RateGroup == "" {
		return c.RateGroup
	}
	digest := sha256.Sum256([]byte("fingrid-rate-v1\x00" + c.Auth.Token))
	return c.RateGroup + ":" + hex.EncodeToString(digest[:])
}

// Use the same bounded delays/margin as the existing Tempo retry, only for
// a validated observation whose CONNECT was known to fail before any send.
// These attempts never refetch the provider or refresh its source timestamp.
var fingridConnectRetryDelays = [...]time.Duration{2 * time.Second, 8 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second}

func fingridRetryFresh(s sample, now time.Time) bool {
	raw, _ := s.Values["latest_completed_to"].(string)
	end, e := time.Parse(time.RFC3339Nano, raw)
	const margin = 20 * time.Second
	return e == nil && !s.Observed.IsZero() && end.Equal(s.Observed) &&
		!end.After(now) && now.Add(margin).Before(end.Add(fingridMaxAge))
}

// Caller holds h.mu and has checked binding generation and context.
func (h *handler) publishFingridLocked(id string, b *binding, s sample, payload map[string]any, online bool, seq uint64, now time.Time) {
	newSeq := b.lastSeq != seq
	if newSeq {
		b.fingridRetryAt = time.Time{}
		b.fingridRetryCount = 0
	}
	fresh := online && fingridRetryFresh(s, now)
	retry := !newSeq && fresh && !b.fingridRetryAt.IsZero() && !now.Before(b.fingridRetryAt)
	if !fresh {
		b.fingridRetryAt = time.Time{}
	}
	if !newSeq && !retry {
		return
	}
	b.lastSeq = seq
	b.fingridRetryAt = time.Time{}
	if online {
		if !fresh || !s.Observed.After(b.fingridEnd) {
			return
		}
	}
	err := h.publishLocked(id, b, payload, online)
	if online && !errors.Is(err, errMQTTBeforeSend) {
		// Success OR uncertain send: preserve dedupe even on refresh of binding.
		// A connect failure definitively precedes any MQTT PUBLISH, so don't
		// advance the delivered-or-possibly-delivered watermark in that case.
		b.fingridEnd = s.Observed
	}
	if err != nil {
		if online && errors.Is(err, errMQTTBeforeSend) && b.fingridRetryCount < len(fingridConnectRetryDelays) {
			due := time.Now().Add(fingridConnectRetryDelays[b.fingridRetryCount])
			if fingridRetryFresh(s, due) {
				b.fingridRetryAt = due
				b.fingridRetryCount++
			}
		}
		slog.Warn("MQTT telemetry/status publish failed")
	} else if !online {
		slog.Warn("upstream poll or mapping unavailable")
	}
}
