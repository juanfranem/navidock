package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/unraid"
	"github.com/juanfranem/navidock/internal/secrets"
)

const unraidKey = "7c1f0e2d9b8a4f6e5d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e"

// fakeUnraid is an Unraid GraphQL API that records every query it receives.
type fakeUnraid struct {
	srv *httptest.Server

	mu      sync.Mutex
	queries []string
}

func newFakeUnraid(t *testing.T) *fakeUnraid {
	t.Helper()
	f := &fakeUnraid{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var in struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(raw, &in)
		f.mu.Lock()
		f.queries = append(f.queries, in.Query)
		f.mu.Unlock()
		switch {
		case strings.Contains(in.Query, "notifications"):
			_, _ = w.Write([]byte(`{"data":{"notifications":{"overview":{"unread":{"info":0,"warning":0,"alert":1,"total":1}},` +
				`"warningsAndAlerts":[{"id":"n1","title":"Disk 3 error","subject":"Secret notification subject","description":"Secret notification text","importance":"ALERT","timestamp":"2026-12-09T09:30:00.000Z"}]}}}`))
		case strings.Contains(in.Query, "upsDevices"):
			_, _ = w.Write([]byte(`{"data":{"upsDevices":[{"name":"u","model":"m","status":"Online","battery":{"chargeLevel":100,"estimatedRuntime":3600,"health":"Good"},"power":{"loadPercentage":25,"currentPower":150}}]}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"array":{"state":"STARTED","capacity":{"kilobytes":{"used":"1","total":"2"}},"parities":[],"disks":[],"caches":[]},"info":{"os":{"hostname":"tower"}}}}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// withText counts the queries that mention s.
func (f *fakeUnraid) withText(s string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, q := range f.queries {
		if strings.Contains(q, s) {
			n++
		}
	}
	return n
}

func unraidServer(t *testing.T, f *fakeUnraid, gate Gate) http.Handler {
	t.Helper()
	reg, err := integration.NewRegistry(unraid.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"unraid","name":"Tower","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
		`{"id":"not","type":"unraid.notifications","w":2,"h":3,"options":{"connection":"k1","show":"warnings","limit":5}},`+
		`{"id":"ups","type":"unraid.ups","w":2,"h":2,"options":{"connection":"k1"}},`+
		`{"id":"arr","type":"unraid.array","w":2,"h":3,"options":{"connection":"k1"}}]}]}]}`,
		config.CurrentVersion, f.srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("k1", "unraid", f.srv.URL, false, unraidKey); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
}

// M13b2 AC6, ADR 0061 Q7 and ADR 0065: the notification texts and their count
// are for signed-in users only. A guest gets sign_in_required and no options,
// Unraid receives no notifications query for them, and the UPS and array cards
// stay public.
func TestUnraidNotificationsAreSignedInOnly(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		f := newFakeUnraid(t)
		h := unraidServer(t, f, &fakeGate{deny: map[Access]bool{AccessWrite: true}})

		vals := do(t, h, http.MethodGet, "/api/values?cards=not,ups,arr")
		if vals.Code != http.StatusOK {
			t.Fatalf("status %d: %s", vals.Code, vals.Body)
		}
		var got map[string]integration.Result
		if err := json.Unmarshal(vals.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["not"]; r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("notifications = %+v, want sign_in_required", r)
		}
		for _, id := range []string{"ups", "arr"} {
			if r := got[id]; r.Value == nil || r.Error != nil {
				t.Errorf("%s = %+v, want a value", id, r)
			}
		}

		doc, cfg := getDoc(t, h)
		if got := cardOptions(doc, "not"); got != `{}` {
			t.Errorf("guest notifications options = %s, want {}", got)
		}
		if got := cardOptions(doc, "ups"); !strings.Contains(got, "k1") {
			t.Errorf("guest UPS options = %s, want kept", got)
		}

		for name, text := range map[string]string{"values": vals.Body.String(), "config": cfg.Body.String()} {
			for _, leak := range []string{"Secret notification", "Disk 3 error", "warnings"} {
				if strings.Contains(text, leak) {
					t.Errorf("guest %s leak %q: %s", name, leak, text)
				}
			}
		}
		if n := f.withText("notifications"); n != 0 {
			t.Errorf("Unraid got %d notifications queries for a guest", n)
		}
		if f.withText("upsDevices") == 0 || f.withText("array") == 0 {
			t.Error("the public cards were not fetched")
		}
	})

	t.Run("signed in", func(t *testing.T) {
		f := newFakeUnraid(t)
		h := unraidServer(t, f, &fakeGate{})
		vals := do(t, h, http.MethodGet, "/api/values?cards=not")
		var got map[string]integration.Result
		if err := json.Unmarshal(vals.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["not"]; r.Value == nil || r.Error != nil || !strings.Contains(string(r.Value.Data), "Secret notification subject") {
			t.Errorf("notifications = %+v (%s)", r, vals.Body)
		}
		if n := f.withText("warningsAndAlerts"); n != 1 {
			t.Errorf("%d warnings queries, want 1", n)
		}
	})
}
