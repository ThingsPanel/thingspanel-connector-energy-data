// Explicit ephemeral trust for local fixture smoke only. Production retains OS CA trust.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestLabTLSFixtureProbe(t *testing.T) {
	voucher, ca, out := os.Getenv("P014_TEST_VOUCHER"), os.Getenv("P014_TEST_CA"), os.Getenv("P014_TEST_OUT")
	if voucher == "" || ca == "" || out == "" {
		t.Skip("only through lab/test_local.py")
	}
	b, err := os.ReadFile(voucher)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	c, err := parseConfig(v)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := parseAllowCIDRs("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	client := makeHTTPClient(c, allowed...)
	defer client.CloseIdleConnections()
	now := time.Now()
	if _, err = fetchSeries(context.Background(), c, client, now); err == nil {
		t.Fatal("untrusted synthetic TLS unexpectedly succeeded")
	}
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(ca)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("invalid ephemeral fixture CA")
	}
	client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	data, err := fetchSeries(context.Background(), c, client, now)
	if err != nil {
		t.Fatal(err)
	}
	sample, _ := data.sample(c, now)
	b, err = json.Marshal(sample.Values)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(out, b, 0600); err != nil {
		t.Fatal(err)
	}
}
