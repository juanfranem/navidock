package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// secretDoc is a document with connections k1 (https://nas.lan, or k1URL),
// k2 (http://other.lan:8096) of the fake integration and x1 of an external
// one; card c1 uses k1, c3 uses k2.
func secretDoc(t *testing.T, k1URL string, withK2 bool) config.Document {
	t.Helper()
	k2, c3 := "", ""
	if withK2 {
		k2 = `{"id":"k2","integration":"fake","name":"Other","options":{"url":"http://other.lan:8096"}},`
		c3 = `,{"id":"c3","type":"fake.conn","w":1,"h":1,"options":{"connection":"k2"}}`
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"fake","name":"NAS","options":{"url":%q}},`+k2+
		`{"id":"x1","integration":"extplug","name":"Ext","options":{}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"fake.conn","w":1,"h":1,"options":{"connection":"k1"}}`+c3+`]}]}]}`, config.CurrentVersion, k1URL)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

type secretServer struct {
	h     http.Handler
	store *config.Store
	sec   *secrets.Store
	dir   string
}

func newSecretServer(t *testing.T, gate Gate) *secretServer {
	t.Helper()
	cat := integrationtest.Catalog()
	dir := t.TempDir()
	store, err := config.Load(dir, config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	s := &secretServer{store: store, dir: dir}
	s.replace(t, secretDoc(t, "https://nas.lan", true))
	if s.sec, err = secrets.Open(filepath.Join(dir, secrets.FileName)); err != nil {
		t.Fatal(err)
	}
	s.h = New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Secrets: s.sec, Gate: gate})
	return s
}

func (s *secretServer) replace(t *testing.T, doc config.Document) {
	t.Helper()
	_, etag := s.store.Get()
	if _, _, err := s.store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
}

func (s *secretServer) send(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, s.h, authReq{method: method, path: path, body: body})
}

// valueCode returns the error code of card id in GET /api/values, "" for a
// value.
func (s *secretServer) valueCode(t *testing.T, id string) string {
	t.Helper()
	res := s.send(t, http.MethodGet, "/api/values?cards="+id, "")
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	r, ok := got[id]
	switch {
	case !ok:
		t.Fatalf("no result for %s: %s", id, res.Body)
	case r.Error != nil:
		return r.Error.Code
	}
	return ""
}

func errorCode(t *testing.T, res *httptest.ResponseRecorder) (string, []config.Problem) {
	t.Helper()
	var body struct {
		Error   string
		Details []config.Problem
	}
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	return body.Error, body.Details
}

func TestSecretRoute(t *testing.T) {
	s := newSecretServer(t, nil)
	const path = "/api/connections/k1/secret"
	if res := s.send(t, http.MethodGet, path, ""); res.Code != 200 || strings.TrimSpace(res.Body.String()) != `{"set":false}` {
		t.Fatalf("GET before = %d %s", res.Code, res.Body)
	}
	for name, tc := range map[string]struct{ body, code string }{
		"missing": {`{}`, config.CodeRequired},
		"empty":   {`{"value":""}`, config.CodeRequired},
		"long":    {`{"value":"` + strings.Repeat("a", maxSecretBytes+1) + `"}`, config.CodeTooLong},
		"newline": {`{"value":"a\nb"}`, config.CodeInvalidFormat},
		"nul":     {`{"value":"a\u0000b"}`, config.CodeInvalidFormat},
	} {
		res := s.send(t, http.MethodPut, path, tc.body)
		code, details := errorCode(t, res)
		if res.Code != 422 || code != "invalid_secret" || len(details) != 1 || details[0] != (config.Problem{Path: "value", Code: tc.code}) {
			t.Errorf("%s: %d %s", name, res.Code, res.Body)
		}
	}
	if res := s.send(t, http.MethodPut, path, `{"value":"k","origin":"https://evil.example"}`); res.Code != 400 {
		t.Errorf("unknown field: %d", res.Code)
	}
	if res := s.send(t, http.MethodPut, "/api/connections/x1/secret", `{"value":"k"}`); res.Code != 422 || !strings.Contains(res.Body.String(), "no_secret") {
		t.Errorf("external connection: %d %s", res.Code, res.Body)
	}
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		res := s.send(t, m, "/api/connections/nope/secret", `{"value":"k"}`)
		if code, _ := errorCode(t, res); res.Code != 404 || code != "unknown_connection" {
			t.Errorf("%s unknown: %d %s", m, res.Code, res.Body)
		}
	}
	if res := s.send(t, http.MethodPost, path, ""); res.Code != 405 || res.Header().Get("Allow") != "GET, PUT, DELETE" {
		t.Errorf("POST: %d allow %q", res.Code, res.Header().Get("Allow"))
	}

	res := s.send(t, http.MethodPut, path, `{"value":"s3cret-value"}`)
	if res.Code != 200 || strings.Contains(res.Body.String(), "s3cret-value") {
		t.Fatalf("PUT = %d %s", res.Code, res.Body)
	}
	if sec, ok := s.sec.Secret("k1"); !ok || sec.Origin != "https://nas.lan" || sec.Integration != "fake" || sec.Value != "s3cret-value" {
		t.Fatalf("stored %+v", sec)
	}
	var state struct {
		Set       bool
		Matches   bool
		UpdatedAt string
	}
	res = s.send(t, http.MethodGet, path, "")
	if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil || !state.Set || !state.Matches || state.UpdatedAt == "" {
		t.Fatalf("GET after = %s", res.Body)
	}
	if res := s.send(t, http.MethodDelete, path, ""); res.Code != 204 {
		t.Fatalf("DELETE = %d", res.Code)
	}
	if res := s.send(t, http.MethodGet, path, ""); strings.TrimSpace(res.Body.String()) != `{"set":false}` {
		t.Fatalf("GET after DELETE = %s", res.Body)
	}
}

func TestSecretRoutesNeedWriteAccess(t *testing.T) {
	s := newSecretServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/connections/k1/secret"},
		{http.MethodPost, "/api/connections/k1/test"},
	} {
		if res := s.send(t, r.method, r.path, `{}`); res.Code != http.StatusUnauthorized {
			t.Errorf("guest %s %s = %d", r.method, r.path, res.Code)
		}
	}
}

// The secret stays bound to the integration and origin it was saved for.
func TestSecretBinding(t *testing.T) {
	s := newSecretServer(t, nil)
	if code := s.valueCode(t, "c3"); code != integration.CodeMissingSecret {
		t.Fatalf("card without a secret: %q", code)
	}
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"k"}`)
	if code := s.valueCode(t, "c1"); code != "" {
		t.Fatalf("card with its secret: %q", code)
	}
	for _, moved := range []string{"https://nas2.lan", "http://nas.lan", "https://nas.lan:8443"} {
		s.replace(t, secretDoc(t, moved, true))
		if code := s.valueCode(t, "c1"); code != integration.CodeMissingSecret {
			t.Errorf("after moving to %s: %q", moved, code)
		}
		if res := s.send(t, http.MethodGet, "/api/connections/k1/secret", ""); !strings.Contains(res.Body.String(), `"matches":false`) {
			t.Errorf("after moving to %s: %s", moved, res.Body)
		}
	}
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"k"}`)
	if code := s.valueCode(t, "c1"); code != "" {
		t.Fatalf("after setting it again: %q", code)
	}
	if sec, _ := s.sec.Secret("k1"); sec.Origin != "https://nas.lan:8443" {
		t.Fatalf("bound to %s", sec.Origin)
	}
	unbound := func(why string) {
		t.Helper()
		if code := s.valueCode(t, "c1"); code != integration.CodeMissingSecret {
			t.Errorf("%s: %q", why, code)
		}
		if res := s.send(t, http.MethodGet, "/api/connections/k1/secret", ""); !strings.Contains(res.Body.String(), `"matches":false`) {
			t.Errorf("%s: %s", why, res.Body)
		}
	}
	insecure := secretDoc(t, "https://nas.lan:8443", true)
	insecure.Connections[0].InsecureTLS = true
	s.replace(t, insecure)
	unbound("after turning certificate checks off")
	s.replace(t, secretDoc(t, "https://nas.lan:8443", true))
	if err := s.sec.Set("k1", "other", "https://nas.lan:8443", false, "k"); err != nil {
		t.Fatal(err)
	}
	unbound("saved for another integration")
}

func TestSecretRevisionInCacheKey(t *testing.T) {
	s := newSecretServer(t, nil)
	ci := cardIndex{store: s.store, cat: integrationtest.Catalog(), fetcher: integration.NewFetcher(integrationtest.Catalog(), integration.FetcherOptions{}), secrets: s.sec}
	key := func() string {
		index, reg := ci.get()
		return integration.Key(index["c1"].card, reg.Version("fake.conn"))
	}
	fetchedAt := func() time.Time {
		t.Helper()
		res := s.send(t, http.MethodGet, "/api/values?cards=c1", "")
		var got map[string]integration.Result
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["c1"].Value == nil || got["c1"].FetchedAt == nil {
			t.Fatalf("values: %s", res.Body)
		}
		return *got["c1"].FetchedAt
	}
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"one"}`)
	first := key()
	before := fetchedAt()
	if !fetchedAt().Equal(before) {
		t.Fatal("not served from the cache")
	}
	time.Sleep(2 * time.Millisecond) // FetchedAt of a new fetch must differ
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"one"}`)
	if key() == first {
		t.Fatal("a replaced secret kept the cache key")
	}
	if fetchedAt().Equal(before) {
		t.Fatal("a replaced secret served the cached value")
	}
	s.send(t, http.MethodDelete, "/api/connections/k1/secret", "")
	if code := s.valueCode(t, "c1"); code != integration.CodeMissingSecret {
		t.Fatalf("after DELETE: %q", code)
	}
}

func TestConfigPutPrunesSecrets(t *testing.T) {
	s := newSecretServer(t, nil)
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"one"}`)
	s.send(t, http.MethodPut, "/api/connections/k2/secret", `{"value":"two"}`)
	body, _ := json.Marshal(secretDoc(t, "https://nas.lan", false))
	_, etag := s.store.Get()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", bytes.NewReader(body))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", etag)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PUT /api/config = %d %s", rec.Code, rec.Body)
	}
	reloaded, err := secrets.Open(filepath.Join(s.dir, secrets.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Secret("k2"); ok {
		t.Error("the removed connection's secret was kept")
	}
	if _, ok := reloaded.Secret("k1"); !ok {
		t.Error("a kept connection lost its secret")
	}
}

// upstream answers /ping with 200 when X-Api-Key is key, 401 otherwise,
// and records the keys it saw.
type upstream struct {
	*httptest.Server
	mu   sync.Mutex
	keys []string
}

func newUpstream(t *testing.T, key string) *upstream {
	u := &upstream{}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.keys = append(u.keys, r.Header.Get("X-Api-Key"))
		u.mu.Unlock()
		if r.Header.Get("X-Api-Key") != key {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(u.Close)
	return u
}

func (u *upstream) seen() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.keys...)
}

