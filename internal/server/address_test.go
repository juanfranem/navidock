package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// Tests of secret addresses through the HTTP API (ADR 0063, M11e1) with the
// test-only integration "addr".

const (
	calToken = "private-TOKENTOKEN1234567890"
	calBase  = "/cal/" + calToken
)

// logCapture collects what the program logs while a test runs.
type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logCapture) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logCapture) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type addrServer struct {
	h     http.Handler
	store *config.Store
	sec   *secrets.Store
	seen  *integrationtest.AddrSeen
	cal   *httptest.Server
	hits  *hitCounter
	log   *logCapture
	// all is every response body the test read, to look for leaks in.
	all strings.Builder
}

type hitCounter struct {
	mu sync.Mutex
	n  int
}

func (c *hitCounter) add() { c.mu.Lock(); c.n++; c.mu.Unlock() }
func (c *hitCounter) get() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// newAddrServer starts a fake calendar server and a NaviDock server with a
// connection a1 and a card c1 of the "addr" integration.
func newAddrServer(t *testing.T) *addrServer {
	t.Helper()
	s := &addrServer{seen: &integrationtest.AddrSeen{}, hits: &hitCounter{}, log: &logCapture{}}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(s.log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	s.cal = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.add()
		rest := strings.TrimPrefix(r.URL.Path, calBase)
		switch rest {
		case "/gone":
			http.NotFound(w, r)
		case "/boom":
			w.WriteHeader(http.StatusInternalServerError)
		case "/redirect-bad":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
		case "/redirect-ok":
			http.Redirect(w, r, calBase+"/alpha", http.StatusFound)
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("x"), integration.MaxAddressBody+1))
		case "/echo":
			// A file that names its own address.
			_, _ = fmt.Fprintf(w, "BEGIN:VCALENDAR\nsee %s\n", strings.TrimPrefix(calBase, "/")+"/echo")
		case "/page":
			_, _ = w.Write([]byte("<html>not a calendar</html>"))
		default:
			_, _ = fmt.Fprintf(w, "BEGIN:VCALENDAR\nname %s\nEND:VCALENDAR\n", strings.TrimPrefix(rest, "/"))
		}
	}))
	t.Cleanup(s.cal.Close)

	reg, err := integration.NewRegistry(integrationtest.Counter{}, integrationtest.Addr{Seen: s.seen})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	dir := t.TempDir()
	if s.store, err = config.Load(dir, config.WithIntegrations(cat)); err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"a1","integration":"addr","name":"Family","options":{}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"addr.read","w":1,"h":1,"options":{"connection":"a1"}}]}]}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	s.replace(t, doc)
	if s.sec, err = secrets.Open(filepath.Join(dir, secrets.FileName)); err != nil {
		t.Fatal(err)
	}
	s.h = New(Options{Version: "t", Static: builtUI, Config: s.store, Integrations: cat, Secrets: s.sec})
	return s
}

func (s *addrServer) replace(t *testing.T, doc config.Document) {
	t.Helper()
	_, etag := s.store.Get()
	if _, _, err := s.store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
}

func (s *addrServer) send(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	res := send(t, s.h, authReq{method: method, path: path, body: body})
	s.all.WriteString(res.Body.String())
	return res
}

func (s *addrServer) put(t *testing.T, id, value string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"value": value})
	return s.send(t, http.MethodPut, "/api/connections/"+id+"/secret", string(b))
}

// address is a calendar address on the fake server.
func (s *addrServer) address(rest string) string { return s.cal.URL + calBase + rest }

func (s *addrServer) result(t *testing.T, id string) integration.Result {
	t.Helper()
	res := s.send(t, http.MethodGet, "/api/values?cards="+id, "")
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got[id]
}

func (s *addrServer) code(t *testing.T, id string) string {
	t.Helper()
	if r := s.result(t, id); r.Error != nil {
		return r.Error.Code
	}
	return ""
}

