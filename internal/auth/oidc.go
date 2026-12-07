package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDC sign-in (M3e1, ADR 0020): lazy discovery, flows kept in memory
// (Q5 = A) and the checks on the code exchange and the ID token. Identities
// map to users through links (links.go).

var (
	// ErrOIDCUnavailable means the provider could not be discovered (down,
	// wrong issuer, oversized answer) or is in its retry pause.
	ErrOIDCUnavailable = errors.New("auth: OIDC provider unavailable")
	// ErrOIDCFailed means the code exchange or an ID token check failed.
	ErrOIDCFailed = errors.New("auth: OIDC sign-in failed")
	// ErrOIDCExpired means the flow is unknown, already used or too old.
	ErrOIDCExpired = errors.New("auth: OIDC flow expired")
	// ErrOIDCRateLimited means the client address started too many flows.
	ErrOIDCRateLimited = errors.New("auth: too many OIDC sign-in attempts")
)

// oidcCallTimeout bounds every provider call (a variable so tests can
// shorten it).
var oidcCallTimeout = 10 * time.Second

const (
	oidcMaxBody       = 1 << 20
	oidcDiscoverPause = 30 * time.Second
	oidcFlowTTL       = 10 * time.Minute
	oidcMaxFlows      = 100
	// Each client address (throttle key) may hold 10 pending flows and
	// start a flow every 6 s on average, in bursts of up to 10, so one
	// address cannot push everyone else's flows out of the table.
	oidcFlowsPerIP = 10
	oidcStartBurst = 10
	oidcStartEvery = 6 * time.Second
	oidcMaxBuckets = 1000
)

// OIDCConfig is the operator's provider setup.
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	// Name is shown on the "Sign in with …" button.
	Name string
}

// Identity is a verified provider identity: only iss+sub is stable and
// unique (OIDC Core §5.7).
type Identity struct {
	Iss string `json:"iss"`
	Sub string `json:"sub"`
}

// OIDC talks to one provider. Discovery runs on the first sign-in attempt,
// not at startup, so a provider outage never stops NaviDock.
type OIDC struct {
	cfg    OIDCConfig
	client *http.Client
	now    func() time.Time

	mu       sync.Mutex
	provider *oidc.Provider
	failedAt time.Time

	flowMu  sync.Mutex
	pending map[string]*Flow
	buckets map[string]*startBucket
}

// startBucket is a token bucket of flow starts for one client address.
type startBucket struct {
	tokens float64
	at     time.Time
}

// Flow is one sign-in or link round trip, kept in memory between the
// redirect to the provider and the callback.
type Flow struct {
	// Next is the page to return to after signing in (already checked).
	Next string
	// LinkUser is set when the flow links an identity to this user, and
	// Session is the session token that started it, which must still be
	// valid at the callback.
	LinkUser, Session string
	// ClientIP is the address that started the flow, for the per-address
	// limits.
	ClientIP string

	nonce, verifier string
	ipKey           string
	started         time.Time
}

// NewOIDC uses client for every provider call, capped at 10 s and 1 MiB per
// answer. now is the clock (time.Now in production).
func NewOIDC(cfg OIDCConfig, client *http.Client, now func() time.Time) *OIDC {
	capped := *client
	if capped.Timeout == 0 || capped.Timeout > oidcCallTimeout {
		capped.Timeout = oidcCallTimeout
	}
	base := capped.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	capped.Transport = capBody{base}
	return &OIDC{cfg: cfg, client: &capped, now: now, pending: map[string]*Flow{}, buckets: map[string]*startBucket{}}
}

// Name is the provider's display name.
func (o *OIDC) Name() string { return o.cfg.Name }

// Issuer is the configured issuer: a link counts only for this one.
func (o *OIDC) Issuer() string { return o.cfg.Issuer }

func (o *OIDC) oauth2Config(p *oidc.Provider) oauth2.Config {
	return oauth2.Config{
		ClientID:     o.cfg.ClientID,
		ClientSecret: o.cfg.ClientSecret,
		RedirectURL:  o.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID},
	}
}

// SecureCookies reports whether the redirect URL is https: the browser then
// reaches NaviDock over https, so the flow cookie can be Secure.
func (o *OIDC) SecureCookies() bool { return strings.HasPrefix(o.cfg.RedirectURL, "https://") }

// Start keeps f as a new flow and returns the provider URL to send the
// browser to and the flow's state, which the caller binds to the browser
// with a cookie. The state and nonce carry 256 random bits each; the PKCE
// verifier never leaves the server. A client address over its rate gets
// ErrOIDCRateLimited.
func (o *OIDC) Start(ctx context.Context, f Flow) (authURL, state string, err error) {
	f.ipKey = ipKey(f.ClientIP)
	if !o.allowStart(f.ipKey) {
		return "", "", ErrOIDCRateLimited
	}
	p, err := o.discover(ctx)
	if err != nil {
		return "", "", err
	}
	state, f.nonce, f.verifier = randomToken(), randomToken(), oauth2.GenerateVerifier()
	f.started = o.now()
	conf := o.oauth2Config(p)
	authURL = conf.AuthCodeURL(state, oidc.Nonce(f.nonce), oauth2.S256ChallengeOption(f.verifier))

	o.flowMu.Lock()
	defer o.flowMu.Unlock()
	for s, old := range o.pending {
		if o.now().Sub(old.started) >= oidcFlowTTL {
			delete(o.pending, s)
		}
	}
	// This address's oldest flow goes first; only then the oldest of all.
	for o.evictOldest(func(g *Flow) bool { return g.ipKey == f.ipKey }, oidcFlowsPerIP) {
	}
	for o.evictOldest(func(*Flow) bool { return true }, oidcMaxFlows) {
	}
	o.pending[state] = &f
	return authURL, state, nil
}