func TestConnectionTestRoute(t *testing.T) {
	s := newSecretServer(t, nil)
	up := newUpstream(t, "typed")
	draft := func(url, secret string) string {
		b := `{"connection":{"integration":"fake","name":"New","options":{"url":"` + url + `"}}`
		if secret != "" {
			b += `,"secret":"` + secret + `"`
		}
		return b + "}"
	}
	result := func(res *httptest.ResponseRecorder) string {
		t.Helper()
		if res.Code != 200 {
			t.Fatalf("status %d %s", res.Code, res.Body)
		}
		return strings.TrimSpace(res.Body.String())
	}
	if got := result(s.send(t, http.MethodPost, "/api/connections/n1/test", draft(up.URL, "typed"))); got != `{"ok":true}` {
		t.Errorf("typed secret: %s", got)
	}
	if got := result(s.send(t, http.MethodPost, "/api/connections/n1/test", draft(up.URL, "wrong"))); got != `{"error":{"code":"upstream_unauthorized","status":401},"ok":false}` {
		t.Errorf("wrong secret: %s", got)
	}
	if got := result(s.send(t, http.MethodPost, "/api/connections/n1/test", draft(up.URL, ""))); !strings.Contains(got, integration.CodeMissingSecret) {
		t.Errorf("no secret: %s", got)
	}
	// k1's saved secret is bound to https://nas.lan: a draft pointing k1 at
	// another server does not get it.
	s.send(t, http.MethodPut, "/api/connections/k1/secret", `{"value":"typed"}`)
	if got := result(s.send(t, http.MethodPost, "/api/connections/k1/test", draft(up.URL, ""))); !strings.Contains(got, integration.CodeMissingSecret) {
		t.Errorf("saved secret for another origin: %s", got)
	}
	n := len(up.seen())
	origin := "http://" + up.Listener.Addr().String()
	if err := s.sec.Set("k1", "fake", origin, false, "typed"); err != nil {
		t.Fatal(err)
	}
	if got := result(s.send(t, http.MethodPost, "/api/connections/k1/test", draft(up.URL, ""))); got != `{"ok":true}` {
		t.Errorf("saved secret for this origin: %s", got)
	}
	if keys := up.seen(); len(keys) != n+1 || keys[n] != "typed" {
		t.Errorf("upstream saw %q", keys)
	}

	res := s.send(t, http.MethodPost, "/api/connections/n1/test", `{"connection":{"integration":"fake","name":"New","options":{}}}`)
	if code, details := errorCode(t, res); res.Code != 422 || code != "invalid_config" || len(details) == 0 || !strings.HasPrefix(details[0].Path, "connection.options") {
		t.Errorf("invalid draft: %d %s", res.Code, res.Body)
	}
	res = s.send(t, http.MethodPost, "/api/connections/n1/test", `{"connection":{"integration":"extplug","name":"X","options":{}}}`)
	if code, _ := errorCode(t, res); res.Code != 422 || code != "invalid_config" {
		t.Errorf("external draft: %d %s", res.Code, res.Body)
	}
	res = s.send(t, http.MethodPost, "/api/connections/n1/test", draft(up.URL, `a\nb`))
	if code, _ := errorCode(t, res); res.Code != 422 || code != "invalid_secret" {
		t.Errorf("bad secret: %d %s", res.Code, res.Body)
	}
	if res := s.send(t, http.MethodGet, "/api/connections/n1/test", ""); res.Code != 405 || res.Header().Get("Allow") != "POST" {
		t.Errorf("GET: %d", res.Code)
	}
}

