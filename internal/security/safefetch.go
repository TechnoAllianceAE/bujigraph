package security

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// SafeFetch performs an HTTP GET with strict SSRF protections:
//   - HTTPS-or-HTTP only (no file://, ftp://, gopher://, ...)
//   - Blocks private/loopback/link-local/multicast IPv4 + IPv6
//   - Validates IP at connect time via Dialer.Control, so DNS rebinding cannot
//     swap a public IP returned during validation for a private one during
//     connection (matches graphify v0.5.4 behavior using Go primitives).
//   - 30s total timeout, 10MB body cap.
func SafeFetch(ctx context.Context, rawURL string) ([]byte, error) {
	if err := ValidateURL(rawURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	d := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 0,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return fmt.Errorf("dialer: address %q is not an IP", host)
			}
			if isBlocked(ip) {
				return fmt.Errorf("dialer: blocked IP %s", ip)
			}
			return nil
		},
	}
	tr := &http.Transport{
		DialContext:           d.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ResponseHeaderTimeout: 15 * time.Second,
		DisableKeepAlives:     true,
	}
	client := &http.Client{Transport: tr, Timeout: 30 * time.Second}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "bujigraph/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 10<<20))
}

// ValidateURL enforces scheme allowlist + resolves the host and rejects any
// resolved IP that is private/loopback/link-local/multicast/unspecified. Note:
// dialer.Control re-checks at connect time, so this only fast-fails obviously
// invalid URLs without a network round trip.
func ValidateURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("scheme %q not allowed", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if isBlocked(ip) {
			return fmt.Errorf("blocked IP %s", ip)
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), host)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", host, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("no addresses for %s", host)
	}
	for _, a := range ips {
		if isBlocked(a.IP) {
			return fmt.Errorf("resolved %s → blocked IP %s", host, a.IP)
		}
	}
	return nil
}

func isBlocked(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		ip.IsInterfaceLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		// 100.64.0.0/10 — Carrier-grade NAT
		if v4[0] == 100 && v4[1]&0xC0 == 64 {
			return true
		}
		// 169.254.0.0/16 already caught by IsLinkLocalUnicast
		// 0.0.0.0/8
		if v4[0] == 0 {
			return true
		}
	}
	// IPv6 ULA fc00::/7
	if len(ip) == net.IPv6len && ip[0]&0xfe == 0xfc {
		return true
	}
	return false
}
