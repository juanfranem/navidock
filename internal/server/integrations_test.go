package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

func TestIntegrationsCatalog(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Integrations: integrationtest.Catalog()})
	res := do(t, h, http.MethodGet, "/api/integrations")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	if cc := res.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	body := res.Body.String()
	for _, want := range []string{`{"contract":1,"integrations":[{"id":"fake"`, `"type":"fake.counter"`, `"ttlSec":600`, `"i18n":{"en":`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
	if res := do(t, h, http.MethodHead, "/api/integrations"); res.Code != http.StatusOK {
		t.Errorf("HEAD = %d", res.Code)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		res := do(t, h, method, "/api/integrations")
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s = %d, Allow %q", method, res.Code, res.Header().Get("Allow"))
		}
	}
}

func TestIntegrationsCatalogEmpty(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t)})
	res := do(t, h, http.MethodGet, "/api/integrations")
	if got := strings.TrimSpace(res.Body.String()); res.Code != http.StatusOK || got != `{"contract":1,"integrations":[]}` {
		t.Fatalf("%d %s", res.Code, got)
	}
}

func TestIntegrationsCatalogFollowsSwaps(t *testing.T) {
	cat := integration.NewCatalog(nil)
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Integrations: cat})
	if res := do(t, h, http.MethodGet, "/api/integrations"); strings.Contains(res.Body.String(), `"fake"`) {
		t.Fatalf("before the swap: %s", res.Body)
	}
	cat.Swap(integrationtest.Registry())
	if res := do(t, h, http.MethodGet, "/api/integrations"); !strings.Contains(res.Body.String(), `"id":"fake"`) {
		t.Fatalf("after the swap: %s", res.Body)
	}
}

func TestPutConfigWithIntegrationCard(t *testing.T) {
	store, err := config.Load(t.TempDir(), config.WithIntegrations(integrationtest.Catalog()))
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: integrationtest.Catalog()})
	card := func(variant string) string {
		return `{"version":7,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
			`{"id":"c1","type":"fake.counter","w":1,"h":1,"variant":"` + variant + `","options":{"label":"A"}}]}]}]}`
	}
	_, etag := store.Get()
	res := put(t, h, putReq{body: card("tile"), contentType: "application/json", ifMatch: etag})
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), `"path":"boards[0].sections[0].cards[0].variant","code":"invalid_format"`) {
		t.Fatalf("tile: %d %s", res.Code, res.Body)
	}
	res = put(t, h, putReq{body: card("stat"), contentType: "application/json", ifMatch: etag})
	if res.Code != http.StatusOK {
		t.Fatalf("stat: %d %s", res.Code, res.Body)
	}
}
