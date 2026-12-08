package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// privateFake is the fake integration marked private, with an optional
// connection secret (ADR 0045).
type privateFake struct {
	integrationtest.Counter
	fetches *atomic.Int32
}

func (p privateFake) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	p.fetches.Add(1)
	return p.Counter.Fetch(ctx, card, env)
}

func (p privateFake) Manifest() integration.Manifest {
	m := p.Counter.Manifest()
	m.Private = true
	s := *m.Connection.Secret
	s.Optional = true
	m.Connection.Secret = &s
	return m
}

// privateServer serves connDoc with privateFake, no secrets saved, behind
// gate.
func privateServer(t *testing.T, gate Gate) (http.Handler, *atomic.Int32) {
	t.Helper()
	fetches := &atomic.Int32{}
	reg, err := integration.NewRegistry(privateFake{fetches: fetches})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, connDoc(t, false)); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate}), fetches
}

func valuesOf(t *testing.T, h http.Handler) map[string]integration.Result {
	t.Helper()
	res := do(t, h, http.MethodGet, "/api/values?cards=c1,c3")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// A card whose connection's secret is optional is fetched without one.
func TestValuesOptionalSecret(t *testing.T) {
	h, _ := privateServer(t, nil)
	for id, r := range valuesOf(t, h) {
		if r.Error != nil || r.Value == nil {
			t.Errorf("%s = %+v, want a value without a secret", id, r)
		}
	}
}

// ADR 0033 Q7 = B: cards of a private integration are neither fetched nor
// served to callers without write access.
func TestValuesPrivateIntegration(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		h, fetches := privateServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		got := valuesOf(t, h)
		if len(got) != 2 {
			t.Fatalf("answered %v", got)
		}
		for id, r := range got {
			if r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
				t.Errorf("%s = %+v, want sign_in_required", id, r)
			}
		}
		if n := fetches.Load(); n != 0 {
			t.Errorf("%d fetches for a guest", n)
		}
	})
	t.Run("signed in", func(t *testing.T) {
		h, _ := privateServer(t, &fakeGate{})
		for id, r := range valuesOf(t, h) {
			if r.Value == nil || r.Error != nil {
				t.Errorf("%s = %+v, want a value", id, r)
			}
		}
	})
}
