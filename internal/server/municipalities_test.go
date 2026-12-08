package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// M13c AC2: the AEMET municipality list is a cacheable read-class route.
func TestAEMETMunicipalities(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Integrations: integrationtest.Catalog()})
	const path = "/api/integrations/aemet/municipalities"
	res := do(t, h, http.MethodGet, path)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	if ct := res.Header().Get("Content-Type"); ct != "text/tab-separated-values; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := res.Header().Get("Cache-Control"); !strings.Contains(cc, "private") || !strings.Contains(cc, "max-age=") {
		t.Errorf("Cache-Control = %q", cc)
	}
	etag := res.Header().Get("ETag")
	if etag == "" || !strings.Contains(res.Body.String(), "28079\tMadrid") {
		t.Fatalf("ETag %q, body lacks Madrid", etag)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Host = "localhost"
	req.Header.Set("If-None-Match", etag)
	cond := httptest.NewRecorder()
	h.ServeHTTP(cond, req)
	if cond.Code != http.StatusNotModified {
		t.Errorf("conditional GET = %d", cond.Code)
	}
	if res := do(t, h, http.MethodHead, path); res.Code != http.StatusOK || res.Body.Len() != 0 {
		t.Errorf("HEAD = %d, %d bytes", res.Code, res.Body.Len())
	}
	if res := do(t, h, http.MethodPost, path); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", res.Code)
	}
}
