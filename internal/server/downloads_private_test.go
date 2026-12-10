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
	"github.com/juanfranem/navidock/internal/integration/deluge"
	"github.com/juanfranem/navidock/internal/integration/downloadqueue"
	"github.com/juanfranem/navidock/internal/integration/nzbget"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/integration/sabnzbd"
	"github.com/juanfranem/navidock/internal/integration/transmission"
	"github.com/juanfranem/navidock/internal/secrets"
)

// downloadsServer serves a Downloads card (c1) over the three clients, whose
// servers are one fake counting every request it gets.
func downloadsServer(t *testing.T, gate Gate) (http.Handler, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	t.Cleanup(up.Close)
	reg, err := integration.NewRegistry(qbittorrent.New(), transmission.New(), sabnzbd.New(), nzbget.New(), deluge.New(), downloadqueue.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"qbittorrent","name":"Q","options":{"url":%[2]q,"username":"admin"}},`+
		`{"id":"k2","integration":"transmission","name":"T","options":{"url":%[2]q,"username":"ana"}},`+
		`{"id":"k3","integration":"sabnzbd","name":"S","options":{"url":%[2]q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"downloads.queue","w":2,"h":2,"options":{"qbittorrent":"k1","transmission":"k2","sabnzbd":"k3","limit":5}}]}]}]}`,
		config.CurrentVersion, up.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate}), hits
}

// M18a AC6: guests get sign_in_required for the merged card without any fetch,
// and the guest config drops its options, like the three source integrations.
func TestDownloadsCardIsPrivate(t *testing.T) {
	t.Run("guest values", func(t *testing.T) {
		h, hits := downloadsServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		res := do(t, h, http.MethodGet, "/api/values?cards=c1")
		if res.Code != http.StatusOK {
			t.Fatalf("status %d: %s", res.Code, res.Body)
		}
		var got map[string]integration.Result
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["c1"]; r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("c1 = %+v, want sign_in_required", r)
		}
		if n := hits.Load(); n != 0 {
			t.Errorf("%d requests reached the clients", n)
		}
	})
	t.Run("guest config", func(t *testing.T) {
		h, _ := downloadsServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		doc, _ := getDoc(t, h)
		if got := cardOptions(doc, "c1"); got != `{}` {
			t.Errorf("options = %s, want {}", got)
		}
	})
	t.Run("signed in", func(t *testing.T) {
		h, hits := downloadsServer(t, &fakeGate{})
		do(t, h, http.MethodGet, "/api/values?cards=c1")
		if hits.Load() == 0 {
			t.Error("a signed-in caller's card was not fetched")
		}
	})
}
