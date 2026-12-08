package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// guestDoc has a connection with a URL and insecureTls, a card of the fake
// integration that names it, and a link card.
func guestDoc(t *testing.T) config.Document {
	t.Helper()
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"fake","name":"NAS","insecureTls":true,"options":{"url":"http://192.168.1.10:5000"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"Cams","span":1,"cards":[`+
		`{"id":"c1","type":"fake.conn","w":1,"h":1,"options":{"connection":"k1","limit":2}},`+
		`{"id":"l1","type":"link","w":1,"h":1,"options":{"label":"Router","url":"http://router.lan/"}}]}]}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// guestServer serves guestDoc with the fake integration, marked private or
// not, behind gate.
func guestServer(t *testing.T, gate Gate, private bool) (http.Handler, *config.Store) {
	t.Helper()
	var impl integration.Integration = integrationtest.Counter{}
	if private {
		impl = privateFake{}
	}
	reg, err := integration.NewRegistry(impl)
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, guestDoc(t)); err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Secrets: secrets.NewMemory(), Gate: gate})
	return h, store
}

func getDoc(t *testing.T, h http.Handler) (config.Document, *httptest.ResponseRecorder) {
	t.Helper()
	res := do(t, h, http.MethodGet, "/api/config")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var doc config.Document
	if err := json.Unmarshal(res.Body.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	return doc, res
}

func cardOptions(doc config.Document, id string) string {
	for _, b := range doc.Boards {
		for _, s := range b.Sections {
			for _, c := range s.Cards {
				if c.ID == id {
					var buf bytes.Buffer
					if json.Compact(&buf, c.Options) != nil {
						return string(c.Options)
					}
					return buf.String()
				}
			}
		}
	}
	return "<missing>"
}

// #81 = A (ADR 0049): callers without write access get /api/config without
// connection URLs and options, and without the options of private cards.
func TestConfigForGuests(t *testing.T) {
	guest := func() Gate { return &fakeGate{deny: map[Access]bool{AccessWrite: true}} }
	tests := []struct {
		name        string
		gate        Gate
		private     bool
		full        bool
		cardOptions string
	}{
		{"login off", nil, true, true, ""},
		{"signed in", &fakeGate{}, true, true, ""},
		{"guest, private integration", guest(), true, false, `{}`},
		{"guest, other integration", guest(), false, false, `{"connection":"k1","limit":2}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, store := guestServer(t, tt.gate, tt.private)
			stored, storedTag := store.Get()
			doc, res := getDoc(t, h)
			redacted := res.Header().Get("X-NaviDock-Redacted")
			if tt.full {
				if res.Body.String() != string(stored) || res.Header().Get("ETag") != storedTag || redacted != "" {
					t.Fatalf("writer got a different document (redacted %q):\n%s", redacted, res.Body)
				}
				return
			}
			if redacted != "1" {
				t.Errorf("X-NaviDock-Redacted = %q, want 1", redacted)
			}
			body := res.Body.String()
			for _, leak := range []string{"192.168.1.10", "insecureTls"} {
				if strings.Contains(body, leak) {
					t.Errorf("guest document contains %q:\n%s", leak, body)
				}
			}
			if len(doc.Connections) != 1 {
				t.Fatalf("connections = %+v", doc.Connections)
			}
			c := doc.Connections[0]
			if c.ID != "k1" || c.Integration != "fake" || c.Name != "NAS" || c.InsecureTLS || string(c.Options) != `{}` {
				t.Errorf("connection = %+v (options %s)", c, c.Options)
			}
			if got := cardOptions(doc, "c1"); got != tt.cardOptions {
				t.Errorf("card options = %s, want %s", got, tt.cardOptions)
			}
			if got := cardOptions(doc, "l1"); !strings.Contains(got, "http://router.lan/") {
				t.Errorf("link options = %s, want the link kept", got)
			}
			if doc.Boards[0].Title != "Home" || doc.Boards[0].Sections[0].Title != "Cams" {
				t.Errorf("layout lost: %+v", doc.Boards)
			}
			etag := res.Header().Get("ETag")
			if etag == "" || etag == storedTag {
				t.Errorf("guest ETag = %q, stored %q: must differ", etag, storedTag)
			}
			if cc := res.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q", cc)
			}
			head := do(t, h, http.MethodHead, "/api/config")
			if head.Body.Len() != 0 || head.Header().Get("ETag") != etag {
				t.Errorf("HEAD: body %q, ETag %q, want empty and %q", head.Body, head.Header().Get("ETag"), etag)
			}
		})
	}
}

// The real gate (login on, guest view on, Remote-User trusted from
// 10.0.0.2) decides who gets the full document.
func TestConfigForGuestsRealGate(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	cat := integrationtest.Catalog()
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, guestDoc(t)); err != nil {
		t.Fatal(err)
	}
	h, cookie := enabledServer(t, Options{Config: store, Integrations: cat, AuthHeader: "Remote-User", TrustedProxies: trusted},
		`{"enabled":true,"guestView":true,"admin":{"username":"Admin","password":"password1"}}`)
	stored, _ := store.Get()
	user := map[string]string{"Remote-User": "ana"}
	tests := []struct {
		name    string
		peer    string
		headers map[string]string
		cookie  bool
		full    bool
	}{
		{"no cookie", "10.0.0.1", nil, false, false},
		{"valid session", "10.0.0.1", nil, true, true},
		{"proxy header from the trusted proxy", "10.0.0.2", user, false, true},
		{"proxy header from another peer", "192.168.1.5", user, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/config", nil)
			req.Host = "localhost"
			req.RemoteAddr = tt.peer + ":40000"
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			if tt.cookie {
				req.AddCookie(cookie)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			wantStatus(t, res, http.StatusOK, "")
			full := res.Body.String() == string(stored)
			redacted := res.Header().Get("X-NaviDock-Redacted") == "1"
			if full != tt.full || redacted == tt.full {
				t.Fatalf("full = %v, redacted header = %v, want full %v", full, redacted, tt.full)
			}
			if !tt.full && strings.Contains(res.Body.String(), "192.168.1.10") {
				t.Fatalf("guest got the URL:\n%s", res.Body)
			}
		})
	}
}

// The redacted document can never replace the stored one: guests cannot
// write, and a writer sending a guest ETag gets 412.
func TestGuestConfigIsNeverSaved(t *testing.T) {
	h, store := guestServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}}, true)
	_, res := getDoc(t, h)
	guestTag := res.Header().Get("ETag")
	body := res.Body.String()

	put := func(h http.Handler, etag string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", strings.NewReader(body))
		req.Host = "localhost"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", etag)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	before, _ := store.Get()
	if code := put(h, guestTag); code != http.StatusUnauthorized {
		t.Errorf("guest PUT = %d, want 401", code)
	}
	writer := New(Options{Version: "t", Static: builtUI, Config: store, Gate: &fakeGate{}})
	if code := put(writer, guestTag); code != http.StatusPreconditionFailed {
		t.Errorf("writer PUT with the guest ETag = %d, want 412", code)
	}
	if after, _ := store.Get(); string(after) != string(before) {
		t.Error("stored document changed")
	}
}
