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
)

const (
	oidcCallTimeout   = 10 * time.Second
	oidcMaxBody       = 1 << 20
	oidcDiscoverPause = 30 * time.Second
	oidcFlowTTL       = 10 * time.Minute
	oidcMaxFlows      = 100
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

	nonce, verifier string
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
	return &OIDC{cfg: cfg, client: &capped, now: now, pending: map[string]*Flow{}}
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

// Start keeps f as a new flow and returns the provider URL to send the
// browser to and the flow's state, which the caller binds to the browser
// with a cookie. The state and nonce carry 256 random bits each; the PKCE
// verifier never leaves the server.
func (o *OIDC) Start(ctx context.Context, f Flow) (authURL, state string, err error) {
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
	for len(o.pending) >= oidcMaxFlows {
		oldest := ""
		for s, old := range o.pending {
			if oldest == "" || old.started.Before(o.pending[oldest].started) {
				oldest = s
			}
		}
		delete(o.pending, oldest)
	}
	o.pending[state] = &f
	return authURL, state, nil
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
// differs from the configured one in any way.
func (o *OIDC) discover(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	if !o.failedAt.IsZero() && o.now().Sub(o.failedAt) < oidcDiscoverPause {
		return nil, ErrOIDCUnavailable
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, o.client), oidcCallTimeout)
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
		// Anything past the cap is an error, not a silent cut.
		var one [1]byte
		if n, _ := b.rc.Read(one[:]); n > 0 {
			return 0, errTooLarge
		}
		return b.rc.Read(p)
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }
