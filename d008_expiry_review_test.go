package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Paris CET: D at noon; owner contract is valid exactly through the end of
// today's HC at 06:00 D+1. Confirmed tomorrow color must not invalidate today.
func TestD008OptionalTomorrowMustNotInvalidateCurrent(t *testing.T) {
	clearTempoRate(t)
	now := tempoStamp(t, "2026-11-03T11:00:00Z")
	raw := strings.Replace(tempoSelectorFixture, "2027-01-01T00:00:00Z", "2026-11-04T05:00:00Z", 1)
	c := tempoConfigFixture(t, raw)
	f := &tempoFeed{}
	tr := &tempoTransport{now: now}
	client := &http.Client{Transport: tr}
	d, e := f.series(context.Background(), c, client, now)
	if e != nil || len(d.Periods) != 2 {
		t.Fatal("today valid contract baseline denied", e)
	}
	next := now.Add(time.Minute)
	tr.setNow(next)
	d, e = f.series(context.Background(), c, client, next)
	if e != nil {
		t.Fatalf("optional tomorrow invalidated correctly covered today: %v", e)
	}
	v, _ := d.sample(c, next)
	if len(d.Periods) != 2 || v.Values["current_value"] != .42 || v.Values["next_value"] != .22 || tr.count() != 2 {
		t.Fatal("valid today or shared request budget changed")
	}
	expiry := tempoStamp(t, "2026-11-04T05:00:00Z")
	tr.setNow(expiry)
	if _, e = f.series(context.Background(), c, client, expiry); e == nil {
		t.Fatal("contract expiry must deny all data")
	}
}

func TestD008OptionalTomorrowPartialCoverageAndExpiry(t *testing.T) {
	clearTempoRate(t)
	// Today remains valid, tomorrow's first HP interval would be only partially
	// covered. Omit tomorrow entirely rather than inventing a truncated price.
	now := tempoStamp(t, "2026-11-03T11:00:00Z")
	c := tempoConfigFixture(t, strings.Replace(tempoSelectorFixture, "2027-01-01T00:00:00Z", "2026-11-04T12:00:00Z", 1))
	tr := &tempoTransport{now: now}
	f := &tempoFeed{}
	client := &http.Client{Transport: tr}
	if _, e := f.series(context.Background(), c, client, now); e != nil {
		t.Fatal(e)
	}
	next := now.Add(time.Minute)
	tr.setNow(next)
	d, e := f.series(context.Background(), c, client, next)
	if e != nil || len(d.Periods) != 2 {
		t.Fatal("optional partial tomorrow invalidated today", e)
	}
	endToday := tempoStamp(t, "2026-11-04T05:00:00Z")
	if !d.Periods[1].End.Equal(endToday) {
		t.Fatal("out-of-contract optional interval leaked")
	}
	// The same partial interval becomes today's current; fail closed, even
	// when a cached color becomes available. There is no price after expiry.
	tr.setNow(endToday)
	if _, e = f.series(context.Background(), c, client, endToday); e == nil {
		t.Fatal("partially valid current was quoted")
	}
	count := tr.count()
	expiry := tempoStamp(t, "2026-11-04T12:00:00Z")
	tr.setNow(expiry)
	if _, e = f.series(context.Background(), c, client, expiry); e == nil || tr.count() != count {
		t.Fatal("expired configuration accessed source or returned data")
	}
}

func TestD008ExpiryInvalidatesPollStateAndSequence(t *testing.T) {
	clearTempoRate(t)
	now := tempoStamp(t, "2026-11-03T11:00:00Z")
	c := tempoConfigFixture(t, strings.Replace(tempoSelectorFixture, "2027-01-01T00:00:00Z", "2026-11-04T05:00:00Z", 1))
	tr := &tempoTransport{now: now}
	st := &pollState{tempo: &tempoFeed{}, client: &http.Client{Transport: tr}}
	rows, seq, e := st.tempoSamplesDue(context.Background(), c, now)
	if e != nil || len(rows) != 1 || rows[0].Values["has_current"] != true {
		t.Fatal("valid current not cached", e)
	}
	next := now.Add(time.Minute)
	tr.setNow(next)
	rows, seq2, e := st.tempoSamplesDue(context.Background(), c, next)
	if e != nil || len(rows) != 1 || seq2 != seq || rows[0].Values["current_value"] != .42 || tr.count() != 2 {
		t.Fatal("optional denied forecast changed current sample/sequence", e)
	}
	expiry := tempoStamp(t, "2026-11-04T05:00:00Z")
	tr.setNow(expiry)
	count := tr.count()
	rows, seq3, e := st.tempoSamplesDue(context.Background(), c, expiry)
	if e == nil || len(rows) != 0 || seq3 == seq2 || st.data != nil || tr.count() != count {
		t.Fatal("expired cached current retained")
	}
}