func TestAddressSecretIsCheckedAndNormalised(t *testing.T) {
	const path = "/api/connections/a1/secret"
	tests := []struct {
		name  string
		value string
		want  string // stored value; "" when refused
		code  string
	}{
		{"https as typed", "https://cal.example/dav/" + calToken + "/basic.ics?x=1", "https://cal.example/dav/" + calToken + "/basic.ics?x=1", ""},
		{"http as typed", "http://radicale.lan:5232/u/cal.ics", "http://radicale.lan:5232/u/cal.ics", ""},
		{"webcal", "webcal://cal.example/p/x.ics", "https://cal.example/p/x.ics", ""},
		{"webcals", "webcals://cal.example/p/x.ics", "https://cal.example/p/x.ics", ""},
		{"upper-case https", "HTTPS://cal.example/P/x.ics", "https://cal.example/P/x.ics", ""},
		{"mixed-case webcal", "Webcal://cal.example/p/x.ics", "https://cal.example/p/x.ics", ""},
		{"fragment dropped", "https://cal.example/p/x.ics#frag", "https://cal.example/p/x.ics", ""},
		{"empty", "", "", config.CodeRequired},
		{"too long", "https://cal.example/" + strings.Repeat("a", 2048), "", config.CodeTooLong},
		{"another scheme", "ftp://cal.example/x.ics", "", config.CodeInvalidURL},
		{"no scheme", "cal.example/x.ics", "", config.CodeInvalidURL},
		{"no host", "https:///x.ics", "", config.CodeInvalidURL},
		{"non-ASCII host", "https://cäl.example/x.ics", "", config.CodeInvalidURL},
		{"percent in host", "https://cal%2eexample/x.ics", "", config.CodeInvalidURL},
		{"user and password", "https://user:pass@cal.example/x.ics", "", config.CodeInvalidURL},
		{"user only", "https://user@cal.example/x.ics", "", config.CodeInvalidURL},
		{"space", "https://cal.example/a b.ics", "", config.CodeInvalidFormat},
		{"newline", "https://cal.example/a\nb.ics", "", config.CodeInvalidFormat},
		{"javascript", "javascript:alert(1)", "", config.CodeInvalidURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newAddrServer(t)
			res := s.put(t, "a1", tt.value)
			if tt.code != "" {
				code, details := errorCode(t, res)
				if res.Code != 422 || code != "invalid_secret" || len(details) != 1 || details[0] != (config.Problem{Path: "value", Code: tt.code}) {
					t.Fatalf("%d %s, want invalid_secret %s", res.Code, res.Body, tt.code)
				}
				if _, ok := s.sec.Secret("a1"); ok {
					t.Fatal("a refused address was stored")
				}
				if tt.value != "" && strings.Contains(res.Body.String(), strings.TrimSpace(tt.value)) {
					t.Fatalf("the answer repeats the value: %s", res.Body)
				}
				return
			}
			if res.Code != 200 {
				t.Fatalf("%d %s", res.Code, res.Body)
			}
			if got, ok := s.sec.Secret("a1"); !ok || got.Value != tt.want {
				t.Fatalf("stored %q, want %q", got.Value, tt.want)
			}
			if strings.Contains(res.Body.String(), "cal.example") || strings.Contains(res.Body.String(), calToken) {
				t.Fatalf("the answer carries the address: %s", res.Body)
			}
			var state map[string]any
			res = s.send(t, http.MethodGet, path, "")
			if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
				t.Fatal(err)
			}
			wantKeys := map[string]bool{"set": true, "matches": true, "updatedAt": true}
			if strings.HasPrefix(tt.want, "http://") {
				wantKeys["plainHttp"] = true
			}
			if len(state) != len(wantKeys) {
				t.Fatalf("state %v, want keys %v", state, wantKeys)
			}
			for k := range wantKeys {
				if _, ok := state[k]; !ok {
					t.Fatalf("state %v lacks %q", state, k)
				}
			}
			if state["matches"] != true || (wantKeys["plainHttp"] && state["plainHttp"] != true) {
				t.Fatalf("state %v", state)
			}
		})
	}
}

func TestAddressNeverReachesTheConfigOrItsExport(t *testing.T) {
	s := newAddrServer(t)
	if res := s.put(t, "a1", s.address("/alpha")); res.Code != 200 {
		t.Fatal(res.Body)
	}
	body, _ := s.store.Get()
	for _, text := range []string{string(body), s.send(t, http.MethodGet, "/api/config", "").Body.String()} {
		if strings.Contains(text, calToken) || strings.Contains(text, s.cal.URL) {
			t.Fatalf("the config holds the address: %s", text)
		}
	}
}

