package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/outbound"
)

// Fetcher limits (ADR 0016, 0018).
const (
	maxConcurrentFetches = 4
	fetchDeadline        = 20 * time.Second
	phaseTimeout         = 10 * time.Second
	maxRedirects         = 3
	maxValueBytes        = 64 << 10
	firstBackOff         = 5 * time.Minute
)

// Result is what GET /api/values serves for one card.
type Result struct {
	// Value is nil until a first successful fetch.
	Value     *Value     `json:"value"`
	FetchedAt *time.Time `json:"fetchedAt"`
	// Stale means Value is older than the card's TTL; a refresh is running
	// or waiting for its back-off.
	Stale bool       `json:"stale"`
	Error *ErrorInfo `json:"error"`
}

// ErrorInfo is the last failed fetch of a card.
type ErrorInfo struct {
	Code   string    `json:"code"`
	Status int       `json:"status,omitempty"`
	At     time.Time `json:"at"`
}

// FetcherOptions configures NewFetcher.
type FetcherOptions struct {
	// UserAgent is sent on every integration request.
	UserAgent string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Fetcher fetches card values on demand and caches them (ADR 0016): a value
// is served from memory for its TTL, then served stale while one refresh
// runs; errors keep the last value and back off.
type Fetcher struct {
	cat       *Catalog
	userAgent string
	// clientTimeout bounds a whole fetch's requests, a backstop for
	// integrations that forget to use their context.
	clientTimeout time.Duration
	now           func() time.Time
	deadline      time.Duration
	sem           chan struct{}

	mu       sync.Mutex
	cache    map[string]*cacheEntry // by Key
	inflight map[string]*call       // by Key
	// keep is the last set given to Retain (nil: keep everything), so a
	// fetch that finishes after its card was removed is not cached.
	keep map[string]bool
}

type cacheEntry struct {
	value     *Value
	fetchedAt time.Time
	ttl       time.Duration
	err       *ErrorInfo
	failures  int
	// next is when the value may be fetched again: fetchedAt+TTL after a
	// success, the back-off after an error.
	next time.Time
}

type call struct {
	done   chan struct{}
	result Result
}

// NewFetcher returns a Fetcher for the card types of the catalog's current
// registry, read on every call. Every fetch gets its own client built with
// the outbound rules (ADR 0018, 0023).
func NewFetcher(cat *Catalog, o FetcherOptions) *Fetcher {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	return &Fetcher{
		cat:           cat,
		clientTimeout: fetchDeadline,
		userAgent:     o.UserAgent,
		now:           now,
		deadline:      fetchDeadline,
		sem:           make(chan struct{}, maxConcurrentFetches),
		cache:         map[string]*cacheEntry{},
		inflight:      map[string]*call{},
	}
}

// clientFor builds the client of one fetch: its own, because the "no local
// address after a public one" rule keeps its state per client (ADR 0019
// Q3 = B), and skipping certificate checks only when the card's connection
// opted in (Q6 = A).
func (f *Fetcher) clientFor(conn *Connection) *http.Client {
	opts := outbound.Options{
		Timeout:            phaseTimeout,
		MaxRedirects:       maxRedirects,
		InsecureTLS:        conn != nil && conn.InsecureTLS,
		NoLocalAfterPublic: true,
	}
	if conn != nil {
		// Only requests to the connection's own origin skip the checks; a
		// redirect elsewhere is verified (ADR 0019 Q6 = A).
		opts.InsecureTLSFor = func(u *url.URL) bool {
			o, ok := Origin(u)
			return ok && o == conn.Origin
		}
	}
	client := outbound.NewClient(opts)
	client.Transport = userAgent{base: client.Transport, ua: f.userAgent}
	client.Timeout = f.clientTimeout
	follow := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := follow(req, via); err != nil {
			return err
		}
		// Go drops only Authorization and cookies on a redirect to another
		// host; an integration's own key headers (api_key, X-Api-Key…) would
		// follow it. Send none of them to another host or over plain http.
		first := via[0].URL
		if req.URL.Host != first.Host || first.Scheme == "https" && req.URL.Scheme != "https" {
			for name := range req.Header {
				if !safeOnRedirect[http.CanonicalHeaderKey(name)] {
					req.Header.Del(name)
				}
			}
		}
		return nil
	}
	return client
}

