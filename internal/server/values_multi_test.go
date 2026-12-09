package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// Cards with several connections (ADR 0060, M12c): "merge.card" has two
// optional connection fields, a (integration "fake") and b ("peer").

// peerFake is a second integration with a connection, id "peer".
type peerFake struct {
	integrationtest.Counter
	private bool
}

func (p peerFake) Manifest() integration.Manifest {
	m := integrationtest.Counter{}.Manifest()
	m.ID = "peer"
	m.Private = p.private
	card := m.Cards[1]
	card.Type = "peer.conn"
	m.Cards = []integration.CardSpec{card}
	return m
}

// mergeFake reads each chosen connection through its own client, or, with
// links set, only describes them (hosts in text and links).
type mergeFake struct {
	integrationtest.Counter
	links bool
	// names, when set, receives the Name of each connection the card is given.
	names chan<- string
}

func (mergeFake) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Merged", "a": "A", "b": "B"}
	return integration.Manifest{
		ID: "merge", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{Type: "merge.card", LabelKey: "card", View: "list", TTL: 600e9, W: 1, H: 1,
			Fields: []integration.Field{
				{Key: "a", Type: integration.FieldConnection, LabelKey: "a", Integration: "fake"},
				{Key: "b", Type: integration.FieldConnection, LabelKey: "b", Integration: "peer"},
			}}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

func (m mergeFake) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var items []map[string]string
	for _, key := range []string{"a", "b"} {
		conn, ok := card.Connections[key]
		if !ok {
			continue
		}
		if m.names != nil {
			m.names <- key + "=" + conn.Name
		}
		if m.links {
			items = append(items, map[string]string{"title": key + " on " + strings.TrimPrefix(conn.Origin, "https://"), "url": conn.Origin + "/item"})
			continue
		}
		client, err := env.ClientFor(key)
		if err != nil {
			code := "error"
			var e *integration.Error
			if errors.As(err, &e) {
				code = e.Code
			}
			items = append(items, map[string]string{"title": key + " " + code})
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.Origin+"/x", nil)
		if err != nil {
			return integration.Value{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return integration.Value{}, err
		}
		_ = resp.Body.Close()
		items = append(items, map[string]string{"title": key + " ok"})
	}
	data, err := json.Marshal(map[string]any{"items": items})
	return integration.Value{Data: data}, err
}

// keyServer records the X-Api-Key of each request.
type keyServer struct {
	*httptest.Server
	mu   sync.Mutex
	keys []string
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	k := &keyServer{}
	k.Server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.keys = append(k.keys, r.Header.Get("X-Api-Key"))
	}))
	t.Cleanup(k.Close)
	return k
}

func (k *keyServer) seen() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]string(nil), k.keys...)
}

type mergeServer struct {
	h        http.Handler
	store    *config.Store
	fetcher  *integration.Fetcher
	sec      *secrets.Store
	cat      *integration.Catalog
	etag     string
	a, b     *keyServer
	doc      func(card string) config.Document
	setCards func(card string)
}

// newMergeServer serves the card c1 = merge.card{a: ka, b: kb} over two fake
// upstreams, ka a "fake" connection and kb a "peer" one, each with a secret.
func newMergeServer(t *testing.T, links bool, gate Gate) *mergeServer {
	t.Helper()
	return newMergeServerWith(t, links, gate, peerFake{})
}

