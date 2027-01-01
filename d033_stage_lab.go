// This source file exists ONLY in a local, non-release diagnostic overlay.
package main

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

const d033DiagnosticPort uint16 = 18763
const d033DiagnosticPath = "/d033-stage-v1"

var d033DiagnosticLabels = [...]string{
	"startup", "sample-mapped", "sample-unavailable", "publish-enter",
	"broker-or-token-missing", "connect-attempt", "connect-timeout",
	"connect-not-authorized", "connect-failed", "connect-ok", "telemetry-send",
	"telemetry-uncertain", "telemetry-puback", "status-send", "status-uncertain", "status-puback",
}

type d033StageSnapshot struct{ bits atomic.Uint32 }

var d033DiagnosticState d033StageSnapshot

func (s *d033StageSnapshot) mark(label string) {
	for n, name := range d033DiagnosticLabels {
		if label != name {
			continue
		}
		bit := uint32(1) << uint(n)
		for {
			prev := s.bits.Load()
			if prev&bit != 0 || s.bits.CompareAndSwap(prev, prev|bit) {
				return
			}
		}
	}
	// Unknown labels are never stored or exposed.
}

func (s *d033StageSnapshot) serve(w http.ResponseWriter, r *http.Request, host string) {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || remote != "127.0.0.1" || r.Host != host ||
		r.Method != http.MethodGet || r.URL.Path != d033DiagnosticPath ||
		r.URL.EscapedPath() != d033DiagnosticPath || r.URL.RawQuery != "" || r.URL.ForceQuery ||
		r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	bits := s.bits.Load()
	fmt.Fprintln(w, "D033-STAGE-V1")
	for n, label := range d033DiagnosticLabels {
		value := "not-seen"
		if bits&(uint32(1)<<uint(n)) != 0 {
			value = "seen"
		}
		fmt.Fprintf(w, "%s=%s\n", label, value)
	}
}

func startD033Diagnostic(s *d033StageSnapshot, port uint16) (net.Listener, *http.Server, error) {
	// Hardcoded IPv4 loopback, never wildcard, never caller-controlled host.
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return nil, nil, err
	}
	host := ln.Addr().String()
	srv := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, host) }),
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second,
		IdleTimeout: 2 * time.Second, MaxHeaderBytes: 1024,
	}
	srv.SetKeepAlivesEnabled(false)
	s.mark("startup")
	go func() { _ = srv.Serve(ln) }()
	return ln, srv, nil
}
