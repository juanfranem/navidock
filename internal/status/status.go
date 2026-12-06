// Package status checks whether a link card's URL is reachable (M1d).
//
// Security rules (ADR 0007): only URLs already stored in the config are
// checked (callers pass them by card id), redirects are not followed, bodies
// are never read, every check has a timeout, at most four run at once,
// results are cached, TLS is verified unless the card opts out, and
// link-local / cloud-metadata addresses (also via NAT64) are refused after
// DNS resolution.
package status

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"
)

// States of a Result.
const (
	Up   = "up"
	Down = "down"
)

const (
	defaultTimeout = 5 * time.Second
	cacheTTL       = 30 * time.Second
	maxConcurrent  = 4
)

// Target is what to check: the stored URL and its TLS option.
type Target struct {
	URL         string
	InsecureTLS bool
}

// Result is the outcome of one check, as served by GET /api/status.
type Result struct {
	State     string    `json:"state"`
	Code      int       `json:"code,omitempty"`
	LatencyMs int64     `json:"latencyMs"`
	CheckedAt time.Time `json:"checkedAt"`
}

// Checker runs and caches checks. The zero value is not usable; use New.
type Checker struct {
	secure, insecure *http.Client
	userAgent        string
	timeout          time.Duration
	now              func() time.Time
	sem              chan struct{}

	mu       sync.Mutex
	cache    map[string]entry // by card id
	inflight map[string]*call // by card id + target
}

type entry struct {
	target Target
	result Result
	at     time.Time
}

type call struct {
	done   chan struct{}
	result Result
}

// New returns a Checker that identifies itself with userAgent.
func New(userAgent string) *Checker {
	return &Checker{
		secure:    newClient(false),
		insecure:  newClient(true),
		userAgent: userAgent,
		timeout:   defaultTimeout,
		now:       time.Now,
		sem:       make(chan struct{}, maxConcurrent),
		cache:     map[string]entry{},
		inflight:  map[string]*call{},
	}
}

func newClient(insecureTLS bool) *http.Client {
	dialer := &net.Dialer{Timeout: defaultTimeout, Control: control}
	transport := &http.Transport{
		// No proxy: the destination rule must apply to the real target.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   defaultTimeout,
		ResponseHeaderTimeout: defaultTimeout,
		MaxIdleConnsPerHost:   1,
		IdleConnTimeout:       90 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			// The card owner opted out of verification for a self-signed
			// homelab certificate (ADR 0007, S1).
			InsecureSkipVerify: insecureTLS, //nolint:gosec // per-card opt-in, off by default
		},
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

var errBlocked = errors.New("destination address is not allowed")

// control runs after DNS resolution, right before each connection, so a
// name that resolves (or re-resolves) to a blocked address is refused.
func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("%w: %s", errBlocked, host)
	}
	if blocked(ip) {
		return fmt.Errorf("%w: %s", errBlocked, ip)
	}
	return nil
}

var (
	// awsIPv6Metadata is the EC2 instance metadata service's IPv6 address.
	// 169.254.0.0/16 and fe80::/10 are covered by IsLinkLocalUnicast.
	awsIPv6Metadata = net.ParseIP("fd00:ec2::254")
	// alibabaMetadata sits in CGNAT (100.64.0.0/10, also Tailscale's
	// range), so only this one address is refused (#17).
	alibabaMetadata = net.ParseIP("100.100.100.200")

	nat64WellKnown = mustCIDR("64:ff9b::/96")
	nat64LocalUse  = mustCIDR("64:ff9b:1::/48")
	// Byte positions of the embedded IPv4 address for each RFC 6052
	// prefix length a 64:ff9b:1::/48 network may use (byte 8 is skipped).
	nat64Positions = [][4]int{{6, 7, 9, 10}, {7, 9, 10, 11}, {9, 10, 11, 12}, {12, 13, 14, 15}}
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// blocked reports whether ip is link-local or a cloud metadata address,
// also when reached through NAT64 (#17).
func blocked(ip net.IP) bool {
	if ip.IsLinkLocalUnicast() || ip.Equal(awsIPv6Metadata) || ip.Equal(alibabaMetadata) {
		return true
	}
	ip16 := ip.To16()
	if ip.To4() != nil || ip16 == nil {
		return false
	}
	var positions [][4]int
	switch {
	case nat64WellKnown.Contains(ip16):
		positions = nat64Positions[3:]
	case nat64LocalUse.Contains(ip16):
		positions = nat64Positions
	}
	for _, p := range positions {
		v4 := net.IPv4(ip16[p[0]], ip16[p[1]], ip16[p[2]], ip16[p[3]])
		if v4.IsLinkLocalUnicast() || v4.Equal(alibabaMetadata) {
			return true
		}
	}
	return false
}

// Check is Start + Wait without a deadline.
func (c *Checker) Check(id string, t Target) Result {
	res, _ := c.Start(id, t).Wait(context.Background())
	return res
}

// Pending is a check that may still be running.
type Pending struct{ c *call }

// Wait returns the result, or false if ctx ends first. The check itself
// keeps running and its result is cached for the next caller.
func (p Pending) Wait(ctx context.Context) (Result, bool) {
	select {
	case <-p.c.done:
		return p.c.result, true
	case <-ctx.Done():
		return Result{}, false
	}
}

// Start returns the cached result for card id if it is fresh and for the
// same target; otherwise it joins the check already running for it, or
// starts one. It never blocks. At most one check per card id and target
// runs at a time, so the work is bounded by the cards in the config, not by
// how many requests ask.
func (c *Checker) Start(id string, t Target) Pending {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.cache[id]; ok && e.target == t && c.now().Sub(e.at) < cacheTTL {
		cl := &call{done: make(chan struct{}), result: e.result}
		close(cl.done)
		return Pending{cl}
	}
	key := fmt.Sprintf("%s\x00%s\x00%t", id, t.URL, t.InsecureTLS)
	if cl, ok := c.inflight[key]; ok {
		return Pending{cl}
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[key] = cl
	go func() {
		cl.result = c.run(t)
		c.mu.Lock()
		delete(c.inflight, key)
		c.cache[id] = entry{target: t, result: cl.result, at: c.now()}
		c.mu.Unlock()
		close(cl.done)
	}()
	return Pending{cl}
}

// Retain forgets cached results for card ids not in keep (cards that were
// removed or stopped asking for a status), so the cache cannot grow without
// bound as the config changes.
func (c *Checker) Retain(keep map[string]Target) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.cache {
		if _, ok := keep[id]; !ok {
			delete(c.cache, id)
		}
	}
}

func (c *Checker) run(t Target) Result {
	c.sem <- struct{}{}
	defer func() { <-c.sem }()

	client := c.secure
	if t.InsecureTLS {
		client = c.insecure
	}
	start := time.Now()
	code, err := c.request(client, http.MethodHead, t.URL)
	if err == nil && (code == http.StatusMethodNotAllowed || code == http.StatusNotImplemented) {
		code, err = c.request(client, http.MethodGet, t.URL)
	}
	res := Result{LatencyMs: time.Since(start).Milliseconds(), CheckedAt: c.now().UTC()}
	switch {
	case err != nil:
		res.State = Down
	case code >= 500:
		res.State, res.Code = Down, code
	default:
		res.State, res.Code = Up, code
	}
	return res
}

// request sends one request and returns its status code without reading
// the body.
func (c *Checker) request(client *http.Client, method, url string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := client.Do(req) //nolint:gosec // URL comes from the stored config, addressed by card id (ADR 0007)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}
