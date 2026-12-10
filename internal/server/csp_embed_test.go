package server

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
)

// embedDoc stores a document with one embed card per option string.
func embedDoc(t *testing.T, store *config.Store, options ...string) {
	t.Helper()
	var cards []string
	for i, o := range options {
		cards = append(cards, `{"id":"c`+string(rune('a'+i))+`","type":"embed","w":2,"h":2,"variant":"compact","options":`+o+`}`)
	}
	body := `{"version":` + strconv.Itoa(config.CurrentVersion) + `,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		strings.Join(cards, ",") + `]}]}]}`
	doc, err := config.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
}

// frameSrc returns the frame-src directive of a response's policy.
func frameSrc(t *testing.T, res interface{ Get(string) string }) string {
	t.Helper()
	for _, d := range strings.Split(res.Get("Content-Security-Policy"), "; ") {
		if strings.HasPrefix(d, "frame-src ") {
			return d
		}
	}
	t.Fatalf("no frame-src in %q", res.Get("Content-Security-Policy"))
	return ""
}

// M20d AC2: frame-src is exactly the origins of the saved embed cards.
func TestFrameSrcFollowsEmbedCards(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	get := func(path string) string { return frameSrc(t, do(t, h, http.MethodGet, path).Header()) }

	if got := get("/"); got != "frame-src 'none'" {
		t.Errorf("no embed cards: %s", got)
	}
	embedDoc(t, store,
		`{"url":"https://Grafana.lan:3000/d/a"}`,
		`{"url":"http://10.0.0.5/status","public":true}`,
		`{"url":"https://grafana.lan:3000/d/b"}`)
	for _, path := range []string{"/", "/b/home"} {
		if got, want := get(path), "frame-src https://grafana.lan:3000 http://10.0.0.5"; got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	// The other directives stay as they were.
	csp := do(t, h, http.MethodGet, "/").Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "connect-src 'self'", "object-src 'none'", "frame-ancestors 'none'", "img-src 'self' data: http: https:"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lost %q: %s", want, csp)
		}
	}
	if got := do(t, h, http.MethodGet, "/").Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q", got)
	}
	embedDoc(t, store)
	if got := get("/"); got != "frame-src 'none'" {
		t.Errorf("after removal: %s", got)
	}
}

// M20d AC3: each visitor gets only the origins they may see.
func TestFrameSrcDependsOnVisitor(t *testing.T) {
	tests := []struct {
		name string
		deny map[Access]bool
		want string
	}{
		{"signed in", nil, "frame-src https://private.lan https://public.lan"},
		{"guest (reads, no writes)", map[Access]bool{AccessWrite: true}, "frame-src https://public.lan"},
		{"may not read", map[Access]bool{AccessRead: true, AccessWrite: true}, "frame-src 'none'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := testStore(t)
			embedDoc(t, store, `{"url":"https://private.lan/"}`, `{"url":"https://public.lan/","public":true}`)
			h := New(Options{Version: "dev", Static: builtUI, Config: store, Gate: &fakeGate{deny: tt.deny}})
			if got := frameSrc(t, do(t, h, http.MethodGet, "/").Header()); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Private origins never reach shared caches: only the HTML document carries
// the visitor's frame-src, and it is private and varies by cookie; every
// other response gets 'none'.
func TestFrameSrcOnlyOnDocument(t *testing.T) {
	store := testStore(t)
	embedDoc(t, store, `{"url":"https://private.lan/"}`)
	h := New(Options{Version: "dev", Static: builtUI, Config: store, AuthHeader: "X-User"})
	for _, path := range []string{"/_app/immutable/app.js", "/_app/immutable/style.css", "/api/health", "/missing.png"} {
		if got := frameSrc(t, do(t, h, http.MethodGet, path).Header()); got != "frame-src 'none'" {
			t.Errorf("%s: got %q", path, got)
		}
	}
	for _, path := range []string{"/", "/b/home"} {
		res := do(t, h, http.MethodGet, path).Header()
		if got := frameSrc(t, res); got != "frame-src https://private.lan" {
			t.Errorf("%s: got %q", path, got)
		}
		if got := res.Get("Cache-Control"); got != "private, no-cache" {
			t.Errorf("%s Cache-Control = %q", path, got)
		}
		vary := strings.Join(res.Values("Vary"), ",")
		if !strings.Contains(vary, "Cookie") || !strings.Contains(vary, "X-User") {
			t.Errorf("%s Vary = %q", path, vary)
		}
	}
}
