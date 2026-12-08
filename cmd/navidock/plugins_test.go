package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/plugin"
	"github.com/juanfranem/navidock/internal/secrets"
	"github.com/juanfranem/navidock/internal/server"
	"github.com/juanfranem/navidock/web"
)

const fixtures = "../../internal/plugin/testdata"

// installFixture copies an example package into dataDir as an installed
// plugin; tamper changes the file after hashing it.
func installFixture(t *testing.T, dataDir, file, id, version string, tamper bool) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtures, "packages", file))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if tamper {
		data = bytes.Replace(data, []byte("Weekly forecast"), []byte("Weekly 4ecast"), 1)
	}
	dir := filepath.Join(dataDir, "plugins", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, version+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"id": id, "source": "github.com/acme/" + id, "version": version, "sha256": hex.EncodeToString(sum[:])}
}

// pluginDataDir has a valid plugin (pihole) and a modified one (skycast).
func pluginDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	state, _ := json.Marshal(map[string]any{"plugins": []map[string]string{
		installFixture(t, dir, "pihole.json", "pihole", "1.0.0", false),
		installFixture(t, dir, "weather.json", "skycast", "2.1.0", true),
	}})
	if err := os.WriteFile(filepath.Join(dir, "plugins", "state.json"), state, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// startWith builds the server as run does, with cards of both plugins.
func startWith(t *testing.T, dataDir string, noPlugins bool, upstream string) http.Handler {
	t.Helper()
	cat, plugins, err := loadIntegrations(dataDir, noPlugins, "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := config.Load(dataDir, config.WithIntegrations(cat), config.WithBuiltinIDs(plugins.Expect.BuiltinIDs))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"p1","type":"pihole.summary","w":2,"h":2,"options":{"server":%q}},`+
		`{"id":"w1","type":"skycast.week","w":4,"h":2,"options":{"lat":"40.4","lon":"-3.7"}}]}]}]}`, config.CurrentVersion, upstream)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	return server.New(server.Options{
		Version: "t", Static: web.FS(), Config: store, Integrations: cat,
		Values: integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "NaviDock/test"}),
	})
}

func get(t *testing.T, h http.Handler, path string) []byte {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Host = "localhost"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.Bytes()
}

// AC8: installed plugins are loaded at start-up and their cards fetch.
func TestInstalledPluginsEndToEnd(t *testing.T) {
	response, err := os.ReadFile(filepath.Join(fixtures, "responses", "pihole-summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gotPath string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write(response)
	}))
	defer up.Close()
	h := startWith(t, pluginDataDir(t), false, up.URL)

	var catalog struct {
		Integrations []integration.Manifest `json:"integrations"`
	}
	if err := json.Unmarshal(get(t, h, "/api/integrations"), &catalog); err != nil {
		t.Fatal(err)
	}
	var pihole *integration.Manifest
	for i, m := range catalog.Integrations {
		switch m.ID {
		case "pihole":
			pihole = &catalog.Integrations[i]
		case "skycast":
			t.Fatal("the modified plugin is in the catalog")
		}
	}
	if pihole == nil || pihole.I18n["en"]["card.summary"] != "Pi-hole summary" {
		t.Fatalf("pihole manifest = %+v", pihole)
	}

	var values map[string]integration.Result
	if err := json.Unmarshal(get(t, h, "/api/values?cards=p1,w1"), &values); err != nil {
		t.Fatal(err)
	}
	p1 := values["p1"]
	if p1.Error != nil || p1.Value == nil || p1.Value.Stat == nil || p1.Value.Stat.Value != "12345" ||
		!strings.Contains(string(p1.Value.Data), `"title":"example.com"`) || gotPath != "/admin/api.php" {
		t.Fatalf("p1 = %v %s (upstream path %q)", p1, valueData(p1), gotPath)
	}
	if w1 := values["w1"]; w1.Error == nil || w1.Error.Code != integration.CodePluginError {
		t.Fatalf("w1 = %v, want plugin_error", w1)
	}
}

func valueData(r integration.Result) string {
	if r.Value == nil {
		return ""
	}
	return string(r.Value.Data)
}

// AC7: -no-plugins starts with the built-ins only and leaves the plugins
// dir alone.
func TestNoPlugins(t *testing.T) {
	dir := pluginDataDir(t)
	statePath := filepath.Join(dir, "plugins", "state.json")
	before, _ := os.ReadFile(statePath)
	infoBefore, _ := os.Stat(statePath)
	h := startWith(t, dir, true, "http://127.0.0.1:1")

	if body := get(t, h, "/api/integrations"); bytes.Contains(body, []byte(`"pihole"`)) {
		t.Fatalf("catalog lists a plugin: %s", body)
	}
	var values map[string]integration.Result
	if err := json.Unmarshal(get(t, h, "/api/values?cards=p1,w1"), &values); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "w1"} {
		if r := values[id]; r.Error == nil || r.Error.Code != integration.CodeNotInstalled {
			t.Fatalf("%s = %v, want not_installed", id, r)
		}
	}
	after, _ := os.ReadFile(statePath)
	infoAfter, _ := os.Stat(statePath)
	if !bytes.Equal(before, after) || !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Fatal("state.json was touched")
	}
}

