package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"context"
	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// privateCardFake is a public integration whose "fake.conn" card type is
// private (ADR 0065); "fake.counter" stays public.
type privateCardFake struct {
	integrationtest.Counter
	fetches *atomic.Int32
}

func (p privateCardFake) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	p.fetches.Add(1)
	return p.Counter.Fetch(ctx, card, env)
}

func (p privateCardFake) Manifest() integration.Manifest {
	m := p.Counter.Manifest()
	m.Cards = append([]integration.CardSpec(nil), m.Cards...)
	for i := range m.Cards {
		if m.Cards[i].Type == "fake.conn" {
			m.Cards[i].Private = true
		}
	}
	s := *m.Connection.Secret
	s.Optional = true
	m.Connection.Secret = &s
	return m
}

// privateCardServer serves a document with one public (c0) and one private
// (c1) card of privateCardFake behind gate.
func privateCardServer(t *testing.T, gate Gate) (http.Handler, *atomic.Int32) {
	t.Helper()
	fetches := &atomic.Int32{}
	reg, err := integration.NewRegistry(privateCardFake{fetches: fetches})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(`{"version":` + fmt.Sprint(config.CurrentVersion) + `,"connections":[` +
		`{"id":"k1","integration":"fake","name":"NAS","options":{"url":"http://192.168.1.10:5000"}}],` +
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"c0","type":"fake.counter","w":1,"h":1,"options":{"label":"Pub"}},` +
		`{"id":"c1","type":"fake.conn","w":1,"h":1,"options":{"connection":"k1","limit":2}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate}), fetches
}

// ADR 0065, /api/values: a private card type of a public integration is not
// fetched for guests; the integration's other cards are.
func TestValuesPrivateCardType(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		h, fetches := privateCardServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		got := valuesOf2(t, h)
		if r := got["c1"]; r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("c1 = %+v, want sign_in_required", r)
		}
		if r := got["c0"]; r.Value == nil || r.Error != nil {
			t.Errorf("c0 = %+v, want a value", r)
		}
		if n := fetches.Load(); n != 1 {
			t.Errorf("%d fetches, want 1 (only the public card)", n)
		}
	})
	t.Run("signed in or login off", func(t *testing.T) {
		h, _ := privateCardServer(t, &fakeGate{})
		for id, r := range valuesOf2(t, h) {
			if r.Value == nil || r.Error != nil {
				t.Errorf("%s = %+v, want a value", id, r)
			}
		}
	})
}

// ADR 0065, /api/config: the guest copy keeps the options of the public card
// and empties those of the private one.
func TestConfigPrivateCardType(t *testing.T) {
	h, _ := privateCardServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
	doc, _ := getDoc(t, h)
	if got := cardOptions(doc, "c1"); got != `{}` {
		t.Errorf("private card options = %s, want {}", got)
	}
	if got := cardOptions(doc, "c0"); got != `{"label":"Pub"}` {
		t.Errorf("public card options = %s, want kept", got)
	}
}

// The catalog serves the flag on the card spec.
func TestIntegrationsServePrivateCard(t *testing.T) {
	h, _ := privateCardServer(t, nil)
	res := do(t, h, http.MethodGet, "/api/integrations")
	body := res.Body.String()
	if !strings.Contains(body, `"private":true`) {
		t.Errorf("/api/integrations lacks the card's private flag:\n%s", body)
	}
	if strings.Count(body, `"private":true`) != 1 {
		t.Errorf("only one card is private:\n%s", body)
	}
}

func valuesOf2(t *testing.T, h http.Handler) map[string]integration.Result {
	t.Helper()
	res := do(t, h, http.MethodGet, "/api/values?cards=c0,c1")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}
