package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// TestCatalogSwapKeepsConfig: the stored config with an external card
// ("fake.counter", with options its schema would refuse) stays valid while
// its plugin comes and goes.
func TestCatalogSwapKeepsConfig(t *testing.T) {
	dir := t.TempDir()
	file := fmt.Sprintf(`{"version":%d,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"e1","type":"fake.counter","w":1,"h":1,"variant":"stat","options":{"bogus":1}}]}]}]}`, config.CurrentVersion)
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(nil)
	store, err := config.Load(dir, config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat})
	steps := []struct {
		name string
		reg  *integration.Registry
	}{
		{"empty", nil},
		{"installed", integrationtest.Registry()},
		{"removed", nil},
	}
	for _, step := range steps {
		cat.Swap(step.reg)
		res := do(t, h, http.MethodGet, "/api/config")
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"bogus": 1`) {
			t.Fatalf("%s: GET %d %s", step.name, res.Code, res.Body)
		}
		_, etag := store.Get()
		res = put(t, h, putReq{body: res.Body.String(), contentType: "application/json", ifMatch: etag})
		if res.Code != http.StatusOK {
			t.Fatalf("%s: PUT %d %s", step.name, res.Code, res.Body)
		}
	}
}

func TestPutConfigTooLargeOnceStored(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "t", Static: builtUI, Config: store})
	items := strings.TrimSuffix(strings.Repeat("0,", 4000), ",")
	cards := make([]string, 20)
	for i := range cards {
		cards[i] = fmt.Sprintf(`{"id":"c%d","type":"news.feed","w":1,"h":1,"options":{"a":[%s]}}`, i, items)
	}
	body := fmt.Sprintf(`{"version":%d,"boards":[{"id":"b","slug":"home","title":"Home","sections":[`+
		`{"id":"s","title":"","span":1,"cards":[%s]}]}]}`, config.CurrentVersion, strings.Join(cards, ","))
	if len(body) > config.MaxDocumentBytes {
		t.Fatalf("the request itself is %d bytes", len(body))
	}
	_, etag := store.Get()
	res := put(t, h, putReq{body: body, contentType: "application/json", ifMatch: etag})
	if res.Code != http.StatusRequestEntityTooLarge || !strings.Contains(res.Body.String(), `"error":"too_large"`) {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
}
