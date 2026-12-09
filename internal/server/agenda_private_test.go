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
	"github.com/juanfranem/navidock/internal/integration/agenda"
	"github.com/juanfranem/navidock/internal/integration/calendar"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/integration/lidarr"
	"github.com/juanfranem/navidock/internal/integration/radarr"
	"github.com/juanfranem/navidock/internal/integration/sonarr"
	"github.com/juanfranem/navidock/internal/secrets"
)

// agendaServer serves an Agenda card (c1) over Home Assistant, whose server is
// a fake counting every request it gets.
func agendaServer(t *testing.T, gate Gate) (http.Handler, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	t.Cleanup(up.Close)
	reg, err := integration.NewRegistry(calendar.New(), sonarr.New(), radarr.New(), lidarr.New(), homeassistant.New(), agenda.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"homeassistant","name":"H","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"agenda.events","w":2,"h":3,"options":{"homeassistant":"k1","haCalendars":["calendar.family"]}}]}]}]}`,
		config.CurrentVersion, up.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("k1", "homeassistant", up.URL, false, "ha-token-for-tests"); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate}), hits
}

// M18c AC6: guests get sign_in_required for the Agenda card without any fetch
// (calendar events are signed-in only, the strictest of its sources), and the
// guest config drops its options.
func TestAgendaCardIsPrivate(t *testing.T) {
	t.Run("guest values", func(t *testing.T) {
		h, hits := agendaServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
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
			t.Errorf("%d requests reached Home Assistant", n)
		}
	})
	t.Run("guest config", func(t *testing.T) {
		h, _ := agendaServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		doc, _ := getDoc(t, h)
		if got := cardOptions(doc, "c1"); got != `{}` {
			t.Errorf("options = %s, want {}", got)
		}
	})
	t.Run("signed in", func(t *testing.T) {
		h, hits := agendaServer(t, &fakeGate{})
		do(t, h, http.MethodGet, "/api/values?cards=c1")
		if hits.Load() == 0 {
			t.Error("a signed-in caller's card was not fetched")
		}
	})
}