func newMergeServerWith(t *testing.T, links bool, gate Gate, peer peerFake) *mergeServer {
	t.Helper()
	reg, err := integration.NewRegistry(integrationtest.Counter{}, peer, mergeFake{links: links})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	ms := &mergeServer{store: store, cat: cat, sec: secrets.NewMemory()}
	ms.a, ms.b = newKeyServer(t), newKeyServer(t)
	urlA, urlB := ms.a.URL, ms.b.URL
	if links {
		urlA, urlB = "https://nas.lan", "https://media.example.com"
	}
	ms.doc = func(card string) config.Document {
		doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
			`{"id":"ka","integration":"fake","name":"NAS","options":{"url":%q}},`+
			`{"id":"kb","integration":"peer","name":"Media","options":{"url":%q}}],`+
			`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[%s]}]}]}`,
			config.CurrentVersion, urlA, urlB, card)))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	_, ms.etag = store.Get()
	ms.setCards = func(card string) {
		var err error
		if _, ms.etag, err = store.Replace(ms.etag, ms.doc(card)); err != nil {
			t.Fatal(err)
		}
	}
	ms.setCards(`{"id":"c1","type":"merge.card","w":1,"h":1,"options":{"a":"ka","b":"kb"}}`)
	for id, c := range map[string]struct{ integ, url string }{"ka": {"fake", urlA}, "kb": {"peer", urlB}} {
		u := mustOrigin(t, c.url)
		if err := ms.sec.Set(id, c.integ, u, false, "key-of-"+id); err != nil {
			t.Fatal(err)
		}
	}
	ms.fetcher = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: ms.sec})
	ms.h = New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: ms.fetcher, Secrets: ms.sec, Gate: gate})
	return ms
}

func mustOrigin(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := integration.Origin(u)
	if !ok {
		t.Fatalf("no origin for %s", raw)
	}
	return o
}

func (ms *mergeServer) values(t *testing.T) integration.Result {
	t.Helper()
	res := do(t, ms.h, http.MethodGet, "/api/values?cards=c1")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got["c1"]
}

func titles(t *testing.T, r integration.Result) string {
	t.Helper()
	if r.Value == nil {
		t.Fatalf("no value: %+v", r)
	}
	var d struct{ Items []struct{ Title string } }
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range d.Items {
		out = append(out, it.Title)
	}
	return strings.Join(out, " | ")
}

func TestValuesOfACardWithSeveralConnections(t *testing.T) {
	ms := newMergeServer(t, false, nil)
	if got := titles(t, ms.values(t)); got != "a ok | b ok" {
		t.Fatalf("titles %q", got)
	}
	// Each upstream got its own key, and only that.
	if got := fmt.Sprint(ms.a.seen(), ms.b.seen()); got != "[key-of-ka] [key-of-kb]" {
		t.Fatalf("keys seen: %s", got)
	}
	// The same card again is served from the cache.
	ms.values(t)
	if len(ms.a.seen()) != 1 || len(ms.b.seen()) != 1 {
		t.Fatalf("not cached: %v %v", ms.a.seen(), ms.b.seen())
	}
	// Saving a secret for one of the connections makes the next poll fetch again.
	if err := ms.sec.Set("kb", "peer", mustOrigin(t, ms.b.URL), false, "new-key-of-kb"); err != nil {
		t.Fatal(err)
	}
	ms.values(t)
	if got := fmt.Sprint(ms.a.seen(), ms.b.seen()); got != "[key-of-ka key-of-ka] [key-of-kb new-key-of-kb]" {
		t.Fatalf("keys seen after the new secret: %s", got)
	}
}

// A connection with no secret bound to it fails alone: the card is served,
// and nothing reaches that upstream.
func TestACardKeepsTheOtherConnectionWhenOneHasNoSecret(t *testing.T) {
	ms := newMergeServer(t, false, nil)
	for name, set := range map[string]func() error{
		"deleted":             func() error { return ms.sec.Delete("kb") },
		"another origin":      func() error { return ms.sec.Set("kb", "peer", "http://other.example", false, "key-of-kb") },
		"another integration": func() error { return ms.sec.Set("kb", "fake", mustOrigin(t, ms.b.URL), false, "key-of-kb") },
	} {
		t.Run(name, func(t *testing.T) {
			if err := set(); err != nil {
				t.Fatal(err)
			}
			before := len(ms.b.seen())
			r := ms.values(t)
			if r.Error != nil || titles(t, r) != "a ok | b missing_secret" {
				t.Fatalf("result %+v titles %v", r.Error, r.Value)
			}
			if len(ms.b.seen()) != before {
				t.Fatal("a request reached the connection without a usable secret")
			}
		})
	}
}

