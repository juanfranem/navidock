package auth

import (
	"context"
	"crypto/subtle"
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

// OIDC sign-in (M3e1, ADR 0020). This file holds the parts that hold under
// every answer to the open questions (#42): lazy discovery and the checks on
// the code exchange and the ID token. How flows are started and kept, and
// how identities map to users, come with those answers.

var (
	// ErrOIDCUnavailable means the provider could not be discovered (down,
	// wrong issuer, oversized answer) or is in its retry pause.
	ErrOIDCUnavailable = errors.New("auth: OIDC provider unavailable")
	// ErrOIDCFailed means the code exchange or an ID token check failed.
	ErrOIDCFailed = errors.New("auth: OIDC sign-in failed")
)

const (
	oidcCallTimeout   = 10 * time.Second
	oidcMaxBody       = 1 << 20
	oidcDiscoverPause = 30 * time.Second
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
	return &OIDC{cfg: cfg, client: &capped, now: now}
}

// Name is the provider's display name.
func (o *OIDC) Name() string { return o.cfg.Name }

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
	conf := oauth2.Config{
		ClientID:     o.cfg.ClientID,
		ClientSecret: o.cfg.ClientSecret,
		RedirectURL:  o.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID},
	}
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
