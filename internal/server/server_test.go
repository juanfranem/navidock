package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var builtUI = fstest.MapFS{
	"index.html":               {Data: []byte("<!doctype html><title>NaviDock</title>")},
	"_app/immutable/app.js":    {Data: []byte("console.log(1)")},
	"_app/immutable/style.css": {Data: []byte("body{}")},
}

func do(t *testing.T, h http.Handler, method, path string) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec.Result()
}

func body(t *testing.T, r *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHealth(t *testing.T) {
	h := New(Options{Version: "1.2.3", Static: builtUI})
	tests := []struct {
		name, method string
		wantStatus   int
	}{
		{"get", http.MethodGet, http.StatusOK},
		{"head", http.MethodHead, http.StatusOK},
		{"post", http.MethodPost, http.StatusMethodNotAllowed},
		{"delete", http.MethodDelete, http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := do(t, h, tt.method, "/api/health")
			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.wantStatus)
			}
			if tt.method != http.MethodGet {
				return
			}
			if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("content-type = %q", ct)
			}
			var got map[string]string
			if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if got["status"] != "ok" || got["version"] != "1.2.3" {
				t.Fatalf("body = %v", got)
			}
		})
	}
}

func TestStatic(t *testing.T) {
	h := New(Options{Version: "dev", Static: builtUI})
	tests := []struct {
		name, path   string
		wantStatus   int
		wantType     string
		wantContains string
	}{
		{"root serves index", "/", 200, "text/html", "<title>NaviDock</title>"},
		{"index.html redirects to root", "/index.html", 301, "", ""},
		{"js asset", "/_app/immutable/app.js", 200, "javascript", "console.log(1)"},
		{"css asset", "/_app/immutable/style.css", 200, "text/css", "body{}"},
		{"spa fallback", "/boards/home", 200, "text/html", "<title>NaviDock</title>"},
		{"missing asset is 404", "/_app/immutable/missing.js", 404, "", ""},
		{"unknown api is 404 json", "/api/nope", 404, "application/json", `"error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := do(t, h, http.MethodGet, tt.path)
			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.wantStatus)
			}
			if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, tt.wantType) {
				t.Fatalf("content-type = %q, want %q", ct, tt.wantType)
			}
			if b := body(t, res); !strings.Contains(b, tt.wantContains) {
				t.Fatalf("body = %q, want it to contain %q", b, tt.wantContains)
			}
		})
	}
}

func TestPlaceholderWhenFrontendNotBuilt(t *testing.T) {
	h := New(Options{Version: "dev", Static: fstest.MapFS{".gitkeep": {}}})
	for _, path := range []string{"/", "/boards/home"} {
		res := do(t, h, http.MethodGet, path)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d", path, res.StatusCode)
		}
		if b := body(t, res); !strings.Contains(b, "make build") {
			t.Fatalf("%s: body = %q, want placeholder", path, b)
		}
	}
	if res := do(t, h, http.MethodGet, "/api/health"); res.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", res.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := New(Options{Version: "dev", Static: builtUI})
	for _, path := range []string{"/", "/api/health", "/api/nope"} {
		res := do(t, h, http.MethodGet, path)
		want := map[string]string{
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "no-referrer",
			"X-Frame-Options":        "DENY",
		}
		for k, v := range want {
			if got := res.Header.Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", path, k, got, v)
			}
		}
	}
}
