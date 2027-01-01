package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func main() {
	probe := flag.String("probe-config", "", "Local/configured provider read-only probe (voucher JSON file)")
	flag.Parse()
	info := sdk.FromEnv()
	if *probe == "" && (info.ServiceIdentifier == "" || info.InstanceID == "") {
		slog.Error("CONNECTOR_SERVICE_IDENTIFIER and CONNECTOR_INSTANCE_ID are required")
		os.Exit(1)
	}
	allowed, err := parseAllowCIDRs(os.Getenv("ENERGY_DATA_ALLOWED_CIDRS"))
	if err != nil || (info.BackendURL != "" && len(allowed) == 0) {
		slog.Error("ENERGY_DATA_ALLOWED_CIDRS is required for managed mode and must contain explicit valid device/API network CIDRs")
		os.Exit(1)
	}
	if len(allowed) == 0 {
		allowed, _ = parseAllowCIDRs("127.0.0.0/8,::1/128")
	}
	if *probe != "" {
		if err := runProbe(*probe, allowed); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		return
	}
	// Local diagnostic build only; do not modify the stock Agent or its log policy.
	_, diagnostic, diagnosticErr := startD033Diagnostic(&d033DiagnosticState, d033DiagnosticPort)
	if diagnosticErr != nil {
		os.Exit(1) // preflight cannot observe this diagnostic build
	}
	defer diagnostic.Close()
	h := newHandler(info)
	h.allowedCIDRs = allowed
	server := sdk.NewServer(info, h)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go h.runTelemetry(ctx)
	go startReconciliation(ctx, server.Platform(), h)
	if err := server.Run(ctx); err != nil {
		slog.Error("connector stopped", "error", err)
		os.Exit(1)
	}
}

// Probe intentionally does not include response credentials or source endpoint in error strings.
func runProbe(path string, allowed []*net.IPNet) error {
	f, e := os.Open(path)
	if e != nil {
		return errors.New("unable to read probe voucher")
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 32768))
	var v map[string]any
	if e = d.Decode(&v); e != nil {
		return errors.New("invalid probe voucher")
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("probe voucher must be one object")
	}
	c, e := parseConfig(v)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()
	client := makeHTTPClient(c, allowed...)
	defer client.CloseIdleConnections()
	now := time.Now()
	s, e := fetchSeries(ctx, c, client, now)
	if e != nil {
		return e
	}
	one, _ := s.sample(c, now)
	out := map[string]any{"remote_id": one.ID, "values": one.Values}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