// untestable is the fake integration without its connection tester.
type untestable struct{ c integrationtest.Counter }

func (u untestable) Manifest() integration.Manifest { return u.c.Manifest() }
func (u untestable) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	return u.c.Fetch(ctx, card, env)
}

func TestConnectionTestNotTestable(t *testing.T) {
	reg, err := integration.NewRegistry(untestable{})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat})
	res := send(t, h, authReq{method: http.MethodPost, path: "/api/connections/n1/test",
		body: `{"connection":{"integration":"fake","name":"New","options":{"url":"https://a.example"}},"secret":"k"}`})
	if code, _ := errorCode(t, res); res.Code != 422 || code != "not_testable" {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
}

// AC9: a known secret shows up in no response, log line or config file.
func TestSecretNeverLeaks(t *testing.T) {
	const canary = "CANARY-7f3a-secret"
	var logs bytes.Buffer
	var logMu sync.Mutex
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(lockedWriter{&logs, &logMu}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	s := newSecretServer(t, nil)
	up := newUpstream(t, canary)
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	_ = l.Close()

	var bodies []string
	call := func(method, path, body string) {
		res := s.send(t, method, path, body)
		bodies = append(bodies, method+" "+path+" → "+res.Body.String())
		for k, v := range res.Header() {
			bodies = append(bodies, k+": "+strings.Join(v, ","))
		}
	}
	call(http.MethodPut, "/api/connections/k1/secret", `{"value":"`+canary+`"}`)
	call(http.MethodPut, "/api/connections/k2/secret", `{"value":"`+canary+`"}`)
	call(http.MethodPut, "/api/connections/x1/secret", `{"value":"`+canary+`"}`)
	call(http.MethodPut, "/api/connections/k1/secret", `{"value":"`+canary+`\n"}`)
	call(http.MethodGet, "/api/connections/k1/secret", "")
	call(http.MethodGet, "/api/config", "")
	call(http.MethodGet, "/api/integrations", "")
	call(http.MethodGet, "/api/values?cards=c1,c3", "")
	for _, url := range []string{up.URL, closed} {
		call(http.MethodPost, "/api/connections/n1/test", `{"connection":{"integration":"fake","name":"N","options":{"url":"`+url+`"}},"secret":"`+canary+`"}`)
		call(http.MethodPost, "/api/connections/n1/test", `{"connection":{"integration":"fake","name":"N","options":{"url":"`+url+`"}},"secret":"`+canary+`x"}`)
	}
	// The same with the secret in the query string, where an error that
	// quoted the request URL would reveal it.
	reg, err := integration.NewRegistry(queryCounter{})
	if err != nil {
		t.Fatal(err)
	}
	qcat := integration.NewCatalog(reg)
	qstore, err := config.Load(t.TempDir(), config.WithIntegrations(qcat))
	if err != nil {
		t.Fatal(err)
	}
	qh := New(Options{Version: "t", Static: builtUI, Config: qstore, Integrations: qcat})
	for _, url := range []string{up.URL, closed} {
		res := send(t, qh, authReq{method: http.MethodPost, path: "/api/connections/q1/test",
			body: `{"connection":{"integration":"fake","name":"Q","options":{"url":"` + url + `"}},"secret":"` + canary + `"}`})
		if !strings.Contains(res.Body.String(), `"ok":false`) {
			t.Errorf("query secret test against %s: %s", url, res.Body)
		}
		bodies = append(bodies, "query test → "+res.Body.String())
	}
	call(http.MethodDelete, "/api/connections/k1/secret", "")
	call(http.MethodGet, "/api/values?cards=c1", "")

	for _, b := range bodies {
		if strings.Contains(b, canary) {
			t.Errorf("response reveals the secret: %s", b)
		}
	}
	logMu.Lock()
	if strings.Contains(logs.String(), canary) {
		t.Errorf("log reveals the secret: %s", logs.String())
	}
	logMu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), canary) {
		t.Error("config.json holds the secret")
	}
}

type lockedWriter struct {
	b  *bytes.Buffer
	mu *sync.Mutex
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

// queryCounter is the fake integration with its secret in the query string.
type queryCounter struct{ integrationtest.Counter }

func (queryCounter) Manifest() integration.Manifest {
	m := integrationtest.Counter{}.Manifest()
	m.Connection.Secret = &integration.SecretSpec{LabelKey: "apiKey", In: integration.SecretInQuery, Name: "api_key"}
	return m
}
