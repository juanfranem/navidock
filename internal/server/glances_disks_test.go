package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/glances"
	"github.com/juanfranem/navidock/internal/secrets"
)

// M14e2 and ADR 0065: mount point names can reveal share, user or backup
// names, so glances.disks is for signed-in users only; the other Glances
// cards stay public. A guest gets sign_in_required and Glances receives no
// fs request for them.
func TestGlancesDisksAreSignedInOnly(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/fs") {
			_, _ = w.Write([]byte(`[{"mnt_point":"/mnt/secret-backup-of-ana","size":100,"used":10,"percent":10}]`))
			return
		}
		_, _ = w.Write([]byte(`{"total":5}`))
	}))
	t.Cleanup(srv.Close)
	count := func(suffix string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, p := range paths {
			if strings.HasSuffix(p, suffix) {
				n++
			}
		}
		return n
	}

	build := func(gate Gate) http.Handler {
		reg, err := integration.NewRegistry(glances.New())
		if err != nil {
			t.Fatal(err)
		}
		cat := integration.NewCatalog(reg)
		store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
			`{"id":"g1","integration":"glances","name":"Box","options":{"url":%q,"apiVersion":"5","username":"glances"}}],`+
			`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
			`{"id":"dsk","type":"glances.disks","w":2,"h":2,"options":{"connection":"g1"}},`+
			`{"id":"sys","type":"glances.system","w":2,"h":2,"options":{"connection":"g1"}}]}]}]}`,
			config.CurrentVersion, srv.URL)))
		if err != nil {
			t.Fatal(err)
		}
		_, etag := store.Get()
		if _, _, err = store.Replace(etag, doc); err != nil {
			t.Fatal(err)
		}
		sec := secrets.NewMemory()
		fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
		return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
	}

	t.Run("guest", func(t *testing.T) {
		h := build(&fakeGate{deny: map[Access]bool{AccessWrite: true}})
		vals := do(t, h, http.MethodGet, "/api/values?cards=dsk,sys")
		var got map[string]integration.Result
		if err := json.Unmarshal(vals.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["dsk"]; r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("disks = %+v, want sign_in_required", r)
		}
		if r := got["sys"]; r.Value == nil || r.Error != nil {
			t.Errorf("system = %+v, want a value", r)
		}
		if strings.Contains(vals.Body.String(), "secret-backup") {
			t.Errorf("a mount point leaked to a guest: %s", vals.Body)
		}
		if n := count("/fs"); n != 0 {
			t.Errorf("Glances got %d fs requests for a guest", n)
		}
		if count("/cpu") == 0 {
			t.Error("the public card was not fetched")
		}
	})

	t.Run("signed in", func(t *testing.T) {
		h := build(&fakeGate{})
		vals := do(t, h, http.MethodGet, "/api/values?cards=dsk")
		if !strings.Contains(vals.Body.String(), "secret-backup-of-ana") {
			t.Errorf("signed-in user got %s", vals.Body)
		}
	})
}
