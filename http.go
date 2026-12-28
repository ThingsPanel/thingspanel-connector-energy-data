package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxBody = 2 << 20

type pollError struct {
	reason     string
	retryAfter time.Duration
}

func (e *pollError) Error() string { return e.reason }
func blockedAddress(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}
func validPointer(p string) bool {
	if p == "" {
		return true
	}
	if !strings.HasPrefix(p, "/") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] == '~' {
			if i+1 >= len(p) || (p[i+1] != '0' && p[i+1] != '1') {
				return false
			}
			i++
		}
	}
	return true
}
func lookup(record any, path string) (any, bool) {
	cur := record
	if path == "" {
		return cur, true
	}
	for _, part := range strings.Split(path[1:], "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch x := cur.(type) {
		case map[string]any:
			var ok bool
			cur, ok = x[key]
			if !ok {
				return nil, false
			}
		case []any:
			if key == "" || (len(key) > 1 && key[0] == '0') {
				return nil, false
			}
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = x[i]
		default:
			return nil, false
		}
	}
	return cur, true
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func numeric(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		n, e := x.Float64()
		return n, e == nil && finite(n)
	case float64:
		return x, finite(x)
	case string:
		n, e := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return n, e == nil && finite(n)
	}
	return 0, false
}
func secret(voucher map[string]any, key string) string { v, _ := voucher[key].(string); return v }
func parseAllowCIDRs(raw string) ([]*net.IPNet, error) {
	var networks []*net.IPNet
	for _, v := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		_, n, err := net.ParseCIDR(v)
		if err != nil {
			return nil, errors.New("ENERGY_DATA_ALLOWED_CIDRS contains invalid CIDR")
		}
		bits, _ := n.Mask.Size()
		if bits == 0 {
			return nil, errors.New("ENERGY_DATA_ALLOWED_CIDRS may not include universal /0")
		}
		networks = append(networks, n)
	}
	return networks, nil
}
func destinationAllowed(ip net.IP, networks []*net.IPNet) bool {
	if blockedAddress(ip) {
		return false
	}
	if len(networks) == 0 {
		return true
	} // local standalone mock mode only
	for _, n := range networks {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
func makeHTTPClient(c energyConfig, networks ...*net.IPNet) *http.Client {
	dialer := &net.Dialer{Timeout: time.Duration(c.TimeoutSeconds) * time.Second}
	return &http.Client{
		Timeout: time.Duration(c.TimeoutSeconds) * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, errors.New("invalid endpoint address")
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil {
					return nil, errors.New("endpoint DNS failed")
				}
				for _, ip := range ips {
					if !destinationAllowed(ip.IP, networks) {
						return nil, errors.New("forbidden destination address")
					}
				}
				for _, ip := range ips {
					conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
					if e == nil {
						return conn, nil
					}
				}
				return nil, errors.New("endpoint connection failed")
			},
			MaxIdleConns: 4, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second,
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}
func fetch(ctx context.Context, client *http.Client, c energyConfig, u *url.URL, now time.Time) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("invalid HTTP request")
	}
	req.Header.Set("Accept", "application/json")
	switch c.Auth.Type {
	case "basic":
		req.SetBasicAuth(c.Auth.Username, c.Auth.Password)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+c.Auth.Token)
	case "header":
		req.Header.Set(c.Auth.HeaderName, c.Auth.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("Energy HTTP request failed (network/timeout/TLS)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		e := &pollError{reason: fmt.Sprintf("HTTP status %d", resp.StatusCode)}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			retry := strings.TrimSpace(resp.Header.Get("Retry-After"))
			if n, err := strconv.Atoi(retry); err == nil && n > 0 && n <= 86400 {
				e.retryAfter = time.Duration(n) * time.Second
			} else if t, err := http.ParseTime(retry); err == nil && t.After(now) {
				e.retryAfter = t.Sub(now)
			} else if reviewedD014Rate(c) {
				// D014 must also honor an explicit longer delta-seconds value.
				// Saturate only beyond Go's representable duration, not to 24h.
				digits := retry != "" && strings.IndexFunc(retry, func(r rune) bool { return r < '0' || r > '9' }) == -1
				if digits {
					if n, err := strconv.ParseUint(retry, 10, 64); err == nil && n > 0 && n <= uint64(math.MaxInt64)/uint64(time.Second) {
						e.retryAfter = time.Duration(n) * time.Second
					} else if err != nil || n > uint64(math.MaxInt64)/uint64(time.Second) {
						e.retryAfter = time.Duration(math.MaxInt64)
					}
				}
			}
		}
		return nil, e
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return nil, errors.New("response read/size limit")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var doc any
	if c.RecordMode == "timestamp_map" {
		doc, err = decodeUniqueJSON(dec, 0)
	} else {
		err = dec.Decode(&doc)
	}
	if err != nil {
		return nil, errors.New("invalid JSON response")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("trailing JSON response data")
	}
	return doc, nil
}

// Timestamp-keyed objects must not silently overwrite duplicate keys.
func decodeUniqueJSON(dec *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("JSON nesting limit")
	}
	tok, e := dec.Token()
	if e != nil {
		return nil, e
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		m := map[string]any{}
		for dec.More() {
			key, e := dec.Token()
			if e != nil {
				return nil, e
			}
			k, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid JSON key")
			}
			if _, seen := m[k]; seen {
				return nil, errors.New("duplicate JSON key")
			}
			v, e := decodeUniqueJSON(dec, depth+1)
			if e != nil {
				return nil, e
			}
			m[k] = v
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim('}') {
			return nil, errors.New("invalid JSON object")
		}
		return m, nil
	case '[':
		var a []any
		for dec.More() {
			v, e := decodeUniqueJSON(dec, depth+1)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim(']') {
			return nil, errors.New("invalid JSON array")
		}
		return a, nil
	default:
		return nil, errors.New("invalid JSON delimiter")
	}
}
