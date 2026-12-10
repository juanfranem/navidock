package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/background"
)

func bgFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "background", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func bgHandler(t *testing.T, gate Gate) (http.Handler, *background.Store) {
	t.Helper()
	store, err := background.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return New(Options{Version: "t", Static: builtUI, Config: testStore(t), Background: store, Gate: gate}), store
}

func bgDo(t *testing.T, h http.Handler, method string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, "/api/background", bytes.NewReader(body))
	req.Host = "localhost"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bgErrorCode(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	s, _ := body["error"].(string)
	return s
}

func TestBackgroundPut(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		ct       string
		want     int
		wantCode string
	}{
		{"png", bgFixture(t, "tiny.png"), "image/png", http.StatusOK, ""},
		{"jpeg with a lying type", bgFixture(t, "tiny.jpg"), "text/plain", http.StatusOK, ""},
		{"webp without a type", bgFixture(t, "vp8x.webp"), "", http.StatusOK, ""},
		{"too big", append(bgFixture(t, "tiny.png"), make([]byte, background.MaxBytes)...), "image/png", http.StatusRequestEntityTooLarge, "too_large"},
		{"svg", bgFixture(t, "tiny.svg"), "image/png", http.StatusUnsupportedMediaType, "unsupported_image"},
		{"html as png", bgFixture(t, "html.png"), "image/png", http.StatusUnsupportedMediaType, "unsupported_image"},
		{"too many pixels", bgFixture(t, "huge.png"), "image/png", http.StatusUnprocessableEntity, "image_too_large"},
		{"too wide", bgFixture(t, "wide.webp"), "image/webp", http.StatusUnprocessableEntity, "image_too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, store := bgHandler(t, nil)
			headers := map[string]string{}
			if tt.ct != "" {
				headers["Content-Type"] = tt.ct
			}
			res := bgDo(t, h, http.MethodPut, tt.body, headers)
			if res.Code != tt.want {
				t.Fatalf("status = %d, want %d (%s)", res.Code, tt.want, res.Body)
			}
			_, stored := store.Current()
			if tt.wantCode != "" {
				if got := bgErrorCode(t, res); got != tt.wantCode {
					t.Fatalf("error = %q, want %q", got, tt.wantCode)
				}
				if stored {
					t.Fatal("a refused picture was stored")
				}
				return
			}
			var body struct{ Version string }
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil || len(body.Version) != 16 {
				t.Fatalf("body = %+v (%v)", body, err)
			}
			if info, _ := store.Current(); info.Version != body.Version {
				t.Fatalf("stored version %q, answered %q", info.Version, body.Version)
			}
		})
	}
}

func TestBackgroundDelete(t *testing.T) {
	h, store := bgHandler(t, nil)
	if res := bgDo(t, h, http.MethodDelete, nil, nil); res.Code != http.StatusNoContent {
		t.Fatalf("delete with none = %d, want 204", res.Code)
	}
	if res := bgDo(t, h, http.MethodPut, bgFixture(t, "tiny.png"), nil); res.Code != http.StatusOK {
		t.Fatalf("put = %d", res.Code)
	}
	if res := bgDo(t, h, http.MethodDelete, nil, nil); res.Code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", res.Code)
	}
	if _, ok := store.Current(); ok {
		t.Fatal("picture still stored")
	}
}

func TestBackgroundMethodNotAllowed(t *testing.T) {
	h, _ := bgHandler(t, nil)
	for _, m := range []string{http.MethodPost, http.MethodPatch} {
		res := bgDo(t, h, m, nil, nil)
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD, PUT, DELETE" {
			t.Errorf("%s = %d, Allow %q", m, res.Code, res.Header().Get("Allow"))
		}
	}
}