func TestNoPluginsFlagAndEnv(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		env  string
	}{
		"flag": {args: []string{"-no-plugins"}},
		"env":  {env: "1"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := pluginDataDir(t)
			addr := freeAddr(t)
			ctx, cancel := context.WithCancel(context.Background())
			var logs syncBuffer
			done := make(chan int, 1)
			getenv := func(k string) string {
				if k == "NAVIDOCK_NO_PLUGINS" {
					return tc.env
				}
				return ""
			}
			go func() { done <- run(ctx, append([]string{"-addr", addr, "-data", dir}, tc.args...), getenv, &logs) }()
			waitHealthy(t, addr)
			cancel()
			<-done
			if !strings.Contains(logs.String(), "installed plugins not loaded") || strings.Contains(logs.String(), "plugin not loaded") {
				t.Fatalf("logs:\n%s", logs.String())
			}
		})
	}
}

func TestRunLogsBrokenPlugins(t *testing.T) {
	dir := pluginDataDir(t)
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	var logs syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", dir}, noEnv, &logs) }()
	waitHealthy(t, addr)
	cancel()
	<-done
	if !strings.Contains(logs.String(), "plugin not loaded") || !strings.Contains(logs.String(), "id=skycast code=checksum_mismatch") {
		t.Fatalf("logs:\n%s", logs.String())
	}
}

// syncBuffer is a bytes.Buffer safe for the server goroutine's logs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitHealthy(t *testing.T, addr string) {
	t.Helper()
	for range 100 {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/health", nil)
		if res, err := http.DefaultClient.Do(req); err == nil {
			_ = res.Body.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("server never answered")
}

// The install path checks packages with the runtime start-up uses: the
// trusted auth header stays denied to plugins.
func TestPluginStoreSharesTheStartUpRuntime(t *testing.T) {
	for _, noPlugins := range []bool{false, true} {
		_, store, err := loadIntegrations(t.TempDir(), noPlugins, "Remote-User", slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		rt, ok := store.Expect.Runtimes[plugin.RuntimeDeclarative].(plugin.Declarative)
		if !ok || !slices.Equal(rt.DeniedHeaders, []string{"Remote-User"}) || store.NoLoad != noPlugins ||
			len(store.Expect.BuiltinIDs) != len(store.Builtins) || store.Expect.HostVersion != version {
			t.Fatalf("store = %+v", store)
		}
	}
}

// M8f AC7: a plugin connection's secret is added by the host to requests to
// the connection's address, and never comes back in /api/values.
func TestPluginConnectionEndToEnd(t *testing.T) {
	const token = "tok-0123456789abcdef"
	var gotAuth, gotQuery string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotQuery = r.Header.Get("Authorization"), r.URL.RawQuery
		if r.URL.Path != "/base/api/v1/items" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"name":"Drill"},{"name":"Ladder"}]}`))
	}))
	defer up.Close()

	dir := t.TempDir()
	state, _ := json.Marshal(map[string]any{"plugins": []map[string]string{
		installFixture(t, dir, "homebox.json", "homebox", "1.0.0", false),
	}})
	if err := os.WriteFile(filepath.Join(dir, "plugins", "state.json"), state, 0o600); err != nil {
		t.Fatal(err)
	}
	cat, plugins, err := loadIntegrations(dir, false, "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := config.Load(dir, config.WithIntegrations(cat), config.WithBuiltinIDs(plugins.Expect.BuiltinIDs))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,`+
		`"connections":[{"id":"k1","integration":"homebox","name":"Home","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"h1","type":"homebox.items","w":2,"h":2,"options":{"server":"k1","location":"garage"}}]}]}]}`,
		config.CurrentVersion, up.URL+"/base/")))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	u, _ := url.Parse(up.URL)
	origin, _ := integration.Origin(u)
	if err := sec.Set("k1", "homebox", origin, false, token); err != nil {
		t.Fatal(err)
	}
	h := server.New(server.Options{
		Version: "t", Static: web.FS(), Config: store, Integrations: cat, Secrets: sec,
		Values: integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: sec}),
	})

	var catalog struct {
		Integrations []integration.Manifest `json:"integrations"`
	}
	if err := json.Unmarshal(get(t, h, "/api/integrations"), &catalog); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(catalog.Integrations, func(m integration.Manifest) bool { return m.ID == "homebox" })
	if i < 0 || catalog.Integrations[i].Connection == nil || catalog.Integrations[i].Connection.URLField != "url" ||
		catalog.Integrations[i].Connection.Secret == nil || catalog.Integrations[i].Cards[0].TTL != plugin.MinTTL {
		t.Fatalf("catalog = %+v", catalog.Integrations)
	}

	body := get(t, h, "/api/values?cards=h1")
	var values map[string]integration.Result
	if err := json.Unmarshal(body, &values); err != nil {
		t.Fatal(err)
	}
	if r := values["h1"]; r.Error != nil || !strings.Contains(valueData(r), `"title":"Ladder"`) {
		t.Fatalf("h1 = %v %s", r, valueData(r))
	}
	if gotAuth != "Bearer "+token || gotQuery != "location=garage" {
		t.Fatalf("upstream got Authorization %q, query %q", gotAuth, gotQuery)
	}
	if bytes.Contains(body, []byte(token)) {
		t.Fatalf("values carry the secret: %s", body)
	}
}
