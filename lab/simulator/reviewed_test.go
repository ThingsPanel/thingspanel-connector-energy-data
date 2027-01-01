package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReviewedFixtureExactHostsAndDynamicContracts(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 2, 0, 0, time.UTC)
	dir := t.TempDir()
	phase := filepath.Join(dir, "reviewed-phase")
	if e := os.WriteFile(phase, []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	h := reviewedFixtureHandler(dir, func() time.Time { return now }, tempoFixtureHandler(func() time.Time { return now }))
	get := func(raw string, code int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, raw, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("unexpected response %d", w.Code)
		}
		if code != 200 {
			return nil
		}
		var b map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &b); e != nil {
			t.Fatal(e)
		}
		return b
	}
	for _, zone := range []string{"DK1", "DK2"} {
		q := url.Values{"start": {"now"}, "startOffset": {"-PT15M"}, "filter": {`{"PriceArea":["` + zone + `"]}`}}
		d := get("https://api.energidataservice.dk/dataset/CO2EmisProg?"+q.Encode(), 200)
		rows := d["records"].([]any)
		if len(rows) != 24 || d["total"] != float64(24) {
			t.Fatal("invalid D012 fixture")
		}
		row := rows[0].(map[string]any)
		if row["PriceArea"] != zone || row["Minutes5UTC"] != "2026-12-31T10:00:00" {
			t.Fatal("wrong region/cadence")
		}
		q.Add("filter", q.Get("filter"))
		get("https://api.energidataservice.dk/dataset/CO2EmisProg?"+q.Encode(), 400)
	}
	price := "https://api.energy-charts.info/price?bzn=DE-LU&start=2026-12-31&end=2027-01-01"
	if d := get(price, 200); d["license_info"] == reviewedLicense {
		t.Fatal("invalid phase accidentally approved")
	}
	if e := os.WriteFile(phase, []byte("valid"), 0600); e != nil {
		t.Fatal(e)
	}
	if d := get(price, 200); d["license_info"] != reviewedLicense || len(d["price"].([]any)) != 12 || d["price"].([]any)[0] != float64(-125) {
		t.Fatal("bad D014 fixture")
	}
	get(price+"&bzn=DE-LU", 400)
	get("https://api.energy-charts.info/price?bzn=GB&start=2026-12-31&end=2027-01-01", 400)
	get("https://not-the-fixture.invalid/price", 403)
	get("https://www.calendrier-tempo.fr/api/today", 200)
}