// safeOnRedirect are the request headers kept when a redirect leaves the
// first host; every other header may carry a key.
var safeOnRedirect = map[string]bool{"Accept": true, "Accept-Language": true, "User-Agent": true}

// userAgent sets the NaviDock User-Agent on every request an integration
// sends, so upstreams can tell who is calling.
type userAgent struct {
	base http.RoundTripper
	ua   string
}

func (u userAgent) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", u.ua)
	return u.base.RoundTrip(r)
}

// CloseIdleConnections passes http.Client.CloseIdleConnections through.
func (u userAgent) CloseIdleConnections() {
	if c, ok := u.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// Key identifies a card's cache entry: its type, canonical options and the
// version of the integration fetching it, plus its connection's id, options,
// insecureTls and secret revision, so identical cards share one entry, while
// edited options, an edited connection or an updated integration are a new
// one. Layout does not matter: the stored config is indented.
func Key(c Card, version string) string {
	h := sha256.New()
	h.Write([]byte(c.Type + "\x00" + version + "\x00"))
	h.Write(compact(c.Options))
	if conn := c.Connection; conn != nil {
		_, _ = fmt.Fprintf(h, "\x00%s\x00", conn.ID)
		h.Write(compact(conn.Options))
		_, _ = fmt.Fprintf(h, "\x00%t\x00%s", conn.InsecureTLS, conn.SecretRev)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// compact returns raw without insignificant spaces (raw itself if invalid).
func compact(raw json.RawMessage) []byte {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

// Pending is a result that may still be being fetched.
type Pending struct{ c *call }

func done(r Result) Pending {
	c := &call{done: make(chan struct{}), result: r}
	close(c.done)
	return Pending{c}
}

// Wait returns the result, or false if ctx ends first. The fetch keeps
// running and fills the cache for the next caller.
func (p Pending) Wait(ctx context.Context) (Result, bool) {
	select {
	case <-p.c.done:
		return p.c.result, true
	default:
	}
	select {
	case <-p.c.done:
		return p.c.result, true
	case <-ctx.Done():
		return Result{}, false
	}
}

// Start returns the cached result if it may not be fetched again yet; the
// cached value marked stale while a refresh runs in the background; or the
// fetch to wait for when nothing is cached. It never blocks, and at most one
// fetch per key runs at a time.
func (f *Fetcher) Start(card Card) Pending {
	p, _ := f.StartIn(f.cat.Current(), card)
	return p
}

// StartIn is Start for a card checked against reg (its options were
// validated by the integration reg holds). If the catalog swapped since,
// nothing is fetched and ok is false: the caller checks the card again
// against the new registry, so a card is never fetched by an integration
// version that did not validate its options.
func (f *Fetcher) StartIn(reg *Registry, card Card) (p Pending, ok bool) {
	if reg != f.cat.Current() {
		return Pending{}, false
	}
	return f.start(reg, card), true
}

func (f *Fetcher) start(reg *Registry, card Card) Pending {
	spec, impl, ok := reg.Lookup(card.Type)
	if !ok {
		return done(Result{Error: &ErrorInfo{Code: CodeNotConfigured, At: f.now().UTC()}})
	}
	key := Key(card, reg.Version(card.Type))
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	e := f.cache[key]
	if e != nil && now.Before(e.next) {
		return done(e.result(now))
	}
	cl, running := f.inflight[key]
	if !running {
		cl = &call{done: make(chan struct{})}
		f.inflight[key] = cl
		go f.run(key, spec, impl, card, cl)
	}
	if e != nil && e.value != nil {
		return done(e.result(now))
	}
	return Pending{cl}
}

// Cached reports whether key has a cache entry.
func (f *Fetcher) Cached(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.cache[key]
	return ok
}

// peek returns the cached result without fetching (tests).
func (f *Fetcher) peek(card Card) Result {
	key := Key(card, f.cat.Current().Version(card.Type))
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.cache[key]; e != nil {
		return e.result(f.now())
	}
	return Result{}
}

// Retain forgets entries whose key is not in keep (cards removed or edited),
// so the cache is bounded by the cards in the config.
func (f *Fetcher) Retain(keep map[string]bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k := range f.cache {
		if !keep[k] {
			delete(f.cache, k)
		}
	}
	f.keep = keep
}

func (e *cacheEntry) result(now time.Time) Result {
	r := Result{Value: e.value, Error: e.err}
	if e.value != nil {
		at := e.fetchedAt.UTC()
		r.FetchedAt = &at
		r.Stale = !now.Before(e.fetchedAt.Add(e.ttl))
	}
	return r
}

func (f *Fetcher) run(key string, spec CardSpec, impl Integration, card Card, cl *call) {
	f.sem <- struct{}{}
	value, err := f.fetch(spec, impl, card)
	<-f.sem

	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	e := f.cache[key]
	if e == nil {
		e = &cacheEntry{}
		// A card removed while its fetch ran is not cached again.
		if f.keep == nil || f.keep[key] {
			f.cache[key] = e
		}
	}
	e.ttl = spec.TTL
	if err == nil {
		e.value, e.fetchedAt, e.err, e.failures = &value, now, nil, 0
		e.next = now.Add(spec.TTL)
	} else {
		e.err = errorInfo(err, now)
		e.failures++
		e.next = now.Add(backOff(e.failures, spec.TTL))
	}
	cl.result = e.result(now)
	delete(f.inflight, key)
	close(cl.done)
}

// fetch runs one Fetch under the deadline and checks what it returns.
func (f *Fetcher) fetch(spec CardSpec, impl Integration, card Card) (v Value, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), f.deadline)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			v, err = Value{}, invalidValue("fetch panicked: %v", p)
		}
	}()
	clients := []*http.Client{f.clientFor(card.Connection)}
	var mu sync.Mutex
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range clients {
			c.CloseIdleConnections()
		}
	}()
	newHTTP := func() *http.Client {
		c := f.clientFor(card.Connection)
		mu.Lock()
		defer mu.Unlock()
		clients = append(clients, c)
		return c
	}
	env := Env{HTTP: clients[0], NewHTTP: newHTTP, UserAgent: f.userAgent, Now: f.now}
	v, err = impl.Fetch(ctx, card, env)
	if err != nil {
		return Value{}, err
	}
	if v, err = CheckValue(spec.View, spec.Stat, v); err != nil {
		return Value{}, err
	}
	if b, err := json.Marshal(v); err != nil || len(b) > maxValueBytes {
		return Value{}, invalidValue("value larger than %d bytes", maxValueBytes)
	}
	return v, nil
}

// errorInfo turns a fetch error into its stable code.
func errorInfo(err error, at time.Time) *ErrorInfo {
	info := &ErrorInfo{Code: CodeUpstreamUnreachable, At: at.UTC()}
	var e *Error
	var ne net.Error
	switch {
	case errors.As(err, &e):
		info.Code, info.Status = e.Code, e.Status
	case errors.Is(err, outbound.ErrBlocked):
		info.Code = CodeBlockedAddress
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		info.Code = CodeUpstreamTimeout
	}
	return info
}

// backOff is how long to wait after the n-th consecutive error:
// 5 min · 2^(n-1), never more than the TTL.
func backOff(n int, ttl time.Duration) time.Duration {
	d := firstBackOff
	for i := 1; i < n && d < ttl; i++ {
		d *= 2
	}
	return min(d, ttl)
}

// String helps debugging.
func (r Result) String() string {
	return fmt.Sprintf("value=%v stale=%v err=%+v", r.Value != nil, r.Stale, r.Error)
}
