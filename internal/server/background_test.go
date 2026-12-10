package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
