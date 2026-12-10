package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/plugin"
)

// fakeGate denies the listed access classes and records every call.
type fakeGate struct {
	deny  map[Access]bool
	mu    sync.Mutex
	calls []string
}

func (g *fakeGate) Allow(r *http.Request, a Access) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, r.Method+" "+r.URL.Path)
	return !g.deny[a]
}

func (g *fakeGate) called() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.calls)
}

func TestRouteAccessClasses(t *testing.T) {
	want := map[string]string{ // pattern → class
		"/api/health":                            "public",
		"/api/auth/session":                      "public",
		"/api/auth/login":                        "public",
		"/api/auth/logout":                       "public",
		"/api/auth/oidc/login":                   "public",
		"/api/auth/oidc/callback":                "public",
		"/api/":                                  "public", // unknown routes: 404
		"/api/config":                            "method",
		"/api/status":                            "method",
		"/api/custom.css":                        "method",
		"/api/background":                        "method",
		"/api/theme/import":                      "method",
		"/api/integrations":                      "method",
		"/api/integrations/aemet/municipalities": "method",
		"/api/values":                            "method",
		"/api/auth/settings":                     "write",
		"/api/auth/users":                        "write",
		"/api/auth/users/{name}":                 "write",
		"/api/auth/users/{name}/password":        "write",
		"/api/auth/users/{name}/oidc":            "write",
		"/api/auth/oidc/link":                    "write",
		"/api/plugins":                           "write",
		"/api/plugins/preview":                   "write",
		"/api/plugins/{id}":                      "write",
		"/api/plugins/{id}/check":                "write",
		"/api/plugins/{id}/update":               "write",
		"/api/plugins/{id}/rollback":             "write",
		"/api/connections/{id}/secret":           "write",
		"/api/connections/{id}/test":             "write",
		"/api/cards/{cardId}/action":             "write",
		"/api/cards/{cardId}/image":              "write",
	}
	_, got := apiRoutes(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t),
		Plugins: &PluginOptions{Store: &plugin.Store{DataDir: t.TempDir()}}})
	if len(got) != len(want) {
		t.Errorf("registered %d routes, table lists %d: %v", len(got), len(want), got)
	}
	for _, r := range got {
		class, ok := want[r.pattern]
		if !ok {
			t.Errorf("route %s has no entry in the access table", r.pattern)
			continue
		}
		if r.class != class {
			t.Errorf("route %s class = %q, want %q", r.pattern, r.class, class)
		}
	}
}

func TestAccessFromMethod(t *testing.T) {
	for method, want := range map[string]Access{
		http.MethodGet: AccessRead, http.MethodHead: AccessRead,
		http.MethodPut: AccessWrite, http.MethodPost: AccessWrite,
		http.MethodDelete: AccessWrite, http.MethodPatch: AccessWrite,
		http.MethodOptions: AccessWrite,
	} {
		if got := accessFor(method); got != want {
			t.Errorf("%s: access = %v, want %v", method, got, want)
		}
	}
}

func assertUnauthenticated(t *testing.T, res *httptest.ResponseRecorder) {
	t.Helper()
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %s)", res.Code, res.Body)
	}
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body["error"] != "unauthenticated" {
		t.Fatalf("body = %v (%v), want error unauthenticated", body, err)
	}
}

func TestGateDeniesWrites(t *testing.T) {
	var hits atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"navidockTheme":1,"mode":"dark"}`))
	}))
	defer remote.Close()

	store := testStore(t)
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Gate: gate})

	before, etag := store.Get()
	assertUnauthenticated(t, put(t, h, putReq{
		body: validBody, contentType: "application/json", ifMatch: etag,
		headers: map[string]string{"Sec-Fetch-Site": "same-origin"},
	}))
	if after, _ := store.Get(); string(after) != string(before) {
		t.Fatal("stored document changed after a denied write")
	}

	assertUnauthenticated(t, postImport(t, h, `{"url":"`+remote.URL+`/t.json"}`, nil))
	if n := hits.Load(); n != 0 {
		t.Fatalf("denied theme import made %d outbound requests", n)
	}

	if res := do(t, h, http.MethodGet, "/api/config"); res.Code != http.StatusOK {
		t.Fatalf("GET /api/config = %d, want 200", res.Code)
	}
}

func TestGateDeniesReads(t *testing.T) {
	gate := &fakeGate{deny: map[Access]bool{AccessRead: true}}
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Gate: gate})
	for _, path := range []string{"/api/config", "/api/status", "/api/custom.css", "/api/integrations", "/api/values"} {
		t.Run(path, func(t *testing.T) {
			assertUnauthenticated(t, do(t, h, http.MethodGet, path))
		})
	}
}

func TestPublicRoutesSkipGate(t *testing.T) {
	gate := &fakeGate{deny: map[Access]bool{AccessRead: true, AccessWrite: true}}
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Gate: gate})
	for path, want := range map[string]int{
		"/api/health":       http.StatusOK,
		"/api/auth/session": http.StatusOK,
		"/api/nope":         http.StatusNotFound,
		"/":                 http.StatusOK,
	} {
		if res := do(t, h, http.MethodGet, path); res.Code != want {
			t.Errorf("GET %s = %d, want %d", path, res.Code, want)
		}
	}
	if calls := gate.called(); len(calls) != 0 {
		t.Fatalf("gate called for public routes: %v", calls)
	}
}

func TestCrossOriginCheckRunsBeforeGate(t *testing.T) {
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	store := testStore(t)
	h := New(Options{Version: "t", Static: builtUI, Config: store, Gate: gate})
	_, etag := store.Get()
	res := put(t, h, putReq{
		body: validBody, contentType: "application/json", ifMatch: etag,
		headers: map[string]string{"Sec-Fetch-Site": "cross-site"},
	})
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "cross_origin") {
		t.Fatalf("status = %d body %s, want 403 cross_origin", res.Code, res.Body)
	}
	if calls := gate.called(); len(calls) != 0 {
		t.Fatalf("gate called for a cross-site write: %v", calls)
	}
}

func TestAuthSession(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t)})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		res := do(t, h, method, "/api/auth/session")
		if res.Code != http.StatusOK {
			t.Fatalf("%s status = %d", method, res.Code)
		}
		if cc := res.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s Cache-Control = %q", method, cc)
		}
		if method == http.MethodGet {
			if got := strings.TrimSpace(res.Body.String()); got != `{"enabled":false,"guestView":false,"user":null,"sso":null}` {
				t.Fatalf("body = %s", got)
			}
		}
	}
	res := do(t, h, http.MethodPost, "/api/auth/session")
	if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST status = %d Allow = %q", res.Code, res.Header().Get("Allow"))
	}
}
