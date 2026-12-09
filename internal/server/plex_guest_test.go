package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/plex"
	"github.com/juanfranem/navidock/internal/secrets"
)

const plexToken = "plex-token-0123456789"

const plexSessions = `{"MediaContainer":{"Metadata":[{"type":"movie","title":"The Lantern Keeper","thumb":"/library/metadata/101/thumb/7",
"duration":100,"viewOffset":10,"User":{"title":"alice"},"Player":{"product":"Plex Web","title":"Chrome","state":"playing"}}]}}`

// plexUpstream is a Plex server of one movie library that records what it is
// asked, and the tokens it is asked with.
type plexUpstream struct {
	srv *httptest.Server
	mu  sync.Mutex
	// paths are the requests seen; tokens are the X-Plex-Token values.
	paths, tokens []string
}

func newPlexUpstream(t *testing.T) *plexUpstream {
	p := &plexUpstream{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.paths = append(p.paths, r.URL.Path)
		p.tokens = append(p.tokens, r.Header.Get("X-Plex-Token"))
		p.mu.Unlock()
		switch r.URL.Path {
		case "/library/sections/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"1","type":"movie","title":"Movies"}]}}`))
		case "/library/sections/1/all":
			if r.Header.Get("X-Plex-Container-Size") == "0" {
				_, _ = w.Write([]byte(`{"MediaContainer":{"size":0,"totalSize":42}}`))
				return
			}
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"type":"movie","title":"Night Ferry","year":2019,` +
				`"thumb":"/library/metadata/102/thumb/9","addedAt":1760000000}]}}`))
		case "/status/sessions":
			_, _ = w.Write([]byte(plexSessions))
		case "/photo/:/transcode":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *plexUpstream) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.paths)
}

// M14d (ADR 0061 Q11, ADR 0064 Decision 7, ADR 0065): for a guest the now
// playing card is signed-in only and costs no request at all, the latest card
// has titles but no cover references, and the image route is closed; a
// signed-in user gets the covers, fetched with the token as a header.
func TestPlexGuests(t *testing.T) {
	up := newPlexUpstream(t)
	reg, err := integration.NewRegistry(plex.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"p1","integration":"plex","name":"Plex","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
		`{"id":"np","type":"plex.now-playing","w":2,"h":2,"options":{"connection":"p1","showUsers":true}},`+
		`{"id":"lt","type":"plex.latest","w":4,"h":2,"options":{"connection":"p1"}},`+
		`{"id":"lb","type":"plex.libraries","w":2,"h":2,"options":{"connection":"p1"}}]}]}]}`, config.CurrentVersion, up.srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("p1", "plex", up.srv.URL, false, plexToken); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})

	values := func(cards string) map[string]integration.Result {
		t.Helper()
		res := do(t, h, http.MethodGet, "/api/values?cards="+cards)
		var got map[string]integration.Result
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &got) != nil {
			t.Fatalf("values: %d %s", res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), plexToken) {
			t.Fatalf("the token is in the response: %s", res.Body)
		}
		return got
	}

	// A guest: now playing is sign_in_required with no request to Plex.
	got := values("np")
	if e := got["np"].Error; e == nil || e.Code != integration.CodeSignInRequired || got["np"].Value != nil {
		t.Fatalf("guest now playing = %+v", got["np"])
	}
	if up.count() != 0 {
		t.Fatalf("a guest's now playing card reached Plex: %v", up.paths)
	}
	// A guest sees the library's titles, never a cover reference.
	got = values("lt,lb")
	for _, id := range []string{"lt", "lb"} {
		if got[id].Value == nil || got[id].Error != nil {
			t.Fatalf("guest %s = %+v", id, got[id])
		}
	}
	if d := string(got["lt"].Value.Data); !strings.Contains(d, "Night Ferry") || strings.Contains(d, "card-image:") {
		t.Errorf("guest latest = %s", d)
	}
	if res := do(t, h, http.MethodGet, "/api/cards/lt/image?target=p-102-9"); res.Code != http.StatusUnauthorized {
		t.Errorf("guest image route: %d, want 401", res.Code)
	}
	for _, p := range up.paths {
		if p == "/photo/:/transcode" || p == "/status/sessions" {
			t.Errorf("a guest caused a request to %s", p)
		}
	}

	// Signed in: the covers and the sessions, the token only as a header.
	gate.deny = nil
	got = values("np,lt")
	if d := string(got["lt"].Value.Data); !strings.Contains(d, "card-image:p-102-9") {
		t.Errorf("signed-in latest = %s", d)
	}
	if d := string(got["np"].Value.Data); !strings.Contains(d, "alice") || !strings.Contains(d, "card-image:p-101-7") {
		t.Errorf("signed-in now playing = %s", d)
	}
	if res := do(t, h, http.MethodGet, "/api/cards/lt/image?target=p-102-9"); res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("signed-in image route: %d %s", res.Code, res.Body)
	}
	up.mu.Lock()
	defer up.mu.Unlock()
	for i, tok := range up.tokens {
		if tok != plexToken {
			t.Errorf("request %s carried token %q", up.paths[i], tok)
		}
	}
}
