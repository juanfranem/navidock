package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// valuesServer has a fake card "f1", a link card "l1" and the fetcher.
func valuesServer(t *testing.T) (http.Handler, *integration.Fetcher, *config.Store) {
	t.Helper()
	reg := integrationtest.Catalog()
	store, err := config.Load(t.TempDir(), config.WithIntegrations(reg))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(`{"version":7,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"f1","type":"fake.counter","w":1,"h":1,"options":{"label":"A"}},` +
		`{"id":"l1","type":"link","w":1,"h":1,"options":{"label":"L","url":"https://l.lan"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(reg, integration.FetcherOptions{UserAgent: "t"})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: reg, Values: fetcher}), fetcher, store
}

func TestValues(t *testing.T) {
	h, _, _ := valuesServer(t)
	res := do(t, h, http.MethodGet, "/api/values?cards=f1,l1,nope")
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, Cache-Control %q", res.Code, res.Header().Get("Cache-Control"))
	}
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("answered %d cards, want only f1: %s", len(got), res.Body)
	}
	f1 := got["f1"]
	if f1.Value == nil || f1.FetchedAt == nil || f1.Stale || f1.Error != nil {
		t.Fatalf("f1 = %s", res.Body)
	}
	for _, want := range []string{`"value":{"data":{"items":[]}}`, `"stale":false`, `"error":null`} {
		if !strings.Contains(res.Body.String(), want) {
			t.Errorf("body lacks %s: %s", want, res.Body)
		}
	}
}

func TestValuesLimitsAndMethods(t *testing.T) {
	h, _, _ := valuesServer(t)
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = "x"
	}
	if res := do(t, h, http.MethodGet, "/api/values?cards="+strings.Join(ids, ",")); res.Code != http.StatusBadRequest {
		t.Fatalf("201 ids: %d", res.Code)
	}
	if res := do(t, h, http.MethodGet, "/api/values"); res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != "{}" {
		t.Fatalf("no ids: %d %s", res.Code, res.Body)
	}
	res := do(t, h, http.MethodPost, "/api/values")
	if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET" {
		t.Fatalf("POST: %d Allow %q", res.Code, res.Header().Get("Allow"))
	}
}

func TestValuesLeavesOutSlowCards(t *testing.T) {
	old := valuesDeadline
	valuesDeadline = time.Millisecond
	defer func() { valuesDeadline = old }()
	slowReg, err := integration.NewRegistry(slow{})
	if err != nil {
		t.Fatal(err)
	}
	reg := integration.NewCatalog(slowReg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(reg))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, _ := config.Decode(strings.NewReader(`{"version":7,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"s1c","type":"slow.card","w":1,"h":1,"options":{}}]}]}]}`))
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: reg,
		Values: integration.NewFetcher(reg, integration.FetcherOptions{})})
	if res := do(t, h, http.MethodGet, "/api/values?cards=s1c"); strings.TrimSpace(res.Body.String()) != "{}" {
		t.Fatalf("slow card answered: %s", res.Body)
	}
}

// slow is an integration whose fetch takes a while.
type slow struct{ integrationtest.Counter }

func (slow) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Slow"}
	return integration.Manifest{ID: "slow", Version: "1", Contract: 1,
		Cards: []integration.CardSpec{{Type: "slow.card", LabelKey: "card", View: "list", W: 1, H: 1}},
		I18n:  map[string]map[string]string{"en": texts, "es": texts}}
}

func (slow) Fetch(ctx context.Context, _ integration.Card, _ integration.Env) (integration.Value, error) {
	select {
	case <-time.After(200 * time.Millisecond):
	case <-ctx.Done():
	}
	return integration.Value{Data: json.RawMessage(`{"items":[]}`)}, nil
}

func TestValuesFollowConfigChanges(t *testing.T) {
	h, fetcher, store := valuesServer(t)
	if res := do(t, h, http.MethodGet, "/api/values?cards=f1"); !strings.Contains(res.Body.String(), `"f1"`) {
		t.Fatalf("f1: %s", res.Body)
	}
	old := integration.Key(integration.Card{Type: "fake.counter", Options: json.RawMessage(`{"label":"A"}`)}, "1.0.0")
	if !fetcher.Cached(old) {
		t.Fatal("f1 not cached")
	}

	// Edit f1's options and add f2: the index is rebuilt and the old entry dropped.
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(`{"version":7,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"f1","type":"fake.counter","w":1,"h":1,"options":{"label":"B"}},` +
		`{"id":"f2","type":"fake.counter","w":1,"h":1,"options":{"label":"C"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	res := do(t, h, http.MethodGet, "/api/values?cards=f1,f2")
	if !strings.Contains(res.Body.String(), `"f1"`) || !strings.Contains(res.Body.String(), `"f2"`) {
		t.Fatalf("after the edit: %s", res.Body)
	}
	if fetcher.Cached(old) {
		t.Fatal("the old options are still cached")
	}
}

// counterV2 is integrationtest.Counter at another version.
type counterV2 struct{ integrationtest.Counter }

func (counterV2) Manifest() integration.Manifest {
	m := integrationtest.Counter{}.Manifest()
	m.Version = "2.0.0"
	return m
}

func TestValuesFollowCatalogSwaps(t *testing.T) {
	cat := integrationtest.Catalog()
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(`{"version":7,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"f1","type":"fake.counter","w":1,"h":1,"options":{"label":"A"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t"})
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher})
	card := integration.Card{Type: "fake.counter", Options: json.RawMessage(`{"label":"A"}`)}
	do(t, h, http.MethodGet, "/api/values?cards=f1")
	if !fetcher.Cached(integration.Key(card, "1.0.0")) {
		t.Fatal("f1 not cached at version 1.0.0")
	}

	v2, err := integration.NewRegistry(counterV2{})
	if err != nil {
		t.Fatal(err)
	}
	cat.Swap(v2) // the config is unchanged: only the generation tells
	if res := do(t, h, http.MethodGet, "/api/values?cards=f1"); !strings.Contains(res.Body.String(), `"f1"`) {
		t.Fatalf("after the swap: %s", res.Body)
	}
	if fetcher.Cached(integration.Key(card, "1.0.0")) {
		t.Fatal("the value of version 1.0.0 is still cached")
	}
	if !fetcher.Cached(integration.Key(card, "2.0.0")) {
		t.Fatal("f1 not fetched again at version 2.0.0")
	}
}