func TestAddressBindingFollowsTheStoredIntegration(t *testing.T) {
	s := newAddrServer(t)
	s.put(t, "a1", s.address("/alpha"))
	if code := s.code(t, "c1"); code != "" {
		t.Fatalf("saved address: %q", code)
	}
	hits := s.hits.get()

	// The stored connection becomes one of another integration (a config PUT
	// or an import): the address is neither used nor sent anywhere.
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"a1","integration":"fake","name":"Family","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c2","type":"fake.conn","w":1,"h":1,"options":{"connection":"a1"}}]}]}]}`, config.CurrentVersion, s.cal.URL)))
	if err != nil {
		t.Fatal(err)
	}
	s.replace(t, doc)
	var state struct{ Set, Matches bool }
	res := s.send(t, http.MethodGet, "/api/connections/a1/secret", "")
	if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil || !state.Set || state.Matches {
		t.Fatalf("state %s", res.Body)
	}
	if code := s.code(t, "c2"); code != integration.CodeMissingSecret {
		t.Fatalf("after the integration changed: %q", code)
	}
	body := `{"connection":{"id":"a1","integration":"fake","name":"F","options":{"url":"` + s.cal.URL + `"}}}`
	if res := s.send(t, http.MethodPost, "/api/connections/a1/test", body); !strings.Contains(res.Body.String(), "missing_secret") {
		t.Fatalf("test with a changed integration: %s", res.Body)
	}
	if s.hits.get() != hits {
		t.Fatalf("%d requests went out after the integration changed", s.hits.get()-hits)
	}

	// A key saved for the fake integration is never read as an address.
	s.put(t, "a1", "a-plain-key-value")
	if code := s.code(t, "c2"); code == integration.CodeMissingSecret {
		t.Fatalf("a key saved for its own integration should work: %q", code)
	}
	back, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"a1","integration":"addr","name":"Family","options":{}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"addr.read","w":1,"h":1,"options":{"connection":"a1"}}]}]}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	s.replace(t, back)
	hits = s.hits.get()
	if code := s.code(t, "c1"); code != integration.CodeMissingSecret || s.hits.get() != hits {
		t.Fatalf("a key read as an address: code %q, %d requests", code, s.hits.get()-hits)
	}
}

func TestRemovingAnAddressConnectionPrunesItsSecret(t *testing.T) {
	s := newAddrServer(t)
	s.put(t, "a1", s.address("/alpha"))
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.store.Get()
	b, _ := json.Marshal(doc)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/api/config", bytes.NewReader(b))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", etag)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PUT config: %d %s", rec.Code, rec.Body)
	}
	if _, ok := s.sec.Secret("a1"); ok {
		t.Fatal("the entry of a removed connection stayed")
	}
}

func TestAddressValuesAndReplacing(t *testing.T) {
	s := newAddrServer(t)
	if code := s.code(t, "c1"); code != integration.CodeMissingSecret || s.hits.get() != 0 {
		t.Fatalf("without an address: %q, %d requests", code, s.hits.get())
	}
	title := func() string {
		r := s.result(t, "c1")
		if r.Error != nil || r.Value == nil {
			t.Fatalf("result %+v", r)
		}
		var d struct{ Items []struct{ Title string } }
		_ = json.Unmarshal(r.Value.Data, &d)
		return d.Items[1].Title
	}
	s.put(t, "a1", s.address("/alpha"))
	if got := title(); got != "name alpha" {
		t.Fatalf("title %q", got)
	}
	s.put(t, "a1", s.address("/beta"))
	if got := title(); got != "name beta" {
		t.Fatalf("after replacing, the card shows %q: it was not fetched again", got)
	}
	if s.seen.Card == "" || strings.Contains(s.seen.Card+s.seen.Env, calToken) || strings.Contains(s.seen.Card+s.seen.Env, s.cal.URL) {
		t.Fatalf("the integration saw the address: %s %s", s.seen.Card, s.seen.Env)
	}
}

func TestAddressesLeakNowhere(t *testing.T) {
	s := newAddrServer(t)
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	cases := []struct {
		name    string
		address string
		want    string
	}{
		{"works", s.address("/alpha"), ""},
		{"404", s.address("/gone"), integration.CodeUpstreamStatus},
		{"500", s.address("/boom"), integration.CodeUpstreamStatus},
		{"not a calendar", s.address("/page"), ""},
		{"unreachable", closedURL + calBase + "/alpha", integration.CodeUpstreamUnreachable},
		{"redirect to metadata", s.address("/redirect-bad"), integration.CodeBlockedAddress},
		{"link-local", "http://169.254.169.254" + calBase + "/x", integration.CodeBlockedAddress},
		{"too big", s.address("/big"), integration.CodeInvalidResponse},
		{"echoes itself", s.address("/echo"), integration.CodeInvalidValue},
	}
	for _, tc := range cases {
		if res := s.put(t, "a1", tc.address); res.Code != 200 {
			t.Fatalf("%s: PUT %d %s", tc.name, res.Code, res.Body)
		}
		if got := s.code(t, "c1"); got != tc.want {
			t.Errorf("%s: code %q, want %q", tc.name, got, tc.want)
		}
		body, _ := json.Marshal(map[string]any{
			"connection": map[string]any{"id": "a1", "integration": "addr", "name": "Family", "options": map[string]any{}},
			"secret":     tc.address,
		})
		s.send(t, http.MethodPost, "/api/connections/a1/test", string(body))
		s.send(t, http.MethodPost, "/api/connections/a1/test", `{"connection":{"id":"a1","integration":"addr","name":"Family","options":{}}}`)
		s.send(t, http.MethodGet, "/api/connections/a1/secret", "")
	}
	// Error paths of the routes themselves.
	s.put(t, "a1", "https://user:"+calToken+"@cal.example/x")
	s.put(t, "a1", "https://cal.example/"+calToken+" x")
	s.send(t, http.MethodPost, "/api/connections/a1/test", `{"connection":{"id":"a1","integration":"addr","name":"F","options":{}},"secret":"ftp://x/`+calToken+`"}`)
	s.send(t, http.MethodGet, "/api/config", "")
	s.send(t, http.MethodGet, "/api/integrations", "")
	s.send(t, http.MethodGet, "/api/values", "")

	everything := s.all.String() + "\n" + s.log.text()
	for _, needle := range []string{calToken, url.PathEscape(calToken), url.QueryEscape(s.cal.URL), "TOKENTOKEN"} {
		if strings.Contains(everything, needle) {
			i := strings.Index(everything, needle)
			t.Fatalf("%q found in responses or logs: ...%s...", needle, everything[max(0, i-60):min(len(everything), i+80)])
		}
	}
}

func TestTestRouteWithAnAddress(t *testing.T) {
	s := newAddrServer(t)
	post := func(secret string) *httptest.ResponseRecorder {
		body := map[string]any{"connection": map[string]any{"id": "a1", "integration": "addr", "name": "Family", "options": map[string]any{}}}
		if secret != "" {
			body["secret"] = secret
		}
		b, _ := json.Marshal(body)
		return s.send(t, http.MethodPost, "/api/connections/a1/test", string(b))
	}
	if res := post(s.address("/alpha")); res.Body.String() == "" || strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
		t.Fatalf("typed address: %s", res.Body)
	}
	if res := post(s.address("/gone")); strings.TrimSpace(res.Body.String()) != `{"error":{"code":"upstream_status","status":404},"ok":false}` {
		t.Fatalf("typed 404: %s", res.Body)
	}
	if res := post(s.address("/page")); !strings.Contains(res.Body.String(), `"invalid_response"`) {
		t.Fatalf("not a calendar: %s", res.Body)
	}
	for _, bad := range []string{"ftp://x/y", "https://u:p@x.example/y", "https://x.example/a b"} {
		res := post(bad)
		_, details := errorCode(t, res)
		if res.Code != 422 || len(details) != 1 || details[0].Path != "secret" {
			t.Fatalf("typed %q: %d %s", bad, res.Code, res.Body)
		}
	}
	// webcal is read as https: the fake server speaks http, so a typed
	// webcal:// address cannot reach it, and the test says so without a request.
	hits := s.hits.get()
	if res := post("webcal://" + strings.TrimPrefix(s.cal.URL, "http://") + calBase + "/alpha"); strings.Contains(res.Body.String(), `"ok":true`) {
		t.Fatalf("webcal over a plain-http server worked: %s", res.Body)
	}
	if s.hits.get() != hits {
		t.Fatal("a webcal address was read as http")
	}
	// Without a typed one, the saved address is used.
	if res := post(""); !strings.Contains(res.Body.String(), "missing_secret") {
		t.Fatalf("nothing saved or typed: %s", res.Body)
	}
	s.put(t, "a1", s.address("/alpha"))
	if res := post(""); strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
		t.Fatalf("saved address: %s", res.Body)
	}
}

func TestSecretOfAnAddressIsRefusedForPlugins(t *testing.T) {
	// The server never offers an address secret to plugins; the plugin package
	// tests cover the manifest. Here: a connection of an unknown integration
	// has no secret to save.
	s := newAddrServer(t)
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"x1","integration":"extplug","name":"Ext","options":{}}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	s.replace(t, doc)
	if res := s.put(t, "x1", s.address("/alpha")); res.Code != 422 || !strings.Contains(res.Body.String(), "no_secret") {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
}
