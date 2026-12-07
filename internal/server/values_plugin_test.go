package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// counting is integrationtest.Counter, counting its fetches.
type counting struct {
	integrationtest.Counter
	fetches *atomic.Int32
}

func (c counting) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	c.fetches.Add(1)
	return c.Counter.Fetch(ctx, card, env)
}

func TestValuesOfPluginCards(t *testing.T) {
	cat := integration.NewCatalog(nil) // no built-ins: every card is external
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(`{"version":` + strconv.Itoa(config.CurrentVersion) + `,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"absent","type":"news.feed","w":1,"h":1,"options":{}},` +
		`{"id":"broken","type":"broken.card","w":1,"h":1,"options":{}},` +
		`{"id":"bad","type":"fake.counter","w":1,"h":1,"options":{"label":"A","bogus":1}},` +
		`{"id":"ownrule","type":"fake.counter","w":1,"h":1,"options":{"label":"bad"}},` +
		`{"id":"good","type":"fake.counter","w":1,"h":1,"options":{"label":"A","urls":[]}},` +
		`{"id":"l1","type":"link","w":1,"h":1,"options":{"label":"L","url":"https://l.lan"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	fetches := &atomic.Int32{}
	reg, err := integration.NewRegistry(counting{fetches: fetches})
	if err != nil {
		t.Fatal(err)
	}
	cat.SwapBroken(reg, map[string]string{"broken": "bad_manifest"})
	var got map[string]integration.Result
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat,
		Values: integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t"})})
	res := do(t, h, http.MethodGet, "/api/values?cards=absent,broken,bad,ownrule,good,l1")
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}
	want := map[string]string{
		"absent":  integration.CodeNotInstalled,
		"broken":  integration.CodePluginError,
		"bad":     integration.CodeInvalidOptions,
		"ownrule": integration.CodeInvalidOptions,
	}
	for id, code := range want {
		r, ok := got[id]
		if !ok || r.Error == nil || r.Error.Code != code || r.Value != nil || r.Error.At.IsZero() {
			t.Errorf("%s = %+v, want error %s", id, r, code)
		}
	}
	if g := got["good"]; g.Value == nil || g.Error != nil {
		t.Errorf("good = %+v", g)
	}
	if _, ok := got["l1"]; ok || len(got) != 5 {
		t.Errorf("answered %d cards: %s", len(got), res.Body)
	}
	if n := fetches.Load(); n != 1 {
		t.Fatalf("%d fetches, want only the valid card's", n)
	}
}
