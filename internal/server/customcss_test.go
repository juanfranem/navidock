package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
)

// setSettings stores settings through the store, as a save from the UI would.
func setSettings(t *testing.T, store *config.Store, s config.Settings) {
	t.Helper()
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, config.Document{Version: config.CurrentVersion, Settings: s}); err != nil {
		t.Fatal(err)
	}
}

func TestCustomCSSEndpoint(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "dev", Static: builtUI, Config: store})

	res := do(t, h, http.MethodGet, "/api/custom.css")
	if res.Code != http.StatusOK || res.Body.Len() != 0 {
		t.Fatalf("no CSS: %d %q", res.Code, res.Body.String())
	}

	const css = "body { background: rgb(1, 2, 3) }"
	setSettings(t, store, config.Settings{CustomCSS: css})
	res = do(t, h, http.MethodGet, "/api/custom.css")
	if res.Code != http.StatusOK || res.Body.String() != css {
		t.Fatalf("GET = %d %q", res.Code, res.Body.String())
	}
	for k, v := range map[string]string{
		"Content-Type":           "text/css; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "private, no-cache",
	} {
		if got := res.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	etag := res.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || len(etag) < 10 {
		t.Fatalf("etag = %q", etag)
	}

	req := func(method, ifNoneMatch string) *httptest.ResponseRecorder {
		r, _ := http.NewRequestWithContext(t.Context(), method, "/api/custom.css", nil)
		r.Host = "localhost"
		if ifNoneMatch != "" {
			r.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if res := req(http.MethodGet, etag); res.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", res.Code)
	}
	if res := req(http.MethodHead, ""); res.Code != http.StatusOK || res.Body.Len() != 0 {
		t.Errorf("HEAD: %d %q", res.Code, res.Body.String())
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		r, _ := http.NewRequestWithContext(t.Context(), m, "/api/custom.css", nil)
		r.Host = "localhost"
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", m, rec.Code)
		}
	}

	// A new CSS gets a new ETag.
	setSettings(t, store, config.Settings{CustomCSS: css + " "})
	if got := do(t, h, http.MethodGet, "/api/custom.css").Header().Get("ETag"); got == etag {
		t.Error("ETag did not change with the CSS")
	}
}

func TestContentSecurityPolicyFollowsRemoteIconsSetting(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	csp := func() string { return do(t, h, http.MethodGet, "/").Header().Get("Content-Security-Policy") }

	allowed := csp()
	if !strings.Contains(allowed, "; img-src 'self' data: http: https:;") {
		t.Fatalf("default: %s", allowed)
	}
	setSettings(t, store, config.Settings{BlockRemoteIcons: true})
	blocked := csp()
	if want := strings.Replace(allowed, "img-src 'self' data: http: https:", "img-src 'self' data:", 1); blocked != want {
		t.Fatalf("blocked:\n got %s\nwant %s", blocked, want)
	}
	if got := do(t, h, http.MethodGet, "/api/health").Header().Get("Content-Security-Policy"); got != blocked {
		t.Errorf("API responses get another policy: %s", got)
	}
	setSettings(t, store, config.Settings{})
	if got := csp(); got != allowed {
		t.Errorf("back on: %s", got)
	}
}
