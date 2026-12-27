package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type providerManifestEntry struct {
	Task    string `json:"task_id"`
	Region  string `json:"region"`
	Config  string `json:"config"`
	Fixture string `json:"fixture"`
	Status  string `json:"status"`
	Hash    string `json:"sha256"`
}
type providerFixture struct {
	Now       string          `json:"now"`
	Synthetic bool            `json:"synthetic"`
	Response  json.RawMessage `json:"response"`
}

func loadProviders(t *testing.T) []providerManifestEntry {
	t.Helper()
	b, e := os.ReadFile("provider-configs/v1/manifest.json")
	if e != nil {
		t.Fatal(e)
	}
	var list []providerManifestEntry
	if e = json.Unmarshal(b, &list); e != nil || len(list) != 22 {
		t.Fatal("invalid manifest", e, len(list))
	}
	return list
}
func loadProvider(t *testing.T, entry providerManifestEntry) (map[string]any, providerFixture) {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("provider-configs/v1", entry.Config))
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(b)
	if hex.EncodeToString(digest[:]) != entry.Hash {
		t.Fatalf("config hash mismatch %s", entry.Config)
	}
	var v map[string]any
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	b, e = os.ReadFile(filepath.Join("provider-configs/v1", entry.Fixture))
	if e != nil {
		t.Fatal(e)
	}
	var f providerFixture
	if e = json.Unmarshal(b, &f); e != nil || !f.Synthetic {
		t.Fatal("invalid fixture", e)
	}
	return v, f
}
func resetProcessRates() {
	processLimiter.mu.Lock()
	processLimiter.groups = map[string]limiterRecord{}
	processLimiter.mu.Unlock()
}
func TestProviderFixturesAndActualDecoder(t *testing.T) {
	entries := loadProviders(t)
	for _, entry := range entries {
		t.Run(entry.Task+"/"+entry.Region, func(t *testing.T) {
			v, f := loadProvider(t, entry)
			now := ts(f.Now)
			if entry.Task == "D024" {
				if _, e := parseConfig(v); e == nil {
					t.Fatal("missing actual API key accepted")
				}
				v["auth_type"] = "none"
				if _, e := parseConfig(v); e == nil {
					t.Fatal("required API key bypassed")
				}
				delete(v, "auth_type")
				v["auth_header_name"] = "wrong"
				v["auth_token"] = "fixture-token"
				if _, e := parseConfig(v); e == nil {
					t.Fatal("required auth header bypassed")
				}
				delete(v, "auth_header_name")
			}
			c, e := parseConfig(v)
			if e != nil {
				t.Fatal(e)
			}
			if strings.HasPrefix(entry.Status, "blocked") && entry.Task != "D024" && !strings.HasPrefix(c.Endpoint, "http://127.0.0.1:") {
				t.Fatal("restricted provider config callable in production")
			}
			resetProcessRates()
			originalURL, _ := url.Parse(c.Endpoint)
			var hit atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hit.Add(1)
				if r.Method != "GET" {
					t.Error("non-read-only request")
					w.WriteHeader(405)
					return
				}
				if entry.Task == "D024" && r.Header.Get("x-api-key") != "fixture-token" {
					t.Error("fixture key not passed")
					w.WriteHeader(401)
					return
				}
				if entry.Task == "D014" && r.URL.Query().Get("bzn") != entry.Region {
					t.Error("bidding zone query lost")
				}
				if entry.Task == "D012" && !strings.Contains(r.URL.Query().Get("filter"), entry.Region) {
					t.Error("area filter lost")
				}
				if c.QueryWindow != nil && (r.URL.Query().Get("start") == "" || r.URL.Query().Get("end") == "") {
					t.Error("dynamic query window missing")
				}
				fmt.Fprint(w, string(f.Response))
			}))
			defer s.Close()
			c.Endpoint = s.URL
			if originalURL.RawQuery != "" {
				c.Endpoint += "?" + originalURL.RawQuery
			}
			d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
			if e != nil {
				t.Fatal(e)
			}
			if hit.Load() != 1 {
				t.Fatal("unexpected request count")
			}
			m, _ := d.sample(c, now)
			if m.Values["attribution"] == nil || m.Values["data_license"] == nil || m.Values["region"] != entry.Region {
				t.Fatal("missing provenance/region")
			}
			if entry.Task == "D024" {
				if len(d.Periods) != 1 || d.Unit != "gCO2/kWh" || m.Values["has_current"] != false || m.Values["latest_completed_value"] != 0.0 {
					t.Fatal("measured latest completed interval wrong", m.Values)
				}
			} else {
				expect := map[string]float64{"D003": -.05, "D012": 120, "D013": -.4, "D014": -.05}[entry.Task]
				units := map[string]string{"D003": "EUR/kWh", "D012": "gCO2/kWh", "D013": "DKK/kWh", "D014": "EUR/kWh"}
				if len(d.Periods) != 2 || d.Unit != units[entry.Task] || m.Values["current_value"] != 0.0 || m.Values["next_value"] != expect || d.Periods[0].End != d.Periods[1].Start {
					t.Fatal("wrong decoded series", d, m.Values)
				}
			}
			// A second configuration's upstream request in the same provider group is suppressed.
			alias := c
			alias.SourceID += "x"
			_, e = fetchSeries(context.Background(), alias, makeHTTPClient(alias), now.Add(time.Second))
			if e == nil || hit.Load() != 1 {
				t.Fatal("shared provider gap did not suppress second request")
			}
		})
	}
}
func TestProviderGuardWrongRegionsLicensesAndShape(t *testing.T) {
	for _, entry := range loadProviders(t) {
		v, f := loadProvider(t, entry)
		if entry.Task == "D024" {
			v["auth_token"] = "fixture-token"
		}
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		doc := decode(t, string(f.Response)).(map[string]any)
		switch entry.Task {
		case "D003":
			doc["data"].([]any)[0].(map[string]any)["unit"] = "EUR/kWh"
		case "D012", "D013":
			doc["records"].([]any)[0].(map[string]any)["PriceArea"] = "OTHER"
		case "D014":
			doc["license_info"] = "Private and internal use only"
		case "D024":
			doc["datasetId"] = json.Number("266")
		}
		if _, e := normalize(c, doc, ts(f.Now)); e == nil {
			t.Fatal("wrong provider data silently accepted", entry.Task, entry.Region)
		}
		if entry.Task == "D014" {
			doc = decode(t, string(f.Response)).(map[string]any)
			doc["price"] = []any{json.Number("1")}
			if _, e := normalize(c, doc, ts(f.Now)); e == nil {
				t.Fatal("parallel array mismatch accepted")
			}
			doc = decode(t, string(f.Response)).(map[string]any)
			doc["price"] = []any{nil, json.Number("0")}
			if _, e := normalize(c, doc, ts(f.Now)); e == nil {
				t.Fatal("null price accepted")
			}
		}
		if entry.Task == "D024" {
			doc = decode(t, string(f.Response)).(map[string]any)
			delete(doc, "endTime")
			if _, e := normalize(c, doc, ts(f.Now)); e == nil {
				t.Fatal("latest timestamp missing accepted")
			}
		}
	}
}
func TestProviderDayWindowDSTAndMissingPeriod(t *testing.T) {
	c := base("https://example.invalid/data")
	c.MarketTimezone = "Europe/Vienna"
	c.RecordMode = "array"
	c.QueryWindow = &queryWindow{Mode: "unix_ms", StartOffsetDays: 0, EndOffsetDays: 1}
	c = mustConfig(t, c)
	u, e := endpointFor(c, ts("2026-03-29T12:00:00Z"))
	if e != nil {
		t.Fatal(e)
	}
	if u.Query().Get("start") != fmt.Sprint(ts("2026-03-28T23:00:00Z").UnixMilli()) || u.Query().Get("end") != fmt.Sprint(ts("2026-03-29T22:00:00Z").UnixMilli()) {
		t.Fatal("spring 23-hour day wrong", u)
	}
	u, e = endpointFor(c, ts("2026-10-25T12:00:00Z"))
	if e != nil {
		t.Fatal(e)
	}
	if u.Query().Get("start") != fmt.Sprint(ts("2026-10-24T22:00:00Z").UnixMilli()) || u.Query().Get("end") != fmt.Sprint(ts("2026-10-25T23:00:00Z").UnixMilli()) {
		t.Fatal("fall 25-hour day wrong", u)
	}
	c.QueryWindow.Mode = "local_date"
	u, e = endpointFor(c, ts("2026-10-25T23:30:00Z"))
	if e != nil || u.Query().Get("start") != "2026-10-26" || u.Query().Get("end") != "2026-10-27" {
		t.Fatal("local midnight calendar window wrong", u, e)
	}
	// Parallel arrays with one missing 15-minute interval: do not expand the previous price to fill the gap.
	for _, entry := range loadProviders(t) {
		if entry.Task == "D014" {
			v, f := loadProvider(t, entry)
			c, e := parseConfig(v)
			if e != nil {
				t.Fatal(e)
			}
			doc := decode(t, string(f.Response)).(map[string]any)
			doc["unix_seconds"] = []any{json.Number(fmt.Sprint(ts("2026-10-25T00:45:00Z").Unix())), json.Number(fmt.Sprint(ts("2026-10-25T01:15:00Z").Unix()))}
			d, e := normalize(c, doc, ts(f.Now))
			if e != nil || d.Gaps != 1 {
				t.Fatal("missing interval not marked")
			}
			s, _ := d.sample(c, ts("2026-10-25T01:05:00Z"))
			if s.Values["has_current"] != false || s.Values["current_value"] != nil {
				t.Fatal("gap turned into a valid price")
			}
			break
		}
	}
}
func TestProviderRetryAfterSharedRate(t *testing.T) {
	resetProcessRates()
	var hit atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit.Add(1)
		w.Header().Set("Retry-After", "1800")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := base(srv.URL)
	c.RateGroup = "shared-retry"
	c.MinRequestGapSeconds = 60
	c = mustConfig(t, c)
	now := time.Now()
	if _, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now); e == nil {
		t.Fatal("rate limit not propagated")
	}
	c.SourceID = "other-region"
	if _, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now.Add(time.Minute)); e == nil || hit.Load() != 1 {
		t.Fatal("global Retry-After ignored")
	}
}
