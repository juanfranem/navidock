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
	"github.com/juanfranem/navidock/internal/integration/tautulli"
	"github.com/juanfranem/navidock/internal/secrets"
)

// M14c2 AC7: Tautulli is private as a whole; a guest gets sign_in_required
// for its cards and nothing is fetched for them, while a signed-in user gets
// the values.
func TestTautulliCardsArePrivate(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Query().Get("cmd") {
		case "get_activity":
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"stream_count":"0","sessions":[]}}}`))
		case "get_history":
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"data":[]}}}`))
		case "get_recently_added":
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"recently_added":[]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()

	reg, err := integration.NewRegistry(tautulli.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"tautulli","name":"Plex","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"tautulli.activity","w":2,"h":2,"options":{"connection":"k1"}},`+
		`{"id":"c2","type":"tautulli.history","w":2,"h":2,"options":{"connection":"k1"}},`+
		`{"id":"c3","type":"tautulli.recently-added","w":4,"h":4,"options":{"connection":"k1"}}]}]}]}`, config.CurrentVersion, up.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("k1", "tautulli", up.URL, false, "key"); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	serve := func(gate Gate) map[string]integration.Result {
		h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
		res := do(t, h, http.MethodGet, "/api/values?cards=c1,c2,c3")
		var got map[string]integration.Result
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := serve(&fakeGate{deny: map[Access]bool{AccessWrite: true}})
	if len(got) != 3 {
		t.Fatalf("guest answered %v", got)
	}
	for id, r := range got {
		if r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("guest %s = %+v, want sign_in_required", id, r)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests to Tautulli for a guest", n)
	}
	for id, r := range serve(&fakeGate{}) {
		if r.Value == nil || r.Error != nil {
			t.Errorf("signed in %s = %+v, want a value", id, r)
		}
	}
}
