// Package outbound builds the HTTP clients NaviDock uses to contact
// user-given addresses: link status checks (M1d) and theme imports (M2d).
//
// Rules (ADR 0007, ADR 0011): no proxy, so the address check applies to the
// real target; link-local and cloud-metadata addresses (also through NAT64)
// are refused after DNS resolution, right before every connection, including
// the ones made for redirects; TLS 1.2 or newer; every phase has a timeout.
// Importers may also refuse local addresses after a public one
// (NoLocalAfterPublic, #26).
package outbound

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"syscall"
	"time"
)

// ErrBlocked means the destination address is not allowed.
var ErrBlocked = errors.New("destination address is not allowed")

// Options configures a client.
type Options struct {
	// Timeout bounds connecting, the TLS handshake and waiting for headers.
	Timeout time.Duration
	// HeaderTimeout, when longer than Timeout, bounds waiting for headers
	// instead: an upstream that answers only once a slow operation is done
	// (a card action, ADR 0043).
	HeaderTimeout time.Duration
	// InsecureTLS skips certificate verification (per-card opt-in, ADR 0007).
	InsecureTLS bool
	// InsecureTLSFor, when set with InsecureTLS, limits skipping to the
	// requests whose URL it accepts (e.g. a connection's origin, ADR 0023);
	// every other request and redirect hop is verified.
	InsecureTLSFor func(*url.URL) bool
	// MaxRedirects is how many redirects to follow (to http/https only);
	// 0 returns the redirect response itself.
	MaxRedirects int
	// NoLocalAfterPublic refuses loopback, private and CGNAT addresses once
	// the client has connected to a public one, so a site on the internet
	// cannot redirect the request into the user's own network (M2d). The
	// client then belongs to a single fetch.
	NoLocalAfterPublic bool
}

// NewClient returns a client that follows the rules above.
func NewClient(o Options) *http.Client {
	dialer := &net.Dialer{Timeout: o.Timeout, Control: control}
	header := max(o.Timeout, o.HeaderTimeout)
	if o.NoLocalAfterPublic {
		dialer.Control = noLocalAfterPublic(new(atomic.Bool))
	}
	// Transports made here share the dialer, so the NoLocalAfterPublic state
	// covers every hop whichever transport sends it.
	newTransport := func(insecure bool) *http.Transport {
		return &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   o.Timeout,
			ResponseHeaderTimeout: header,
			MaxIdleConnsPerHost:   1,
			IdleConnTimeout:       90 * time.Second,
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				RootCAs:            rootsForTest.Load(),
				InsecureSkipVerify: insecure, //nolint:gosec // per-card opt-in, off by default (ADR 0007)
			},
			// The NoLocalAfterPublic check runs on new connections only, so a
			// redirect back to an earlier host must not reuse a pooled one.
			DisableKeepAlives: o.NoLocalAfterPublic,
		}
	}
	var transport http.RoundTripper = newTransport(o.InsecureTLS)
	if o.InsecureTLS && o.InsecureTLSFor != nil {
		transport = tlsSwitch{strict: newTransport(false), insecure: newTransport(true), use: o.InsecureTLSFor}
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

// noLocalAfterPublic is control plus the NoLocalAfterPublic rule; sawPublic
// is shared by every connection of one client.
func noLocalAfterPublic(sawPublic *atomic.Bool) func(string, string, syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		if err := control(network, address, c); err != nil {
			return err
		}
		host, _, _ := net.SplitHostPort(address)
		if !local(net.ParseIP(host)) || isPublicForTest(address) {
			sawPublic.Store(true)
		} else if sawPublic.Load() {
			return fmt.Errorf("%w: %s after a public address", ErrBlocked, host)
		}
		return nil
	}
}

// tlsSwitch sends a request through the insecure transport only when use
// accepts its URL.
type tlsSwitch struct {
	strict, insecure *http.Transport
	use              func(*url.URL) bool
}

func (t tlsSwitch) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.use(r.URL) {
		return t.insecure.RoundTrip(r)
	}
	return t.strict.RoundTrip(r)
}

// CloseIdleConnections lets http.Client.CloseIdleConnections reach both.
func (t tlsSwitch) CloseIdleConnections() {
	t.strict.CloseIdleConnections()
	t.insecure.CloseIdleConnections()
}
