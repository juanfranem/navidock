// Package outbound builds the HTTP clients NaviDock uses to contact
// user-given addresses: link status checks (M1d) and theme imports (M2d).
//
// Rules (ADR 0007, ADR 0011): no proxy, so the address check applies to the
// real target; link-local and cloud-metadata addresses (also through NAT64)
// are refused after DNS resolution, right before every connection, including
// the ones made for redirects; TLS 1.2 or newer; every phase has a timeout.
package outbound

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

// ErrBlocked means the destination address is not allowed.
var ErrBlocked = errors.New("destination address is not allowed")

// Options configures a client.
type Options struct {
	// Timeout bounds connecting, the TLS handshake and waiting for headers.
	Timeout time.Duration
	// InsecureTLS skips certificate verification (per-card opt-in, ADR 0007).
	InsecureTLS bool
	// MaxRedirects is how many redirects to follow (to http/https only);
	// 0 returns the redirect response itself.
	MaxRedirects int
}

// NewClient returns a client that follows the rules above.
func NewClient(o Options) *http.Client {
	dialer := &net.Dialer{Timeout: o.Timeout, Control: control}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   o.Timeout,
		ResponseHeaderTimeout: o.Timeout,
		MaxIdleConnsPerHost:   1,
		IdleConnTimeout:       90 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: o.InsecureTLS, //nolint:gosec // per-card opt-in, off by default (ADR 0007)
		},
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > o.MaxRedirects {
				return http.ErrUseLastResponse
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to %s: %w", req.URL.Scheme, ErrBlocked)
			}
			return nil
		},
	}
}

// control runs after DNS resolution, right before each connection, so a
// name that resolves (or re-resolves) to a blocked address is refused.
func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("%w: %s", ErrBlocked, host)
	}
	if blocked(ip) {
		return fmt.Errorf("%w: %s", ErrBlocked, ip)
	}
	return nil
}
