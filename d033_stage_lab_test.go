package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestD033LoopbackDiagnostic(t *testing.T) {
	s := &d033StageSnapshot{}
	ln, srv, err := startD033Diagnostic(s, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	address := ln.Addr().(*net.TCPAddr)
	if address.IP.String() != "127.0.0.1" {
		t.Fatal("not exact IPv4 loopback")
	}
	var workers sync.WaitGroup
	for i := 0; i < 100; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			s.mark("connect-ok")
			s.mark("telemetry-puback")
			s.mark("private-unknown-value")
		}()
	}
	workers.Wait()
	c := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Second}
	defer c.CloseIdleConnections()
	get := func(method, path, host string) (int, string) {
		req, err := http.NewRequest(method, "http://"+address.String()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(raw)
	}
	status, body := get("GET", d033DiagnosticPath, "")
	if status != 200 {
		t.Fatal("loopback status", status)
	}
	got := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(got) != len(d033DiagnosticLabels)+1 || got[0] != "D033-STAGE-V1" {
		t.Fatal("bad fixed snapshot")
	}
	for i, label := range d033DiagnosticLabels {
		want := "not-seen"
		if label == "startup" || label == "connect-ok" || label == "telemetry-puback" {
			want = "seen"
		}
		if got[i+1] != label+"="+want {
			t.Fatal("unexpected label")
		}
	}
	if strings.Contains(body, "private-unknown-value") {
		t.Fatal("arbitrary data emitted")
	}
	for _, tc := range [][3]string{{"POST", d033DiagnosticPath, ""}, {"HEAD", d033DiagnosticPath, ""}, {"GET", "/different", ""}, {"GET", d033DiagnosticPath + "?x=1", ""}, {"GET", d033DiagnosticPath, "untrusted"}, {"GET", "/%64" + "033-stage-v1", ""}} {
		status, body = get(tc[0], tc[1], tc[2])
		if status != 404 || body != "" {
			t.Fatal("non-exact request accepted")
		}
	}
}

// Run only in the disposable Linux container explicitly selected by the
// reviewer; never probe an arbitrary workstation interface or shared service.
func TestD033DiagnosticRejectOtherInterface(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("TP819_ISOLATED_LOOPBACK_TEST") != "1" {
		t.Skip("requires isolated Linux container")
	}
	s := &d033StageSnapshot{}
	ln, srv, err := startD033Diagnostic(s, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	address := ln.Addr().(*net.TCPAddr)
	if address.IP.String() != "127.0.0.1" {
		t.Fatal("not exact IPv4 loopback")
	}
	// Exercise the actual BusyBox wget dialect in this Alpine container.
	raw, e := exec.Command("/bin/busybox", "wget", "-q", "-T", "3", "-Y", "off", "-O", "-", "http://"+address.String()+d033DiagnosticPath).Output()
	if e != nil {
		t.Fatal("loopback BusyBox wget failed", e)
	}
	if !strings.HasPrefix(string(raw), "D033-STAGE-V1\nstartup=seen\n") {
		t.Fatal("wrong fixed snapshot")
	}
	// Non-loopback IPv4 addresses owned by THIS host only. Do not probe any
	// external address. Must fail because listener is bound to loopback.
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range addrs {
		var ip net.IP
		switch x := a.(type) {
		case *net.IPNet:
			ip = x.IP
		case *net.IPAddr:
			ip = x.IP
		}
		if ip == nil || ip.To4() == nil || ip.IsLoopback() || ip.IsUnspecified() {
			continue
		}
		n++
		conn, e := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(address.Port)), time.Second)
		if e == nil {
			conn.Close()
			t.Fatal("listener reachable from non-loopback")
		}
	}
	if n == 0 {
		t.Fatal("isolated Linux container has no nonloopback IPv4 test interface")
	} else {
		t.Logf("nonloopback local addresses rejected: %d", n)
	}
}