// A card naming a connection of another integration is not fetched (the
// config refuses it on save; an edited file is caught when the index is built).
func TestCardNamingAConnectionOfAnotherIntegrationIsRefused(t *testing.T) {
	ms := newMergeServer(t, false, nil)
	doc := ms.doc(`{"id":"c1","type":"merge.card","w":1,"h":1,"options":{"a":"kb"}}`)
	if _, _, err := ms.store.Replace(ms.etag, doc); err == nil {
		t.Fatal("the config accepted field a naming a peer connection")
	}
	if n := len(ms.b.seen()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// ADR 0050 for every connection: guests get no links to any of the hosts
// and each host in text becomes that connection's name.
func TestGuestsGetACardWithSeveralConnectionsRewrittenPerConnection(t *testing.T) {
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	ms := newMergeServer(t, true, gate)
	r := ms.values(t)
	if r.Value == nil {
		t.Fatalf("guest result %+v", r)
	}
	assertJSONEqual(t, r.Value.Data, `{"items":[{"title":"a on NAS"},{"title":"b on Media"}]}`)
	gate.deny = nil
	r = ms.values(t)
	assertJSONEqual(t, r.Value.Data, `{"items":[{"title":"a on nas.lan","url":"https://nas.lan/item"},{"title":"b on media.example.com","url":"https://media.example.com/item"}]}`)
}

// ADR 0060: a card is private when any integration its connection fields name
// is private, not only its own: guests get sign_in_required, nothing is
// fetched for them and the guest config drops the card's options.
func TestCardNamingAPrivateIntegrationIsPrivate(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		ms := newMergeServerWith(t, false, &fakeGate{deny: map[Access]bool{AccessWrite: true}}, peerFake{private: true})
		r := ms.values(t)
		if r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Fatalf("guest got %+v, want sign_in_required", r)
		}
		if len(ms.a.seen())+len(ms.b.seen()) != 0 {
			t.Errorf("upstreams were asked for a guest: %v %v", ms.a.seen(), ms.b.seen())
		}
		body, _ := ms.store.Get()
		reg, _ := ms.cat.Snapshot()
		out, _, err := guestConfig(body, reg)
		if err != nil {
			t.Fatal(err)
		}
		var doc config.Document
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		if got := string(doc.Boards[0].Sections[0].Cards[0].Options); got != string(emptyOptions) {
			t.Errorf("guest config keeps the card's options: %s", got)
		}
	})
	t.Run("signed in", func(t *testing.T) {
		ms := newMergeServerWith(t, false, &fakeGate{}, peerFake{private: true})
		if got := titles(t, ms.values(t)); got != "a ok | b ok" {
			t.Fatalf("titles %q", got)
		}
	})
	t.Run("nothing private", func(t *testing.T) {
		ms := newMergeServerWith(t, false, &fakeGate{deny: map[Access]bool{AccessWrite: true}}, peerFake{})
		if got := titles(t, ms.values(t)); got != "a ok | b ok" {
			t.Fatalf("titles %q", got)
		}
		body, _ := ms.store.Get()
		reg, _ := ms.cat.Snapshot()
		out, _, _ := guestConfig(body, reg)
		var doc config.Document
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		if got := string(doc.Boards[0].Sections[0].Cards[0].Options); got == string(emptyOptions) {
			t.Error("a card naming no private integration lost its options")
		}
	})
}

// The host gives each connection of a card with several its stored name
// (ADR 0063 Decision 6), and only those: a classic connection has none.
func TestConnectionsOfACardCarryTheirNames(t *testing.T) {
	names := make(chan string, 4)
	reg, err := integration.NewRegistry(integrationtest.Counter{}, peerFake{}, mergeFake{links: true, names: names})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"ka","integration":"fake","name":"NAS","options":{"url":"https://nas.lan"}},`+
		`{"id":"kb","integration":"peer","name":"Media","options":{"url":"https://media.lan"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"merge.card","w":1,"h":1,"options":{"a":"ka","b":"kb"}}]}]}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: secrets.NewMemory()})
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: secrets.NewMemory()})
	if res := do(t, h, http.MethodGet, "/api/values?cards=c1"); res.Code != http.StatusOK {
		t.Fatalf("status %d", res.Code)
	}
	got := []string{<-names, <-names}
	slices.Sort(got)
	if want := []string{"a=NAS", "b=Media"}; !slices.Equal(got, want) {
		t.Fatalf("names %v, want %v", got, want)
	}
}
