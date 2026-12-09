package server

import (
	"context"
	"encoding/json"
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

// testableCounter is the fake integration with a connection tester.
type testableCounter struct{ integrationtest.Counter }

func (testableCounter) TestConnection(context.Context, integration.Connection, integration.Env) error {
	return nil
}

// noConn is an integration without a connection.
type noConn struct{ integrationtest.Counter }

func (noConn) Manifest() integration.Manifest {
	m := integrationtest.Counter{}.Manifest()
	m.ID, m.Cards, m.Connection = "noconn", m.Cards[:1], nil
	m.Cards[0].Type = "noconn.counter"
	return m
}

func TestIntegrationsCatalogServesConnections(t *testing.T) {
	reg, err := integration.NewRegistry(testableCounter{}, noConn{})
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Integrations: integration.NewCatalog(reg)})
	res := do(t, h, http.MethodGet, "/api/integrations")
	var body struct {
		Integrations []map[string]json.RawMessage `json:"integrations"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || len(body.Integrations) != 2 {
		t.Fatalf("%v: %s", err, res.Body)
	}
	got := map[string]string{}
	for _, m := range body.Integrations {
		var id string
		_ = json.Unmarshal(m["id"], &id)
		got[id] = string(m["connection"])
	}
	want := `{"labelKey":"conn","fields":[{"key":"url","type":"url","labelKey":"url","required":true}],"urlField":"url",` +
		`"insecureTls":true,"secret":{"labelKey":"apiKey","in":"header","name":"X-Api-Key"},"testable":true,"actionSwitch":false}`
	if got["fake"] != want {
		t.Errorf("fake connection\n got %s\nwant %s", got["fake"], want)
	}
	if c, ok := got["noconn"]; !ok || c != "" {
		t.Errorf("noconn connection = %q, want it left out", c)
	}
	if !strings.Contains(res.Body.String(), `{"key":"connection","type":"connection","labelKey":"connection","required":true}`) {
		t.Errorf("card field missing: %s", res.Body)
	}
}