func TestBackgroundAccess(t *testing.T) {
	png := bgFixture(t, "tiny.png")
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}

	t.Run("writes refused", func(t *testing.T) {
		gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
		h, store := bgHandler(t, gate)
		// Seed outside the gate through the store.
		info, err := store.Put(png)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(store.Path())
		for _, m := range []string{http.MethodPut, http.MethodDelete} {
			body := bgFixture(t, "tiny.jpg")
			assertUnauthenticated(t, bgDo(t, h, m, body, same))
		}
		after, _ := os.ReadFile(store.Path())
		if !bytes.Equal(before, after) {
			t.Fatal("file changed after a refused write")
		}
		if cur, _ := store.Current(); cur != info {
			t.Fatal("stored picture changed after a refused write")
		}
	})

	t.Run("reads follow the gate", func(t *testing.T) {
		for _, denied := range []bool{false, true} {
			gate := &fakeGate{deny: map[Access]bool{AccessWrite: true, AccessRead: denied}}
			h, store := bgHandler(t, gate)
			if _, err := store.Put(png); err != nil {
				t.Fatal(err)
			}
			res := bgDo(t, h, http.MethodGet, nil, nil)
			if denied {
				assertUnauthenticated(t, res)
			} else if res.Code != http.StatusOK {
				t.Fatalf("guest read = %d, want 200", res.Code)
			}
		}
	})

	t.Run("cross-site write refused", func(t *testing.T) {
		h, store := bgHandler(t, nil)
		res := bgDo(t, h, http.MethodPut, png, map[string]string{"Sec-Fetch-Site": "cross-site"})
		if res.Code != http.StatusForbidden || bgErrorCode(t, res) != "cross_origin" {
			t.Fatalf("status = %d (%s)", res.Code, res.Body)
		}
		if _, ok := store.Current(); ok {
			t.Fatal("cross-site PUT stored a picture")
		}
	})
}

func TestBackgroundGet(t *testing.T) {
	h, store := bgHandler(t, nil)
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		if res := bgDo(t, h, m, nil, nil); res.Code != http.StatusNotFound {
			t.Fatalf("%s with none = %d, want 404", m, res.Code)
		}
	}
	if res := bgDo(t, h, http.MethodGet, nil, nil); bgErrorCode(t, res) != "not_found" {
		t.Fatal("404 body is not not_found")
	}

	jpg := bgFixture(t, "tiny.jpg")
	info, err := store.Put(jpg)
	if err != nil {
		t.Fatal(err)
	}
	res := bgDo(t, h, http.MethodGet, nil, nil)
	if res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), jpg) {
		t.Fatalf("status = %d, body %d bytes, want 200 and %d", res.Code, res.Body.Len(), len(jpg))
	}
	want := map[string]string{
		"Content-Type":                 "image/jpeg",
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      "default-src 'none'",
		"Content-Disposition":          "inline",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "private, no-cache",
		"ETag":                         `"` + info.Version + `"`,
	}
	for k, v := range want {
		if got := res.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}

	head := bgDo(t, h, http.MethodHead, nil, nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Errorf("HEAD = %d with %d bytes", head.Code, head.Body.Len())
	}

	res = bgDo(t, h, http.MethodGet, nil, map[string]string{"If-None-Match": want["ETag"]})
	if res.Code != http.StatusNotModified {
		t.Fatalf("matching If-None-Match = %d, want 304", res.Code)
	}
	res = bgDo(t, h, http.MethodGet, nil, map[string]string{"If-None-Match": `"other"`})
	if res.Code != http.StatusOK {
		t.Fatalf("other If-None-Match = %d, want 200", res.Code)
	}
}

func TestConfigAnnouncesBackground(t *testing.T) {
	const header = "X-NaviDock-Background"
	for _, guest := range []bool{false, true} {
		gate := &fakeGate{deny: map[Access]bool{AccessWrite: guest}}
		h, store := bgHandler(t, gate)
		cfg := func(method string) *httptest.ResponseRecorder {
			return do(t, h, method, "/api/config")
		}
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			res := cfg(m)
			if res.Header().Get(header) != "" {
				t.Errorf("guest=%v %s: header set without a picture", guest, m)
			}
		}
		info, err := store.Put(bgFixture(t, "tiny.png"))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			res := cfg(m)
			if got := res.Header().Get(header); got != info.Version {
				t.Errorf("guest=%v %s: %s = %q, want %q", guest, m, header, got, info.Version)
			}
			if redacted := res.Header().Get("X-NaviDock-Redacted") == "1"; redacted != guest {
				t.Errorf("guest=%v: redacted = %v", guest, redacted)
			}
		}
		if !guest {
			// A saved document is answered with the header too: the UI replaces
			// its state from that answer and would otherwise drop the picture.
			got := cfg(http.MethodGet)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", strings.NewReader(got.Body.String()))
			req.Host = "localhost"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("If-Match", got.Header().Get("ETag"))
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != http.StatusOK {
				t.Fatalf("PUT /api/config = %d: %s", res.Code, res.Body)
			}
			if v := res.Header().Get(header); v != info.Version {
				t.Errorf("PUT: %s = %q, want %q", header, v, info.Version)
			}
		}
		if err := store.Delete(); err != nil {
			t.Fatal(err)
		}
		if cfg(http.MethodGet).Header().Get(header) != "" {
			t.Errorf("guest=%v: header still set after delete", guest)
		}
	}
}
