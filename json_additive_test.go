package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestD025TimestampMap(t *testing.T) {
	now := ts("2026-12-28T00:15:00Z")
	c := base("http://127.0.0.1:1234")
	c.RecordMode = "timestamp_map"
	c.Metric = "power"
	c.SeriesType = "forecast"
	c.InputUnit = "W"
	c.RecordsPath = "/result/watts"
	c.StartPath = "/start"
	c.ValuePath = "/value"
	c.EndPath = ""
	c.DurationSeconds = 3600
	c.UnitPath = ""
	c.UnitValue = ""
	c.SuccessPath = ""
	c.SuccessValue = ""
	c.RootGuards = []responseGuard{{Path: "/message/code", Equals: json.RawMessage("0")}}
	c = mustConfig(t, c)
	body := `{"message":{"code":0},"result":{"watts":{"2026-12-28T01:00:00+00:00":900,"2026-12-28T00:00:00+00:00":0,"2026-12-28T03:00:00+00:00":1800}}}`
	d, e := normalize(c, decode(t, body), now)
	if e != nil {
		t.Fatal(e)
	}
	if d.Gaps != 1 || len(d.Periods) != 3 || d.Periods[0].Value != 0 || d.Periods[1].Value != 900 || !d.Periods[0].Start.Equal(ts("2026-12-28T00:00:00Z")) {
		t.Fatal(d)
	}
	for _, b := range []string{
		`{"message":{"code":0},"result":{"watts":{"2026-12-28T00:00:00Z":0,"2026-12-28T00:00:00Z":1}}}`,
		`{"message":{"code":0},"result":{"watts":{"2026-12-28T00:00:00Z":0,"2026-12-28T01:00:00+01:00":1}}}`,
		`{"message":{"code":0},"result":{"watts":{"2026-12-28T00:00:00Z":null}}}`,
		`{"message":{"code":1},"result":{"watts":{"2026-12-28T00:00:00Z":0}}}`,
	} {
		s := serveJSON(b)
		c.Endpoint = s.URL
		_, e = fetchSeries(context.Background(), c, makeHTTPClient(c), now)
		s.Close()
		if e == nil {
			t.Fatal("bad map accepted")
		}
	}
}
func TestD033RollingMinute(t *testing.T) {
	now := ts("2026-12-28T00:15:00Z")
	c := base("http://127.0.0.1:1234/regional/intensity/__from_utc__/fw48h/regionid/13")
	c.RollingFromUTC = true
	c.Metric = "carbon_intensity"
	c.SeriesType = "forecast"
	c.InputUnit = "gCO2/kWh"
	c.RecordsPath = "/data/data"
	c.StartPath = "/from"
	c.EndPath = "/to"
	c.ValuePath = "/intensity/forecast"
	c.UnitPath = ""
	c.UnitValue = ""
	c.SuccessPath = ""
	c.SuccessValue = ""
	c.TimestampMode = "iso_minute"
	c.RootGuards = []responseGuard{{Path: "/data/regionid", Equals: json.RawMessage("13")}}
	c = mustConfig(t, c)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/regional/intensity/2026-12-28T00:00Z/fw48h/regionid/13" || r.URL.RawQuery != "" {
			t.Error("bad dynamic path")
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"data":{"regionid":13,"data":[{"from":"2026-12-28T00:00Z","to":"2026-12-28T00:30Z","intensity":{"forecast":0}},{"from":"2026-12-28T00:30Z","to":"2026-12-28T01:00Z","intensity":{"forecast":80}}]}}`))
	}))
	defer srv.Close()
	c.Endpoint = srv.URL + "/regional/intensity/__from_utc__/fw48h/regionid/13"
	d, e := fetchSeries(context.Background(), c, makeHTTPClient(c), now)
	if e != nil || len(d.Periods) != 2 || d.Periods[0].Value != 0 {
		t.Fatalf("bad NESO data %v %+v", e, d)
	}
	for _, v := range []string{"2026-10-25T01:30", "2026-12-28T00:00:00Z"} {
		if _, e = timeValue(v, "iso_minute", time.UTC); e == nil {
			t.Fatal("ambiguous/nonmatching minute accepted")
		}
	}
	if _, e = timeValue("2026-12-28T00:00Z", "rfc3339", time.UTC); e == nil {
		t.Fatal("legacy timestamp semantics changed")
	}
}
func TestD035PenceAndWindow(t *testing.T) {
	c := base("http://127.0.0.1:1234/?page_size=200")
	c.InputUnit = "GBp/kWh"
	c.QueryWindow = &queryWindow{Mode: "rfc3339", StartOffsetDays: 0, EndOffsetDays: 2, StartParam: "period_from", EndParam: "period_to"}
	c.Timezone = "Europe/London"
	c.RootGuards = nil
	c = mustConfig(t, c)
	now := ts("2026-03-29T12:00:00Z")
	u, e := endpointFor(c, now)
	if e != nil || u.Query().Get("period_from") != "2026-03-29T00:00:00Z" || u.Query().Get("period_to") != "2026-03-30T23:00:00Z" || u.Query().Get("page_size") != "200" {
		t.Fatalf("bad DST period bounds %v %v", u, e)
	}
	unit, scale, _, e := unitConversion("price", "GBp/kWh")
	if e != nil || unit != "GBP/kWh" || math.Abs(-5*scale+.05) > 1e-9 {
		t.Fatal(unit, scale, e)
	}
	for _, q := range []*queryWindow{{Mode: "rfc3339", StartOffsetDays: 0, EndOffsetDays: 1, StartParam: "token", EndParam: "period_to"}, {Mode: "local_date", StartOffsetDays: 0, EndOffsetDays: 1, StartParam: "period_from", EndParam: "period_to"}} {
		bad := c
		bad.QueryWindow = q
		if bad.validate() == nil {
			t.Fatal("unsafe query param accepted")
		}
	}
	b := c
	b.Endpoint += "&period_from=static"
	if b.validate() == nil {
		t.Fatal("conflicting query accepted")
	}
	c.QueryWindow = &queryWindow{Mode: "local_date", StartOffsetDays: 0, EndOffsetDays: 1, StartParam: "date", EndParam: "last_date"}
	if e = c.validate(); e != nil {
		t.Fatal(e)
	}
	u, e = endpointFor(c, now)
	if e != nil || !strings.Contains(u.RawQuery, "last_date=2026-03-30") {
		t.Fatal(u, e)
	}
}
func TestD035CompletePageAndVAT(t *testing.T) {
	c := base("http://127.0.0.1:1234")
	c.InputUnit = "GBp/kWh"
	c.RecordsPath = "/results"
	c.StartPath = "/valid_from"
	c.EndPath = "/valid_to"
	c.ValuePath = "/value_inc_vat"
	c.UnitPath = ""
	c.UnitValue = ""
	c.SuccessPath = ""
	c.SuccessValue = ""
	c.RootGuards = []responseGuard{{Path: "/next", Equals: json.RawMessage("null")}}
	c.RecordGuards = []responseGuard{{Path: "/payment_method", Equals: json.RawMessage("null")}}
	c = mustConfig(t, c)
	now := ts("2026-12-28T00:15:00Z")
	fixture := `{"next":null,"results":[{"valid_from":"2026-12-28T00:30:00Z","valid_to":"2026-12-28T01:00:00Z","value_inc_vat":-5,"payment_method":null},{"valid_from":"2026-12-28T00:00:00Z","valid_to":"2026-12-28T00:30:00Z","value_inc_vat":0,"payment_method":null}]}`
	d, e := normalize(c, decode(t, fixture), now)
	if e != nil || d.Unit != "GBP/kWh" || d.Periods[0].Value != 0 || math.Abs(d.Periods[1].Value+.05) > 1e-9 {
		t.Fatal(d, e)
	}
	for _, s := range []string{strings.Replace(fixture, `"next":null`, `"next":"https://other.invalid/"`, 1), strings.Replace(fixture, `"next":null,`, "", 1), strings.Replace(fixture, `"payment_method":null`, `"payment_method":"DIRECT_DEBIT"`, 1)} {
		if _, e = normalize(c, decode(t, s), now); e == nil {
			t.Fatal("partial or ambiguous pricing accepted")
		}
	}
}
