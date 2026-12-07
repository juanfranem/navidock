package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth/oidctest"
)

func TestOIDCStartBuildsTheAuthorizationURL(t *testing.T) {
	p := oidctest.New(t)
	o := testOIDC(p, time.Now)
	raw, state, err := o.Start(t.Context(), Flow{Next: "/b/home"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Scheme + "://" + u.Host + u.Path; got != p.Issuer+"/authorize" {
		t.Fatalf("endpoint = %s", got)
	}
	q := u.Query()
	for k, want := range map[string]string{
		"response_type": "code", "client_id": oidctest.ClientID, "scope": "openid",
		"redirect_uri": "https://navidock.test/api/auth/oidc/callback", "code_challenge_method": "S256",
		"state": state,
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	for _, k := range []string{"state", "nonce"} {
		b, err := base64.RawURLEncoding.DecodeString(q.Get(k))
		if err != nil || len(b) < 16 {
			t.Errorf("%s = %q, want ≥ 128 random bits", k, q.Get(k))
		}
	}
	f, err := o.Take(state)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(f.verifier))
	if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || q.Get("nonce") != f.nonce {
		t.Fatal("challenge or nonce do not match the kept flow")
	}
	if f.Next != "/b/home" {
		t.Fatalf("next = %q", f.Next)
	}
}

func TestOIDCFlowsAreSingleUseAndExpire(t *testing.T) {
	p := oidctest.New(t)
	clock := newClock()
	o := testOIDC(p, clock.Now)
	_, state, err := o.Start(t.Context(), Flow{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.Take(state); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Take(state); !errors.Is(err, ErrOIDCExpired) {
		t.Fatalf("second use err = %v, want ErrOIDCExpired", err)
	}
	if _, err := o.Take("unknown"); !errors.Is(err, ErrOIDCExpired) {
		t.Fatalf("unknown state err = %v", err)
	}
	_, state, _ = o.Start(t.Context(), Flow{})
	clock.Advance(10*time.Minute + time.Second)
	if _, err := o.Take(state); !errors.Is(err, ErrOIDCExpired) {
		t.Fatalf("old flow err = %v, want ErrOIDCExpired", err)
	}
}

func TestOIDCKeepsAtMost100Flows(t *testing.T) {
	p := oidctest.New(t)
	clock := newClock()
	o := testOIDC(p, clock.Now)
	var states []string
	for range 101 {
		_, s, err := o.Start(t.Context(), Flow{})
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, s)
		clock.Advance(time.Millisecond)
	}
	if n := o.pendingCount(); n != 100 {
		t.Fatalf("pending = %d, want 100", n)
	}
	if _, err := o.Take(states[0]); !errors.Is(err, ErrOIDCExpired) {
		t.Fatal("the oldest flow was not evicted")
	}
	if _, err := o.Take(states[100]); err != nil {
		t.Fatalf("newest flow: %v", err)
	}
}

func TestOIDCStartWithTheProviderDown(t *testing.T) {
	p := oidctest.New(t)
	p.Set(oidctest.Knobs{DiscoveryDown: true})
	o := testOIDC(p, time.Now)
	if _, _, err := o.Start(t.Context(), Flow{}); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("err = %v, want ErrOIDCUnavailable", err)
	}
	if o.pendingCount() != 0 {
		t.Fatal("a flow was kept although the provider is down")
	}
}

func TestOIDCExchangeUsesTheFlow(t *testing.T) {
	p := oidctest.New(t)
	o := testOIDC(p, time.Now)
	raw, state, err := o.Start(t.Context(), Flow{})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	code := p.Code(q.Get("nonce"), q.Get("code_challenge"))
	f, err := o.Take(state)
	if err != nil {
		t.Fatal(err)
	}
	id, err := o.Exchange(t.Context(), f, code)
	if err != nil {
		t.Fatal(err)
	}
	if id.Iss != p.Issuer || p.Verifier() != f.verifier {
		t.Fatalf("identity %+v, verifier sent %q", id, p.Verifier())
	}
}
