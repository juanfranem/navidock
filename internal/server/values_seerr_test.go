package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/seerr"
	"github.com/juanfranem/navidock/internal/secrets"
)

// M14c1 AC7: Seerr is private as a whole; a guest gets sign_in_required for
// both cards and nothing is fetched for them, while a signed-in user gets the
// values.
func TestSeerrCardsArePrivate(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case r.URL.Path == "/api/v1/request/count":
			_, _ = w.Write([]byte(`{"pending":4}`))
		case r.URL.Path == "/api/v1/request":
			_, _ = w.Write([]byte(`{"results":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()

	reg, err := integration.NewRegistry(seerr.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"seerr","name":"Requests","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"seerr.requests","w":2,"h":1,"options":{"connection":"k1"}},`+
		`{"id":"c2","type":"seerr.recent","w":2,"h":2,"options":{"connection":"k1"}}]}]}]}`, config.CurrentVersion, up.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("k1", "seerr", up.URL, false, "key"); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	serve := func(gate Gate) map[string]integration.Result {
		h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
		res := do(t, h, http.MethodGet, "/api/values?cards=c1,c2")
		var got map[string]integration.Result
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := serve(&fakeGate{deny: map[Access]bool{AccessWrite: true}})
	if len(got) != 2 {
		t.Fatalf("guest answered %v", got)
	}
	for id, r := range got {
		if r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("guest %s = %+v, want sign_in_required", id, r)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests to Seerr for a guest", n)
	}
	for id, r := range serve(&fakeGate{}) {
		if r.Value == nil || r.Error != nil {
			t.Errorf("signed in %s = %+v, want a value", id, r)
		}
	}
}
