package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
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
	for i := range 101 {
		_, s, err := o.Start(t.Context(), Flow{ClientIP: fmt.Sprintf("10.0.%d.%d", i/200, i%200)})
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

func TestOIDCFlowsPerAddress(t *testing.T) {
	p := oidctest.New(t)
	clock := newClock()
	o := testOIDC(p, clock.Now)
	_, other, err := o.Start(t.Context(), Flow{ClientIP: "192.168.1.9"})
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	for range 10 {
		clock.Advance(6 * time.Second) // keep within the rate
		_, s, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.1"})
		if err != nil {
			t.Fatal(err)
		}
		mine = append(mine, s)
	}
	clock.Advance(6 * time.Second)
	if _, _, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Take(mine[0]); !errors.Is(err, ErrOIDCExpired) {
		t.Fatal("an address kept more than 10 flows")
	}
	if _, err := o.Take(other); err != nil {
		t.Fatalf("another address's flow was evicted: %v", err)
	}
}

func TestOIDCStartIsRateLimited(t *testing.T) {
	p := oidctest.New(t)
	clock := newClock()
	o := testOIDC(p, clock.Now)
	for range 10 {
		if _, _, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.1"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.1"}); !errors.Is(err, ErrOIDCRateLimited) {
		t.Fatalf("11th start err = %v, want ErrOIDCRateLimited", err)
	}
	if _, _, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.2"}); err != nil {
		t.Fatalf("another address: %v", err)
	}
	clock.Advance(6 * time.Second)
	if _, _, err := o.Start(t.Context(), Flow{ClientIP: "10.0.0.1"}); err != nil {
		t.Fatalf("after 6 s: %v", err)
	}
}

func TestOIDCDiscoveryIgnoresACancelledRequest(t *testing.T) {
	p := oidctest.New(t)
	o := testOIDC(p, newClock().Now)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := o.discover(ctx); err != nil {
		t.Fatalf("discovery for a request that went away: %v", err)
	}
	if !o.failedAt.IsZero() {
		t.Fatal("a cancelled request recorded a discovery failure")
	}
}

func TestOIDCCallDeadline(t *testing.T) {
	old := oidcCallTimeout
	oidcCallTimeout = 200 * time.Millisecond
	t.Cleanup(func() { oidcCallTimeout = old })
	p := oidctest.New(t)
	p.Set(oidctest.Knobs{Stall: 5 * time.Second})
	o := testOIDC(p, time.Now)
	if o.client.Timeout != 200*time.Millisecond {
		t.Fatalf("client timeout = %v", o.client.Timeout)
	}
	start := time.Now()
	if _, err := o.discover(t.Context()); !errors.Is(err, ErrOIDCUnavailable) {
		t.Fatalf("err = %v, want ErrOIDCUnavailable", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("a stalled provider held the call for %v", d)
	}
}

// emptyReads returns (0, nil) forever.
type emptyReads struct{}

func (emptyReads) Read([]byte) (int, error) { return 0, nil }
func (emptyReads) Close() error             { return nil }

func TestCappedBodyFailsWithoutProof(t *testing.T) {
	b := &limitedBody{rc: io.NopCloser(strings.NewReader("abc")), left: 3}
	if data, err := io.ReadAll(b); err != nil || string(data) != "abc" {
		t.Fatalf("exactly at the cap: %q %v", data, err)
	}
	b = &limitedBody{rc: io.NopCloser(strings.NewReader("abcd")), left: 3}
	if _, err := io.ReadAll(b); !errors.Is(err, errTooLarge) {
		t.Fatalf("over the cap: %v", err)
	}
	b = &limitedBody{rc: emptyReads{}, left: 0}
	if n, err := b.Read(make([]byte, 8)); n != 0 || err == nil {
		t.Fatalf("an empty probe read %d, %v; want an error", n, err)
	}
}
