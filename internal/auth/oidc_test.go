package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth/oidctest"
)

const oidcDiscovery = "/.well-known/openid-configuration"

func testOIDC(p *oidctest.Provider, now func() time.Time) *OIDC {
	return NewOIDC(OIDCConfig{
		Issuer:       p.Issuer,
		ClientID:     oidctest.ClientID,
		ClientSecret: oidctest.ClientSecret,
		RedirectURL:  "https://navidock.test/api/auth/oidc/callback",
		Name:         "Authentik",
	}, p.Client(), now)
}

func TestOIDCDiscoveryIsLazyAndCached(t *testing.T) {
	p := oidctest.New(t)
	o := testOIDC(p, time.Now)
	if n := p.Hits(oidcDiscovery); n != 0 {
		t.Fatalf("discovery ran %d times before the first SSO request", n)
	}
	for range 3 {
		if _, err := o.discover(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n := p.Hits(oidcDiscovery); n != 1 {
		t.Fatalf("discovery ran %d times, want 1 (cached)", n)
	}
}

func TestOIDCDiscoveryWaitsAfterAFailure(t *testing.T) {
	p := oidctest.New(t)
	clock := newClock()
	o := testOIDC(p, clock.Now)
	p.Set(oidctest.Knobs{DiscoveryDown: true})
	if _, err := o.discover(t.Context()); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("err = %v, want ErrOIDCUnavailable", err)
	}
	p.Set(oidctest.Knobs{})
	clock.Advance(29 * time.Second)
	if _, err := o.discover(t.Context()); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("retry before 30 s: err = %v", err)
	}
	if n := p.Hits(oidcDiscovery); n != 1 {
		t.Fatalf("discovery ran %d times within 30 s, want 1", n)
	}
	clock.Advance(time.Second)
	if _, err := o.discover(t.Context()); err != nil {
		t.Fatalf("retry after 30 s: %v", err)
	}
}

func TestOIDCDiscoveryRefused(t *testing.T) {
	for name, k := range map[string]func(p *oidctest.Provider) oidctest.Knobs{
		"issuer with a trailing slash": func(p *oidctest.Provider) oidctest.Knobs {
			return oidctest.Knobs{DiscoveryIssuer: p.Issuer + "/"}
		},
		"another issuer": func(*oidctest.Provider) oidctest.Knobs {
			return oidctest.Knobs{DiscoveryIssuer: "https://evil.example"}
		},
		"over 1 MiB": func(*oidctest.Provider) oidctest.Knobs { return oidctest.Knobs{Huge: true} },
	} {
		t.Run(name, func(t *testing.T) {
			p := oidctest.New(t)
			p.Set(k(p))
			if _, err := testOIDC(p, time.Now).discover(t.Context()); !errors.Is(err, ErrOIDCUnavailable) {
				t.Fatalf("err = %v, want ErrOIDCUnavailable", err)
			}
		})
	}
}

func TestOIDCFinishChecksTheToken(t *testing.T) {
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	past := time.Now().Add(-time.Hour).Unix()

	for _, tc := range []struct {
		name  string
		knobs func(p *oidctest.Provider) oidctest.Knobs
		// verifier sent with the code; empty means the right one.
		verifier, nonce string
		ok              bool
	}{
		{name: "valid RS256", ok: true},
		{name: "valid ES256", knobs: knobs(oidctest.Knobs{Alg: "ES256"}), ok: true},
		{name: "several audiences with our azp", knobs: claims(map[string]any{
			"aud": []string{"other", oidctest.ClientID}, "azp": oidctest.ClientID}), ok: true},
		{name: "token endpoint error", knobs: knobs(oidctest.Knobs{TokenError: true})},
		{name: "wrong PKCE verifier", verifier: "another-verifier-another-verifier-another"},
		{name: "no id_token", knobs: knobs(oidctest.Knobs{NoIDToken: true})},
		{name: "bad signature", knobs: knobs(oidctest.Knobs{WrongKey: true})},
		{name: "alg none", knobs: knobs(oidctest.Knobs{Alg: "none"})},
		{name: "alg HS256", knobs: knobs(oidctest.Knobs{Alg: "HS256"})},
		{name: "wrong iss", knobs: claims(map[string]any{"iss": "https://evil.example"})},
		{name: "aud without our client", knobs: claims(map[string]any{"aud": "other"})},
		{name: "several audiences, wrong azp", knobs: claims(map[string]any{
			"aud": []string{"other", oidctest.ClientID}, "azp": "other"})},
		{name: "several audiences, no azp", knobs: claims(map[string]any{
			"aud": []string{"other", oidctest.ClientID}})},
		{name: "azp of another client", knobs: claims(map[string]any{"azp": "other"})},
		{name: "expired", knobs: claims(map[string]any{"exp": past})},
		{name: "wrong nonce", nonce: "another-nonce"},
		{name: "no nonce", knobs: claims(map[string]any{"nonce": nil})},
		{name: "no sub", knobs: claims(map[string]any{"sub": nil})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := oidctest.New(t)
			if tc.knobs != nil {
				p.Set(tc.knobs(p))
			}
			o := testOIDC(p, time.Now)
			code := p.Code("n-0S6_WzA2Mj", challenge)
			sent, nonce := verifier, "n-0S6_WzA2Mj"
			if tc.verifier != "" {
				sent = tc.verifier
			}
			if tc.nonce != "" {
				nonce = tc.nonce
			}
			id, err := o.finish(t.Context(), code, sent, nonce)
			if !tc.ok {
				if !errors.Is(err, ErrOIDCFailed) {
					t.Fatalf("err = %v, want ErrOIDCFailed", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if id != (Identity{Iss: p.Issuer, Sub: "248289761001"}) {
				t.Fatalf("identity = %+v", id)
			}
			if p.Verifier() != verifier {
				t.Fatalf("token request verifier = %q", p.Verifier())
			}
		})
	}
}

func TestOIDCFinishWithTheProviderDown(t *testing.T) {
	p := oidctest.New(t)
	p.Set(oidctest.Knobs{DiscoveryDown: true})
	if _, err := testOIDC(p, time.Now).finish(t.Context(), "code", "verifier", "nonce"); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("err = %v, want ErrOIDCUnavailable", err)
	}
}

func knobs(k oidctest.Knobs) func(*oidctest.Provider) oidctest.Knobs {
	return func(*oidctest.Provider) oidctest.Knobs { return k }
}

func claims(c map[string]any) func(*oidctest.Provider) oidctest.Knobs {
	return knobs(oidctest.Knobs{Claims: c})
}
