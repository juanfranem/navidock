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
	"github.com/juanfranem/navidock/internal/integration/adguard"
	"github.com/juanfranem/navidock/internal/integration/dnssummary"
	"github.com/juanfranem/navidock/internal/integration/pihole"
	"github.com/juanfranem/navidock/internal/integration/technitium"
	"github.com/juanfranem/navidock/internal/secrets"
)

// dnsServer serves a DNS card (c1) over Pi-hole and AdGuard Home, whose servers
// are one fake counting every request it gets.
func dnsServer(t *testing.T, gate Gate) (http.Handler, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	t.Cleanup(up.Close)
	reg, err := integration.NewRegistry(pihole.New(), adguard.New(), technitium.New(), dnssummary.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"pihole","name":"P","options":{"url":%[2]q}},`+
		`{"id":"k2","integration":"adguard","name":"A","options":{"url":%[2]q,"username":"ana"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"dns.summary","w":2,"h":2,"options":{"pihole":"k1","adguard":"k2"}}]}]}]}`,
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

// M18b AC5: the DNS card is public, like Pi-hole and AdGuard Home: a guest's
// card is fetched, and the guest config keeps its options.
func TestDNSCardIsPublic(t *testing.T) {
	t.Run("guest values", func(t *testing.T) {
		h, hits := dnsServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		res := do(t, h, http.MethodGet, "/api/values?cards=c1")
		if res.Code != http.StatusOK {
			t.Fatalf("status %d: %s", res.Code, res.Body)
		}
		var got map[string]integration.Result
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["c1"]; r.Error != nil && r.Error.Code == integration.CodeSignInRequired {
			t.Errorf("c1 = %+v, a guest must not be asked to sign in", r)
		}
		if hits.Load() == 0 {
			t.Error("a guest's public card was not fetched")
		}
	})
	t.Run("guest config", func(t *testing.T) {
		h, _ := dnsServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		doc, _ := getDoc(t, h)
		if got := cardOptions(doc, "c1"); got != `{"adguard":"k2","pihole":"k1"}` && got != `{"pihole":"k1","adguard":"k2"}` {
			t.Errorf("options = %s, want the card's options", got)
		}
	})
}
