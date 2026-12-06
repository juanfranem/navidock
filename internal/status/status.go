// Package status checks whether a link card's URL is reachable (M1d).
//
// Security rules (ADR 0007): only URLs already stored in the config are
// checked (callers pass them by card id), redirects are not followed, bodies
// are never read, every check has a timeout, at most four run at once,
// results are cached, TLS is verified unless the card opts out, and
// link-local / cloud-metadata addresses are refused after DNS resolution.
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
	if ip.IsLinkLocalUnicast() || ip.Equal(awsIPv6Metadata) {
		return fmt.Errorf("%w: %s", errBlocked, ip)
	}
	return nil
}

// awsIPv6Metadata is the EC2 instance metadata service's IPv6 address.
// 169.254.0.0/16 and fe80::/10 are covered by IsLinkLocalUnicast.
var awsIPv6Metadata = net.ParseIP("fd00:ec2::254")

// Check returns the cached result for card id if it is fresh and for the
// same target; otherwise it runs (or joins) a check.
func (c *Checker) Check(id string, t Target) Result {
	c.mu.Lock()
	if e, ok := c.cache[id]; ok && e.target == t && c.now().Sub(e.at) < cacheTTL {
		c.mu.Unlock()
		return e.result
	}
	key := fmt.Sprintf("%s\x00%s\x00%t", id, t.URL, t.InsecureTLS)
	if cl, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-cl.done
		return cl.result
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[key] = cl
	c.mu.Unlock()

	cl.result = c.run(t)

	c.mu.Lock()
	delete(c.inflight, key)
	c.cache[id] = entry{target: t, result: cl.result, at: c.now()}
	c.mu.Unlock()
	close(cl.done)
	return cl.result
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