// evictOldest removes the oldest flow among those matching when they are
// at least limit, and reports whether it did; called with flowMu held.
func (o *OIDC) evictOldest(match func(*Flow) bool, limit int) bool {
	oldest, n := "", 0
	for s, g := range o.pending {
		if !match(g) {
			continue
		}
		n++
		if oldest == "" || g.started.Before(o.pending[oldest].started) {
			oldest = s
		}
	}
	if n < limit {
		return false
	}
	delete(o.pending, oldest)
	return true
}

// allowStart takes a token from the address's bucket.
func (o *OIDC) allowStart(key string) bool {
	o.flowMu.Lock()
	defer o.flowMu.Unlock()
	now := o.now()
	refill := func(b *startBucket) {
		b.tokens = min(oidcStartBurst, b.tokens+float64(now.Sub(b.at))/float64(oidcStartEvery))
		b.at = now
	}
	if len(o.buckets) >= oidcMaxBuckets {
		for k, b := range o.buckets {
			if refill(b); b.tokens >= oidcStartBurst {
				delete(o.buckets, k)
			}
		}
	}
	b := o.buckets[key]
	if b == nil {
		if len(o.buckets) >= oidcMaxBuckets {
			return false // every tracked address is busy: refuse newcomers too
		}
		b = &startBucket{tokens: oidcStartBurst, at: now}
		o.buckets[key] = b
	}
	refill(b)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Take removes and returns the flow of state: each flow is used once, and
// only within 10 minutes.
func (o *OIDC) Take(state string) (*Flow, error) {
	o.flowMu.Lock()
	defer o.flowMu.Unlock()
	f := o.pending[state]
	if f == nil {
		return nil, ErrOIDCExpired
	}
	delete(o.pending, state)
	if o.now().Sub(f.started) >= oidcFlowTTL {
		return nil, ErrOIDCExpired
	}
	return f, nil
}

func (o *OIDC) pendingCount() int {
	o.flowMu.Lock()
	defer o.flowMu.Unlock()
	return len(o.pending)
}

// Exchange redeems code for the flow and returns the verified identity.
func (o *OIDC) Exchange(ctx context.Context, f *Flow, code string) (Identity, error) {
	return o.finish(ctx, code, f.verifier, f.nonce)
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}

// discover returns the provider, fetching its discovery document once. A
// failure is not cached, but the next attempt waits 30 s so reloads do not
// hammer a provider that is down. go-oidc refuses a document whose issuer
// differs from the configured one in any way. The fetch does not follow
// the request's cancellation (only the 10 s deadline), so a visitor who
// goes away cannot make the provider look down for everyone.
func (o *OIDC) discover(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	if !o.failedAt.IsZero() && o.now().Sub(o.failedAt) < oidcDiscoverPause {
		return nil, ErrOIDCUnavailable
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(context.WithoutCancel(ctx), o.client), oidcCallTimeout)
	defer cancel()
	p, err := oidc.NewProvider(ctx, o.cfg.Issuer)
	if err != nil {
		o.failedAt = o.now()
		slog.Warn("auth: OIDC discovery failed", "issuer", o.cfg.Issuer, "err", err)
		return nil, ErrOIDCUnavailable
	}
	o.provider = p
	return p, nil
}

// finish exchanges code with the flow's PKCE verifier and checks the ID
// token: signature with an algorithm the provider advertises (never none or
// HMAC), issuer, audience, azp, expiry and the flow's nonce.
func (o *OIDC) finish(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	p, err := o.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, o.client), oidcCallTimeout)
	defer cancel()
	conf := o.oauth2Config(p)
	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, failed("code exchange", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, failed("token response", errors.New("no id_token"))
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID, Now: o.now}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, failed("id token", err)
	}
	var extra struct {
		Azp string `json:"azp"`
	}
	if err := idt.Claims(&extra); err != nil {
		return Identity{}, failed("id token claims", err)
	}
	// OIDC Core §3.1.3.7: with several audiences azp is required, and when
	// present it must be this client.
	if (len(idt.Audience) > 1 || extra.Azp != "") && extra.Azp != o.cfg.ClientID {
		return Identity{}, failed("id token", errors.New("azp is not this client"))
	}
	if nonce == "" || subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(nonce)) != 1 {
		return Identity{}, failed("id token", errors.New("nonce mismatch"))
	}
	if idt.Subject == "" {
		return Identity{}, failed("id token", errors.New("no sub"))
	}
	return Identity{Iss: idt.Issuer, Sub: idt.Subject}, nil
}

// failed logs why (never tokens, codes or the secret) and returns the
// generic error the user sees.
func failed(step string, err error) error {
	slog.Warn("auth: OIDC sign-in failed", "step", step, "err", err)
	return fmt.Errorf("%w: %s", ErrOIDCFailed, step)
}

// capBody refuses provider answers over 1 MiB.
type capBody struct{ base http.RoundTripper }

func (c capBody) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := c.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	res.Body = &limitedBody{rc: res.Body, left: oidcMaxBody}
	return res, nil
}

type limitedBody struct {
	rc   io.ReadCloser
	left int64
}

var errTooLarge = errors.New("auth: OIDC provider answer over 1 MiB")

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		// Anything past the cap is an error, not a silent cut; a probe that
		// reads nothing without an error proves nothing, so it fails too.
		var one [1]byte
		n, err := b.rc.Read(one[:])
		if n > 0 || err == nil {
			return 0, errTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }
