package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var builtUI = fstest.MapFS{
	"index.html":                                {Data: []byte("<!doctype html><title>NaviDock</title>")},
	"_app/immutable/app.js":                     {Data: []byte("console.log(1)")},
	"_app/immutable/style.css":                  {Data: []byte("body{}")},
	"_app/immutable/assets/jellyfin.abc123.svg": {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")},
	"licenses/dashboard-icons.txt":              {Data: []byte("Apache License\nVersion 2.0, January 2004")},
}

const immutableCache = "public, max-age=31536000, immutable"

func do(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	req.Host = "localhost"
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	h := New(Options{Version: "1.2.3", Static: builtUI, Config: testStore(t)})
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
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantStatus)
			}
			if tt.method != http.MethodGet {
				return
			}
			if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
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
	h := New(Options{Version: "dev", Static: builtUI, Config: testStore(t)})
	tests := []struct {
		name, path   string
		wantStatus   int
		wantType     string
		wantContains string
		wantCache    string
	}{
		{"root serves index", "/", 200, "text/html", "<title>NaviDock</title>", ""},
		{"index.html redirects to root", "/index.html", 301, "", "", ""},
		{"js asset", "/_app/immutable/app.js", 200, "javascript", "console.log(1)", immutableCache},
		{"css asset", "/_app/immutable/style.css", 200, "text/css", "body{}", immutableCache},
		{"spa fallback", "/boards/home", 200, "text/html", "<title>NaviDock</title>", ""},
		{"missing asset is 404", "/_app/immutable/missing.js", 404, "", "", ""},
		{"logo svg", "/_app/immutable/assets/jellyfin.abc123.svg", 200, "image/svg+xml", "<svg", immutableCache},
		{"licence text", "/licenses/dashboard-icons.txt", 200, "text/plain", "Apache License", ""},
		{"unknown api is 404 json", "/api/nope", 404, "application/json", `"error"`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := do(t, h, http.MethodGet, tt.path)
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantStatus)
			}
			if ct := res.Header().Get("Content-Type"); !strings.Contains(ct, tt.wantType) {
				t.Fatalf("content-type = %q, want %q", ct, tt.wantType)
			}
			if b := res.Body.String(); !strings.Contains(b, tt.wantContains) {
				t.Fatalf("body = %q, want it to contain %q", b, tt.wantContains)
			}
			// Only hashed files get the long cache; the document and the API keep theirs.
			got := res.Header().Get("Cache-Control")
			if tt.wantCache != "" && got != tt.wantCache {
				t.Fatalf("cache-control = %q, want %q", got, tt.wantCache)
			}
			if tt.wantCache == "" && strings.Contains(got, "immutable") {
				t.Fatalf("cache-control = %q, want no immutable", got)
			}
		})
	}
}

func TestPlaceholderWhenFrontendNotBuilt(t *testing.T) {
	h := New(Options{Version: "dev", Static: fstest.MapFS{".gitkeep": {}}, Config: testStore(t)})
	for _, path := range []string{"/", "/boards/home"} {
		res := do(t, h, http.MethodGet, path)
		if res.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", path, res.Code)
		}
		if b := res.Body.String(); !strings.Contains(b, "make build") {
			t.Fatalf("%s: body = %q, want placeholder", path, b)
		}
	}
	if res := do(t, h, http.MethodGet, "/api/health"); res.Code != http.StatusOK {
		t.Fatalf("health status = %d", res.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := New(Options{Version: "dev", Static: builtUI, Config: testStore(t)})
	for _, path := range []string{"/", "/api/health", "/api/nope"} {
		res := do(t, h, http.MethodGet, path)
		want := map[string]string{
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "no-referrer",
			"X-Frame-Options":        "DENY",
		}
		for k, v := range want {
			if got := res.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", path, k, got, v)
			}
		}
	}
}

func TestContentSecurityPolicy(t *testing.T) {
	const a, b = "\n\t\t\tconsole.log('a');\n\t\t", "boot()"
	ui := fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><head>` +
		`<script type="module" src="/_app/x.js"></script>` +
		`<script>` + strings.ReplaceAll(a, "\n", "\r\n") + `</script></head><body><SCRIPT type="module">` + b + `</SCRIPT></body>`)}}
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	rest := "; style-src 'self' 'unsafe-inline'; style-src-elem 'self'; img-src 'self' data: http: https:; connect-src 'self'; font-src 'self'; " +
		"object-src 'none'; base-uri 'none'; form-action 'self'; frame-src 'none'; frame-ancestors 'none'"

	h := New(Options{Version: "dev", Static: ui, Config: testStore(t)})
	want := "default-src 'self'; script-src 'self' " + hash(a) + " " + hash(b) + rest
	for _, path := range []string{"/", "/b/home", "/api/health"} {
		if got := do(t, h, http.MethodGet, path).Header().Get("Content-Security-Policy"); got != want {
			t.Errorf("%s:\n got %s\nwant %s", path, got, want)
		}
	}

	// Without a built UI the placeholder page has no scripts.
	h = New(Options{Version: "dev", Static: fstest.MapFS{}, Config: testStore(t)})
	if got := do(t, h, http.MethodGet, "/").Header().Get("Content-Security-Policy"); got != "default-src 'self'; script-src 'self'"+rest {
		t.Errorf("placeholder: %s", got)
	}
}
