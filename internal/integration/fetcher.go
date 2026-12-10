package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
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
	// actDeadline bounds one card action (ADR 0043 Decision 2).
	actDeadline = 10 * time.Second
	// MaxActionDeadline caps an actor's own action deadline (ActionDeadliner),
	// the wait for a fetch slot included. With the route's refresh wait it
	// must stay under the HTTP server's WriteTimeout (cmd/navidock tests it).
	MaxActionDeadline = 45 * time.Second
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
	Code   string `json:"code"`
	Status int    `json:"status,omitempty"`
	// Permission is the missing permission of "missing_permission" (ADR 0066).
	Permission string    `json:"permission,omitempty"`
	At         time.Time `json:"at"`
}

var permissionName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.: -]{0,63}$`)

// FetcherOptions configures NewFetcher.
type FetcherOptions struct {
	// UserAgent is sent on every integration request.
	UserAgent string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Secrets holds the connections' secrets (ADR 0023); nil means none are
	// saved, so cards whose connection needs one show missing_secret.
	Secrets SecretSource
	// ActDeadline bounds one card action; 0 means 10 s (ADR 0043).
	ActDeadline time.Duration
}

// Fetcher fetches card values on demand and caches them (ADR 0016): a value
// is served from memory for its TTL, then served stale while one refresh
// runs; errors keep the last value and back off.
type Fetcher struct {
	cat       *Catalog
	secrets   SecretSource
	userAgent string
	// clientTimeout bounds a whole fetch's requests, a backstop for
	// integrations that forget to use their context.
	clientTimeout time.Duration
	now           func() time.Time
	deadline      time.Duration
	actDeadline   time.Duration
	sem           chan struct{}
	// imageSem bounds upstream image requests (ADR 0047), apart from sem so
	// images never hold up card values.
	imageSem chan struct{}
	// artworkSem keeps one imageSem slot free for other images: artwork takes
	// a slot here first, so at most maxConcurrentImages-1 artwork requests run.
	artworkSem chan struct{}

	mu       sync.Mutex
	images   map[string]*imageCall  // by Key + target
	cache    map[string]*cacheEntry // by Key
	inflight map[string]*call       // by Key
	// queued are fetches asked for by Refresh while an older fetch of the
	// same key was running; each starts when that one ends.
	queued map[string]*call
	// keep is the last set given to Retain (nil: keep everything), so a
	// fetch that finishes after its card was removed is not cached.
	keep map[string]bool
	// hist is the chart history of Env.Record (ADR 0059), memory only.
	hist *history
	// signIns holds the sessions and credential gates of host-side sign-in
	// (ADR 0062), memory only; logins share one budget per origin.
	signIns *signInStore
	budget  *loginBudget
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
	act := o.ActDeadline
	if act <= 0 {
		act = actDeadline
	}
	return &Fetcher{
		cat:           cat,
		secrets:       o.Secrets,
		clientTimeout: fetchDeadline,
		userAgent:     o.UserAgent,
		now:           now,
		deadline:      fetchDeadline,
		actDeadline:   act,
		sem:           make(chan struct{}, maxConcurrentFetches),
		imageSem:      make(chan struct{}, maxConcurrentImages),
		artworkSem:    make(chan struct{}, maxConcurrentImages-1),
		images:        map[string]*imageCall{},
		cache:         map[string]*cacheEntry{},
		inflight:      map[string]*call{},
		queued:        map[string]*call{},
		hist:          newHistory(),
		signIns:       newSignInStore(),
		budget:        newLoginBudget(),
	}
}

// clientFor builds the client of one fetch: its own, because the "no local
// address after a public one" rule keeps its state per client (ADR 0019
// Q3 = B), and skipping certificate checks only when the card's connection
// opted in (Q6 = A).
//
// wait, when longer than the usual limits, is how long a request may wait
// for its answer (a slow card action); 0 keeps the fetch limits.
func (f *Fetcher) clientFor(conn *Connection, sec *boundSecret, wait time.Duration) *http.Client {
	opts := outbound.Options{
		Timeout:            phaseTimeout,
		HeaderTimeout:      wait,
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
	base := client.Transport
	switch {
	case sec != nil && sec.signin != nil:
		base = signInTransport{base: userAgent{base: base, ua: f.userAgent}, s: sec.signin}
	case sec != nil && sec.subsonic != nil:
		base = subsonicTransport{base: userAgent{base: base, ua: f.userAgent}, a: sec.subsonic}
	case sec != nil && sec.basic != nil:
		base = basicTransport{base: userAgent{base: base, ua: f.userAgent}, b: sec.basic}
	case sec != nil && sec.wslogin != nil:
		// The key goes in a message, never in a request of this client.
	case sec != nil:
		base = secretTransport{base: base, secret: *sec}
	}
	client.Transport = userAgent{base: base, ua: f.userAgent}
	client.Timeout = max(f.clientTimeout, wait)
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
	// A card with several connections (ADR 0060): each one, by field key.
	// Nothing is written for a card without, so existing keys do not change.
	for _, key := range sortedKeys(c.Connections) {
		conn := c.Connections[key]
		_, _ = fmt.Fprintf(h, "\x00conn\x00%s\x00%s\x00%s\x00", key, conn.Integration, conn.ID)
		if conn.Name != "" {
			_, _ = fmt.Fprintf(h, "name\x00%s\x00", conn.Name)
		}
		h.Write(compact(conn.Options))
		_, _ = fmt.Fprintf(h, "\x00%t\x00%s", conn.InsecureTLS, conn.SecretRev)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sortedKeys(m map[string]Connection) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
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
		go f.run(key, spec, impl, card, rulesFor(reg, card), cl)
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
	f.hist.retain(keep)
}

// RetainSessions forgets the sessions and credential gates of sign-ins whose
// SessionKey is not in live: connections removed or edited, and secrets
// replaced (ADR 0062 Decision 2). The server calls it where it calls Retain.
func (f *Fetcher) RetainSessions(live map[string]bool) {
	f.signIns.retain(live)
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

func (f *Fetcher) run(key string, spec CardSpec, impl Integration, card Card, sspec secretRule, cl *call) {
	f.sem <- struct{}{}
	value, err := f.fetch(key, spec, impl, card, sspec)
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
	if q := f.queued[key]; q != nil {
		// Refresh was called while this fetch ran: its result may predate
		// the change, so it is not fresh and the queued fetch starts now.
		delete(f.queued, key)
		e.next = now
		f.inflight[key] = q
		go f.run(key, spec, impl, card, sspec, q)
	}
}

// fetch runs one Fetch under the deadline and checks what it returns. A
// card whose connection needs a secret that is not saved, or was saved for
// another integration, source or origin, fails with missing_secret before
// any request is sent. A card with several connections (ADR 0060) does not
// fail as a whole: each connection's client is refused alone.
func (f *Fetcher) fetch(key string, spec CardSpec, impl Integration, card Card, sspec secretRule) (v Value, err error) {
	integrationID, _, _ := SplitType(card.Type)
	sec, err := f.bind(integrationID, sspec, card.Connection)
	if err != nil {
		return Value{}, err
	}
	conns, err := f.bindAll(spec, card, sspec)
	if err != nil {
		return Value{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), f.deadline)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			v, err = Value{}, invalidValue("fetch panicked: %v", p)
		}
	}()
	env, closeAll := f.env(card.Connection, sec, 0)
	defer closeAll()
	env.Recorder = f.recorder(key, spec.TTL)
	if targets := addressTargets(card.Connection, sec, conns); len(targets) > 0 {
		env.ReadAddress = f.addressReader(targets)
	}
	if len(conns) > 0 {
		var closeConns func()
		env.ClientFor, closeConns = f.clientsFor(conns)
		defer closeConns()
	}
	v, err = impl.Fetch(ctx, card, env)
	if err != nil {
		return Value{}, err
	}
	// An upstream may echo its key (a plugin could map that field): the
	// secret never reaches a card (M8f). The value as returned is checked
	// too, because cleaning cuts texts and could keep only part of it.
	secrets := conns.secrets()
	if sec != nil {
		secrets = append(secrets, sec)
	}
	if len(secrets) > 0 {
		if raw, err := json.Marshal(v); err != nil || carriesAny(raw, secrets) {
			return Value{}, invalidValue("value carries the connection's secret")
		}
	}
	if v, err = CheckCardValue(spec, v, impl.Manifest().I18n["en"]); err != nil {
		return Value{}, err
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > maxValueBytes {
		return Value{}, invalidValue("value larger than %d bytes", maxValueBytes)
	}
	if carriesAny(b, secrets) {
		return Value{}, invalidValue("value carries the connection's secret")
	}
	return v, nil
}

// carriesAny reports whether a marshalled value echoes any of the secrets or
// the session values signed in with them.
func carriesAny(value []byte, secrets []*boundSecret) bool {
	for _, s := range secrets {
		if s.carriedBy(value) {
			return true
		}
	}
	return false
}

// boundConn is one connection of a card with several: its client is built
// from conn and sec alone, or refused with err (no secret usable).
type boundConn struct {
	conn Connection
	sec  *boundSecret
	err  error
	// address: the connection's secret is an address (ADR 0063), read with
	// Env.ReadAddress and never injected into its client.
	address bool
}

type boundConns map[string]boundConn

// secrets returns every bound secret.
func (b boundConns) secrets() []*boundSecret {
	var out []*boundSecret
	for _, c := range b {
		if c.sec != nil {
			out = append(out, c.sec)
		}
	}
	return out
}

// bindAll binds the secret of each connection of a card with several (ADR
// 0060). The integration a connection belongs to must be the one the card's
// field names, which the compiled manifest fixes, and its secret rule comes
// from that integration: a config cannot point a field at another
// integration's connection. A connection whose secret is not usable is kept
// with its error, so ClientFor refuses it and nothing is sent to it.
func (f *Fetcher) bindAll(spec CardSpec, card Card, rules secretRule) (boundConns, error) {
	if len(card.Connections) == 0 {
		return nil, nil
	}
	out := boundConns{}
	for key, conn := range card.Connections {
		fi := slices.IndexFunc(spec.Fields, func(fl Field) bool { return fl.Key == key })
		rule, known := rules.conns[conn.Integration]
		if fi < 0 || spec.Fields[fi].Type != FieldConnection || spec.Fields[fi].Integration == "" ||
			spec.Fields[fi].Integration != conn.Integration || !known {
			return nil, &Error{Code: CodeInvalidOptions, Err: fmt.Errorf("connection %q does not fit its field", key)}
		}
		sec, err := f.bind(conn.Integration, rule, &conn)
		out[key] = boundConn{conn: conn, sec: sec, err: err, address: rule.spec != nil && rule.spec.In == SecretInAddress}
	}
	return out, nil
}

// clientsFor returns Env.ClientFor over conns: one client per connection,
// built on first use with that connection's secret alone, and a func closing
// them.
func (f *Fetcher) clientsFor(conns boundConns) (func(string) (*http.Client, error), func()) {
	var mu sync.Mutex
	clients := map[string]*http.Client{}
	clientFor := func(key string) (*http.Client, error) {
		c, ok := conns[key]
		if !ok {
			return nil, &Error{Code: CodeNotConfigured, Err: fmt.Errorf("no connection for %q", key)}
		}
		if c.err != nil {
			return nil, c.err
		}
		mu.Lock()
		defer mu.Unlock()
		if cl := clients[key]; cl != nil {
			return cl, nil
		}
		cl := f.clientFor(&c.conn, injected(c.sec), 0)
		clients[key] = cl
		return cl, nil
	}
	closeAll := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range clients {
			c.CloseIdleConnections()
		}
	}
	return clientFor, closeAll
}

// minEchoedSecret is the shortest secret looked for in values: a shorter one
// would match ordinary text and JSON keys of every value.
const minEchoedSecret = 8

// carriesSecret reports whether a marshalled value contains secret as text,
// query-escaped or path-escaped (an upstream echoing the request URL, with
// upper- or lowercase hex), each written the way json.Marshal writes it
// inside a string.
func carriesSecret(value []byte, secret string) bool {
	if len(secret) < minEchoedSecret {
		return false
	}
	q, p := url.QueryEscape(secret), url.PathEscape(secret)
	for _, form := range []string{secret, q, p, lowerHex(q), lowerHex(p)} {
		quoted, err := json.Marshal(form)
		if err != nil || bytes.Contains(value, quoted[1:len(quoted)-1]) {
			return true
		}
	}
	return false
}

// lowerHex lower-cases the hex digits of every %XX escape in s.
func lowerHex(s string) string {
	b := []byte(s)
	for i := 0; i+2 < len(b); i++ {
		if b[i] == '%' {
			for j := i + 1; j <= i+2; j++ {
				if b[j] >= 'A' && b[j] <= 'F' {
					b[j] += 'a' - 'A'
				}
			}
		}
	}
	return string(b)
}

// env builds what one fetch or test gets: a client for conn with sec
// injected, NewHTTP making more of the same, and a func closing them all.
func (f *Fetcher) env(conn *Connection, sec *boundSecret, wait time.Duration) (Env, func()) {
	sec = injected(sec)
	clients := []*http.Client{f.clientFor(conn, sec, wait)}
	var mu sync.Mutex
	newHTTP := func() *http.Client {
		c := f.clientFor(conn, sec, wait)
		mu.Lock()
		defer mu.Unlock()
		clients = append(clients, c)
		return c
	}
	closeAll := func() {
		if sec != nil && sec.wslogin != nil {
			sec.wslogin.close()
		}
		mu.Lock()
		defer mu.Unlock()
		for _, c := range clients {
			c.CloseIdleConnections()
		}
	}
	env := Env{HTTP: clients[0], NewHTTP: newHTTP, UserAgent: f.userAgent, Now: f.now}
	if sec != nil && sec.wslogin != nil {
		sec.wslogin.client = clients[0]
		env.Call = sec.wslogin.call
	}
	return env, closeAll
}

// secretRule is what binding a card's secret needs from the registry: the
// integration's secret spec (nil when its connections take none) and its
// SecretSource (bindable false: no secret is ever sent for it).
type secretRule struct {
	spec     *SecretSpec
	source   string
	bindable bool
	// conns are the rules of the integrations a card with several connections
	// names, by integration id (ADR 0060).
	conns map[string]secretRule
}

// rulesFor is secretRuleOf for a card, plus the rule of the integration of
// each of its Connections. The rule of an integration is read from the
// registry, never from the stored connection.
func rulesFor(reg *Registry, card Card) secretRule {
	rule := secretRuleOf(reg, card.Type)
	for _, c := range card.Connections {
		if _, done := rule.conns[c.Integration]; done {
			continue
		}
		if rule.conns == nil {
			rule.conns = map[string]secretRule{}
		}
		if _, _, ok := reg.Integration(c.Integration); ok {
			// secretRuleOf takes a card type; the integration's id is its prefix.
			rule.conns[c.Integration] = secretRuleOf(reg, c.Integration+".x")
		}
	}
	return rule
}

// secretRuleOf returns the secret rule of the integration of cardType.
func secretRuleOf(reg *Registry, cardType string) secretRule {
	id, _, _ := SplitType(cardType)
	var rule secretRule
	if m, _, ok := reg.Integration(id); ok && m.Connection != nil {
		rule.spec = m.Connection.Secret
	}
	rule.source, rule.bindable = reg.SecretSource(id)
	return rule
}

// boundSecret is a secret and where it goes.
type boundSecret struct {
	spec   SecretSpec
	secret Secret
	// signin is set for a secret of kind "session": the host signs in with it
	// and sends the session instead of the secret.
	signin *signIn
	// basic is set for a secret of kind "basic": the host adds the header.
	basic *basicAuth
	// subsonic is set for a secret of kind "subsonic": the host adds u, s and t.
	subsonic *subsonicAuth
	// wslogin is set for a secret of kind "wslogin": the host signs a WebSocket in.
	wslogin *wsLogin
}

// carriedBy reports whether a marshalled value echoes the secret or a session
// sent with it.
func (b *boundSecret) carriedBy(value []byte) bool {
	if carriesSecret(value, b.secret.Value) {
		return true
	}
	if b.basic != nil && carriesSecret(value, b.basic.cred) {
		return true
	}
	if b.spec.In == SecretInAddress {
		// A calendar file may name its own address, or a piece of it: the
		// path and query, any segment or query value (ADR 0063 Decision 4).
		for _, part := range addressParts(b.secret.Value) {
			if carriesSecret(value, part) {
				return true
			}
		}
	}
	if b.signin != nil {
		for _, v := range b.signin.values() {
			if carriesSecret(value, v) {
				return true
			}
		}
	}
	return false
}

// bind returns the secret conn's requests carry: nil when the integration
// takes none, missing_secret when none is saved for conn or the saved one is
// bound to another integration, source or origin (ADR 0019 Q4 = A, ADR 0023
// #75), nil then too when the secret is optional (ADR 0045).
func (f *Fetcher) bind(integrationID string, rule secretRule, conn *Connection) (*boundSecret, error) {
	if rule.spec == nil || conn == nil {
		return nil, nil
	}
	var missing error = &Error{Code: CodeMissingSecret}
	if rule.spec.Optional {
		missing = nil
	}
	if f.secrets == nil || !rule.bindable {
		return nil, missing
	}
	s, ok := f.secrets.Secret(conn.ID)
	bound := ok && s.BoundToSpec(integrationID, rule.source, *conn, rule.spec)
	if ok && !bound && (rule.spec.In == SecretInSession || rule.spec.In == SecretInBasic || rule.spec.In == SecretInSubsonic || rule.spec.In == SecretInWSLogin || rule.spec.In == SecretInAddress) {
		// A password saved for another address, integration or TLS choice is
		// never dropped silently into bare requests: the user types it again
		// (ADR 0062 threat table).
		return nil, &Error{Code: CodeMissingSecret}
	}
	if !bound {
		return nil, missing
	}
	b := &boundSecret{spec: *rule.spec, secret: s}
	if err := f.attachSignIn(b, integrationID, rule.source, *conn, f.signIns, false, false); err != nil {
		return nil, err
	}
	return b, nil
}

// attachSignIn gives b its sign-in when its spec is a session or Basic.
// Sign-in with a password is for built-ins only (ADR 0062 Decision 7): a
// secret of an integration that has a source (every plugin has one) is never
// bound; it fails with missing_secret and sends nothing.
func (f *Fetcher) attachSignIn(b *boundSecret, integrationID, source string, conn Connection, store *signInStore, forced, test bool) error {
	switch b.spec.In {
	case SecretInBasic:
		if source != "" {
			return &Error{Code: CodeMissingSecret}
		}
		ba, err := newBasicAuth(integrationID, b.spec, conn, b.secret, store, f.now)
		if err != nil {
			return err
		}
		ba.forced, ba.test, ba.budget = forced, test, f.budget
		b.basic = ba
	case SecretInSubsonic:
		if source != "" {
			return &Error{Code: CodeMissingSecret}
		}
		sa, err := newSubsonicAuth(integrationID, b.spec, conn, b.secret, store, f.now)
		if err != nil {
			return err
		}
		sa.gate.forced, sa.gate.test, sa.gate.budget = forced, test, f.budget
		b.subsonic = sa
	case SecretInWSLogin:
		if source != "" {
			return &Error{Code: CodeMissingSecret}
		}
		wl, err := newWSLogin(integrationID, b.spec, conn, b.secret, store, f.now)
		if err != nil {
			return err
		}
		wl.gate.forced, wl.gate.test, wl.gate.budget = forced, test, f.budget
		b.wslogin = wl
	case SecretInSession:
		if source != "" {
			return &Error{Code: CodeMissingSecret}
		}
		si, err := newSignIn(integrationID, b.spec, conn, b.secret, store, f.now)
		if err != nil {
			return err
		}
		si.forced, si.test, si.budget = forced, test, f.budget
		b.signin = si
	}
	return nil
}

// secretTransport adds a secret to every request, and every redirect hop,
// whose origin is the one the secret is bound to; other requests go out
// without it (ADR 0023 Decision 2). The caller's request is never changed.
type secretTransport struct {
	base   http.RoundTripper
	secret boundSecret
}

func (t secretTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if o, ok := Origin(r.URL); !ok || o != t.secret.secret.Origin {
		return t.base.RoundTrip(r)
	}
	sent := r.Clone(r.Context())
	name, value := t.secret.spec.Name, t.secret.secret.Value
	switch t.secret.spec.In {
	case SecretInHeader:
		sent.Header.Set(name, t.secret.spec.Prefix+value+t.secret.spec.Suffix)
	case SecretInQuery:
		sent.URL.RawQuery = withQueryParam(sent.URL.RawQuery, name, value)
	}
	resp, err := t.base.RoundTrip(sent)
	if resp != nil {
		// The response points at the request the integration made, so the
		// secret never reaches its code through resp.Request.
		resp.Request = r
	}
	return resp, err
}

// withQueryParam sets name=value in rawQuery, dropping any pair already
// named name and leaving every other pair exactly as the integration wrote
// it (order, encoding, bare keys).
func withQueryParam(rawQuery, name, value string) string {
	var kept []string
	for pair := range strings.SplitSeq(rawQuery, "&") {
		key, _, _ := strings.Cut(pair, "=")
		if k, err := url.QueryUnescape(key); pair == "" || err == nil && k == name {
			continue
		}
		kept = append(kept, pair)
	}
	return strings.Join(append(kept, url.QueryEscape(name)+"="+url.QueryEscape(value)), "&")
}

// CloseIdleConnections passes http.Client.CloseIdleConnections through.
func (t secretTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// errorInfo turns a fetch error into its stable code.
func errorInfo(err error, at time.Time) *ErrorInfo {
	info := &ErrorInfo{Code: CodeUpstreamUnreachable, At: at.UTC()}
	var e *Error
	var ne net.Error
	switch {
	case errors.As(err, &e):
		info.Code, info.Status = e.Code, e.Status
		if e.Code == CodeMissingPermission && permissionName.MatchString(e.Permission) {
			info.Permission = e.Permission
		}
	case errors.Is(err, outbound.ErrBlocked):
		info.Code = CodeBlockedAddress
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		info.Code = CodeUpstreamTimeout
	}
	return info
}

// backOff is how long to wait after the n-th consecutive error:
// 5 min · 2^(n-1), never more than the TTL but never less than 5 min, so a
// live card (30 s TTL) with a revoked key does not hit its upstream every 30 s.
func backOff(n int, ttl time.Duration) time.Duration {
	d := firstBackOff
	for i := 1; i < n && d < ttl; i++ {
		d *= 2
	}
	return max(min(d, ttl), firstBackOff)
}

// String helps debugging.
func (r Result) String() string {
	return fmt.Sprintf("value=%v stale=%v err=%+v", r.Value != nil, r.Stale, r.Error)
}

// TestConnection runs tester's check of conn with the rules of a fetch: the
// same semaphore, deadline and outbound client, and secret injection when
// the integration takes a secret (ADR 0023 Decision 4). secret is the one to
// send, already checked by the caller to belong to conn; nil with a sspec
// is missing_secret, or no secret when it is optional. ctx is the caller's (the HTTP request's): a caller that
// goes away stops waiting. It returns nil when the check passes.
func (f *Fetcher) TestConnection(ctx context.Context, tester ConnectionTester, conn Connection, sspec *SecretSpec, secret *Secret) (info *ErrorInfo) {
	select {
	case f.sem <- struct{}{}:
	case <-ctx.Done():
		return errorInfo(ctx.Err(), f.now())
	}
	defer func() { <-f.sem }()
	ctx, cancel := context.WithTimeout(ctx, f.deadline)
	defer cancel()
	var bound *boundSecret
	switch {
	case sspec == nil:
	case secret != nil:
		bound = &boundSecret{spec: *sspec, secret: *secret}
		// A typed secret signs in with a store of its own, thrown away after
		// the test; a saved one (it has a revision) uses the stored session
		// and may force one try when its gate is closed (ADR 0062 Decision 5).
		store, saved := newSignInStore(), secret.Rev != ""
		if saved {
			store = f.signIns
		} else {
			// One logout queue per process: the cap of 4 in flight is shared.
			store.logouts = f.signIns.logouts
		}
		if err := f.attachSignIn(bound, secret.Integration, secret.Source, conn, store, saved, true); err != nil {
			return errorInfo(err, f.now())
		}
		if bound.signin != nil {
			bound.signin.typed = !saved
			// The session of a typed secret, or one no store kept, is logged out.
			defer bound.signin.finish()
		}
	case !sspec.Optional:
		return errorInfo(&Error{Code: CodeMissingSecret}, f.now())
	}
	defer func() {
		if p := recover(); p != nil {
			info = errorInfo(invalidValue("test panicked: %v", p), f.now())
		}
	}()
	env, closeAll := f.env(&conn, bound, 0)
	defer closeAll()
	if targets := addressTargets(&conn, bound, nil); len(targets) > 0 {
		env.ReadAddress = f.addressReader(targets)
	}
	if err := tester.TestConnection(ctx, conn, env); err != nil {
		return errorInfo(err, f.now())
	}
	if bound != nil && bound.signin != nil {
		bound.signin.testPassed()
	}
	if bound != nil && bound.basic != nil {
		bound.basic.testPassed()
	}
	if bound != nil && bound.subsonic != nil {
		bound.subsonic.gate.testPassed()
	}
	if bound != nil && bound.wslogin != nil {
		bound.wslogin.gate.testPassed()
	}
	return nil
}

// Last returns the cached value of card, stale or not, without fetching;
// nil when none was fetched yet.
func (f *Fetcher) Last(reg *Registry, card Card) *Value {
	key := Key(card, reg.Version(card.Type))
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.cache[key]; e != nil {
		return e.value
	}
	return nil
}

// Refresh invalidates card's cache entry and returns a fetch that starts
// after this call (ADR 0043 Decision 2): if a fetch begun earlier still
// runs, its result is stored but a new fetch follows it, and that one is
// returned. Identical cards share the key, so they are all refreshed.
func (f *Fetcher) Refresh(reg *Registry, card Card) Pending {
	spec, impl, ok := reg.Lookup(card.Type)
	if !ok {
		return done(Result{Error: &ErrorInfo{Code: CodeNotConfigured, At: f.now().UTC()}})
	}
	key := Key(card, reg.Version(card.Type))
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.cache[key]; e != nil {
		e.next = f.now()
	}
	if _, running := f.inflight[key]; running {
		q := f.queued[key]
		if q == nil {
			q = &call{done: make(chan struct{})}
			f.queued[key] = q
		}
		return Pending{q}
	}
	cl := &call{done: make(chan struct{})}
	f.inflight[key] = cl
	go f.run(key, spec, impl, card, rulesFor(reg, card), cl)
	return Pending{cl}
}

// actionDeadline is how long one action of actor may run: its own
// ActionDeadline, capped at MaxActionDeadline, or the fetcher's (10 s).
func (f *Fetcher) actionDeadline(actor Actor) time.Duration {
	if d, ok := actor.(ActionDeadliner); ok {
		if v := d.ActionDeadline(); v > 0 {
			return min(v, MaxActionDeadline)
		}
	}
	return f.actDeadline
}

// noRedirect makes a client return a 3xx answer instead of following it.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Act runs actor's action on target of card with the rules of a fetch
// (ADR 0043 Decision 2): the shared semaphore, the action deadline, the
// outbound client of the card's connection and its secret, bound and
// injected as for Fetch (missing_secret before any request). ctx is the
// caller's. It returns nil when the upstream accepted the action.
func (f *Fetcher) Act(ctx context.Context, reg *Registry, card Card, actor Actor, target, action string) (info *ErrorInfo) {
	integrationID, _, _ := SplitType(card.Type)
	sec, err := f.bind(integrationID, secretRuleOf(reg, card.Type), card.Connection)
	if err != nil {
		return errorInfo(err, f.now())
	}
	// The deadline covers the wait for a slot too, so an action never holds
	// its request longer than the deadline.
	deadline := f.actionDeadline(actor)
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	select {
	case f.sem <- struct{}{}:
	case <-ctx.Done():
		return errorInfo(ctx.Err(), f.now())
	}
	defer func() { <-f.sem }()
	defer func() {
		if p := recover(); p != nil {
			info = errorInfo(&Error{Code: CodeInvalidResponse, Err: fmt.Errorf("action panicked: %v", p)}, f.now())
		}
	}()
	env, closeAll := f.env(card.Connection, sec, deadline)
	defer closeAll()
	// A write follows no redirect: a 307/308 would resend the request, and
	// its secret, elsewhere. The 3xx answer itself reaches the actor, which
	// reports it as upstream_status (ADR 0043 amendment).
	env.HTTP.CheckRedirect = noRedirect
	newHTTP := env.NewHTTP
	env.NewHTTP = func() *http.Client {
		c := newHTTP()
		c.CheckRedirect = noRedirect
		return c
	}
	if err := actor.Act(ctx, card, target, action, env); err != nil {
		return errorInfo(err, f.now())
	}
	return nil
}

// minEchoedAddressPart is the shortest path-and-query part of an address
// looked for in values besides the whole address.
const minEchoedAddressPart = 16

// addressParts returns the pieces of an address looked for in values besides
// the whole address, each of at least minEchoedAddressPart bytes: its path and
// query, every path segment and every query value, as written and
// percent-decoded.
func addressParts(address string) []string {
	u, err := url.Parse(address)
	if err != nil {
		return nil
	}
	pq := strings.TrimPrefix(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		pq += "?" + u.RawQuery
	}
	raw := []string{pq}
	for seg := range strings.SplitSeq(u.EscapedPath(), "/") {
		raw = append(raw, seg)
	}
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		_, v, _ := strings.Cut(pair, "=")
		raw = append(raw, v)
	}
	var out []string
	add := func(p string) {
		if len(p) >= minEchoedAddressPart && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, p := range raw {
		add(p)
		if d, err := url.PathUnescape(p); err == nil {
			add(d)
		}
		if d, err := url.QueryUnescape(p); err == nil {
			add(d)
		}
	}
	return out
}

// injected returns sec when the host adds it to requests (a header, a query
// parameter or a session) and nil for an address secret, which only
// Env.ReadAddress uses: the other clients of its card carry no secret.
func injected(sec *boundSecret) *boundSecret {
	if sec != nil && sec.spec.In == SecretInAddress {
		return nil
	}
	return sec
}

// addrTarget is one address connection a card may read: its secret, or the
// error that keeps it from being read (no usable secret).
type addrTarget struct {
	sec *boundSecret
	err error
}

// addressTargets lists the address connections of a card: its single
// connection and the connections of a card with several (ADR 0060).
func addressTargets(conn *Connection, sec *boundSecret, conns boundConns) map[string]addrTarget {
	out := map[string]addrTarget{}
	if conn != nil && sec != nil && sec.spec.In == SecretInAddress {
		out[conn.ID] = addrTarget{sec: sec}
	}
	for _, c := range conns {
		if c.address {
			out[c.conn.ID] = addrTarget{sec: c.sec, err: c.err}
		}
	}
	return out
}

// addressHeaders are the only request headers an address fetch sends on any
// hop besides the transport's own.
var addressHeaders = map[string]bool{"Accept": true, "Accept-Language": true, "User-Agent": true}

// addressReader is Env.ReadAddress over targets.
func (f *Fetcher) addressReader(targets map[string]addrTarget) func(context.Context, string, AddressRequest) ([]byte, error) {
	return func(ctx context.Context, connID string, req AddressRequest) ([]byte, error) {
		t, ok := targets[connID]
		switch {
		case !ok:
			return nil, &Error{Code: CodeNotConfigured}
		case t.err != nil:
			return nil, codeOnly(t.err, f.now())
		case t.sec == nil:
			return nil, &Error{Code: CodeMissingSecret}
		}
		return f.readAddress(ctx, t.sec.secret.Value, req)
	}
}

// codeOnly keeps the code and status of err and drops the cause: Go's errors
// print the URL they were about (ADR 0063 Decision 4).
func codeOnly(err error, at time.Time) *Error {
	info := errorInfo(err, at)
	return &Error{Code: info.Code, Status: info.Status}
}

// readAddress is one address fetch (ADR 0063 Decision 4): a GET on a client of
// its own, redirects checked more strictly than other requests, the body
// alone as the answer and errors that are codes only.
func (f *Fetcher) readAddress(ctx context.Context, address string, req AddressRequest) ([]byte, error) {
	if len(req.Accept) > 200 || strings.ContainsFunc(req.Accept, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
		return nil, &Error{Code: CodeNotConfigured}
	}
	limit := req.MaxBytes
	if limit <= 0 || limit > MaxAddressBody {
		limit = MaxAddressBody
	}
	client := f.clientFor(nil, nil, 0)
	defer client.CloseIdleConnections()
	follow := client.CheckRedirect
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if err := follow(r, via); err != nil {
			return err
		}
		// Never from https down to http, on any earlier hop either.
		if r.URL.Scheme != "https" && slices.ContainsFunc(via, func(v *http.Request) bool { return v.URL.Scheme == "https" }) {
			return outbound.ErrBlocked
		}
		for name := range r.Header {
			if !addressHeaders[http.CanonicalHeaderKey(name)] {
				r.Header.Del(name)
			}
		}
		return nil
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, &Error{Code: CodeMissingSecret}
	}
	if req.Accept != "" {
		hr.Header.Set("Accept", req.Accept)
	}
	resp, err := client.Do(hr)
	if err != nil {
		return nil, codeOnly(err, f.now())
	}
	defer func() { _ = resp.Body.Close() }()
	if err := StatusError(resp.StatusCode); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, codeOnly(err, f.now())
	}
	if int64(len(body)) > limit {
		return nil, &Error{Code: CodeInvalidResponse}
	}
	return body, nil
}
