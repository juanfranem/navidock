package ntfy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testToken = "tk_fictionaltoken0123456789abcdef"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, rawQuery, auth string }

// upstream is an ntfy server made of fixtures.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
	status, body := u.status, u.body
	u.mu.Unlock()
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/health"):
			body = fixture(u.t, "health.json")
		case strings.HasSuffix(r.URL.Path, "/json"):
			body = fixture(u.t, "messages.ndjson")
		default:
			http.NotFound(w, r)
			return
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(status int, body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status, u.body = status, body
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cardOf(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: "ntfy.messages", Options: json.RawMessage(options), Connection: &c}
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

type item struct {
	Title   string `json:"title"`
	Source  string `json:"source"`
	Time    string `json:"time"`
	Summary string `json:"summary"`
	Level   string `json:"level"`
	URL     string `json:"url"`
}

func items(t *testing.T, v integration.Value) []item {
	t.Helper()
	var d struct {
		Items []item `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func checked(t *testing.T, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValueWith("list", false, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, got.Data)
	}
}

// AC1
func TestManifestIsValid(t *testing.T) {
	n := New()
	if _, err := integration.NewRegistry(n); err != nil {
		t.Fatal(err)
	}
	m := n.Manifest()
	if m.ID != "ntfy" || m.Category != integration.CategoryMonitoring || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || len(c.Fields) != 1 {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 || m.Cards[0].Type != "ntfy.messages" || m.Cards[0].View != "list" || !integration.PrivateCard(m, m.Cards[0]) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	keys := []string{m.Cards[0].LabelKey, "connection", "url", "urlHelp", "key", "keyHelp"}
	for _, f := range m.Cards[0].Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && m.I18n[loc][k] == "" {
				t.Errorf("%s: no text for %q", loc, k)
			}
		}
	}
}

// AC1
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/ntfy/"), env()); err != nil {
		t.Fatal(err)
	}
	if r := u.requests(); len(r) != 1 || r[0].path != "/ntfy/v1/health" || r[0].method != http.MethodGet {
		t.Errorf("requests = %+v", r)
	}
	for name, tt := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"503":         {503, `{}`, integration.CodeUpstreamStatus},
		"not healthy": {200, `{"healthy":false}`, integration.CodeInvalidResponse},
		"not json":    {200, `<html>`, integration.CodeInvalidResponse},
	} {
		u.set(tt.status, []byte(tt.body))
		if c, _ := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != tt.code {
			t.Errorf("%s: code = %q, want %s", name, c, tt.code)
		}
	}
}

// AC2, AC6
func TestMessages(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts","hours":6}`), env())
	if err != nil {
		t.Fatal(err)
	}
	r := u.requests()
	if len(r) != 1 || r[0].path != "/alerts/json" {
		t.Fatalf("requests = %+v", r)
	}
	q, _ := url.ParseQuery(r[0].rawQuery)
	if q.Get("poll") != "1" || q.Get("since") != "6h" {
		t.Errorf("query = %q", r[0].rawQuery)
	}
	want := []item{
		{Title: "UPS on battery", Source: "alerts", Time: "2026-01-01T03:01:40Z", Summary: "Power lost at the main socket.", Level: "error"},
		{Title: "Disk <b>sdb</b> temperature high second line", Source: "alerts", Time: "2026-01-01T01:01:40Z", Level: "warning"},
		{Title: "Backup finished", Source: "alerts", Time: "2026-01-01T00:01:40Z", Summary: "Nightly backup of the media share completed."},
	}
	if got := items(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", got, want)
	}
	checked(t, v)

	// limit cuts to the newest.
	v, err = New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts","limit":1}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := items(t, v); len(got) != 1 || got[0].Title != "UPS on battery" {
		t.Errorf("limit 1 = %+v", got)
	}
	if q, _ := url.ParseQuery(u.requests()[1].rawQuery); q.Get("since") != "24h" {
		t.Errorf("default window: query = %q", u.requests()[1].rawQuery)
	}
}

// AC6
func TestMessagesAreCut(t *testing.T) {
	u := newUpstream(t)
	long := strings.Repeat("é", 1000)
	var b strings.Builder
	for i := range 40 {
		line, _ := json.Marshal(map[string]any{"id": i, "time": 1767225600 + i, "event": "message", "title": long, "message": long})
		b.Write(line)
		b.WriteByte('\n')
	}
	u.set(0, []byte(b.String()))
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts","limit":20}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, v)
	if len(got) != 20 {
		t.Fatalf("items = %d, want 20", len(got))
	}
	if n := len([]rune(got[0].Title)); n != maxTitle {
		t.Errorf("title runes = %d, want %d", n, maxTitle)
	}
	if n := len([]rune(got[0].Summary)); n != maxText {
		t.Errorf("summary runes = %d, want %d", n, maxText)
	}
	checked(t, v)
}

// AC2
func TestTopicIsValidated(t *testing.T) {
	good := []string{"alerts", "a", "Home_Lab-2", strings.Repeat("a", 64)}
	bad := []string{"", "../admin", "a/b", "a b", "a?x=1", "a#b", "%2e%2e", "ñandú", strings.Repeat("a", 65), "a\nb"}
	for _, topic := range good {
		if !validTopic(topic) {
			t.Errorf("%q: want valid", topic)
		}
	}
	u := newUpstream(t)
	for _, topic := range bad {
		if validTopic(topic) {
			t.Errorf("%q: want invalid", topic)
		}
		opts, _ := json.Marshal(map[string]any{"connection": "c1", "topic": topic})
		_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, string(opts)), env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%q: code = %q", topic, c)
		}
	}
	if n := len(u.requests()); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

// AC3
func TestTokenThroughHost(t *testing.T) {
	u := newUpstream(t)
	c := cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts"}`)
	src := secrets{"c1": {Integration: "ntfy", Origin: conn(t, u.srv.URL).Origin, Value: testToken, Rev: "1"}}
	if r := fetchThroughHost(t, c, src); r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].auth != "Bearer "+testToken || strings.Contains(reqs[0].rawQuery, testToken) || strings.Contains(reqs[0].path, testToken) {
		t.Errorf("requests = %+v", reqs)
	}

	// Optional: no secret, no header, still works.
	if r := fetchThroughHost(t, c, secrets{}); r.Error != nil || r.Value == nil {
		t.Fatalf("no secret: result = %+v", r)
	}
	if reqs := u.requests(); len(reqs) != 2 || reqs[1].auth != "" {
		t.Errorf("no secret: requests = %+v", reqs)
	}

	// A secret for another origin is not sent.
	other := newUpstream(t)
	src = secrets{"c1": {Integration: "ntfy", Origin: conn(t, other.srv.URL).Origin, Value: testToken, Rev: "1"}}
	fetchThroughHost(t, c, src)
	if reqs := u.requests(); reqs[len(reqs)-1].auth != "" || len(other.requests()) != 0 {
		t.Errorf("token leaked: %+v %+v", reqs, other.requests())
	}
}

// AC3
func TestFetchErrors(t *testing.T) {
	big := []byte(`{"event":"open"}` + strings.Repeat(" ", maxBodyBytes))
	for _, tt := range []struct {
		name   string
		status int
		body   []byte
		code   string
	}{
		{"401", 401, []byte(`{}`), integration.CodeUpstreamUnauthorized},
		{"403", 403, []byte(`{}`), integration.CodeUpstreamUnauthorized},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus},
		{"line not JSON", 200, []byte("<html>login</html>\n"), integration.CodeInvalidResponse},
		{"over 1 MiB", 200, big, integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(tt.status, tt.body)
			_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts"}`), env())
			if c, _ := code(err); c != tt.code {
				t.Errorf("err = %v, want %s", err, tt.code)
			}
		})
	}
	for name, c := range map[string]integration.Card{
		"no connection": {Type: "ntfy.messages", Options: json.RawMessage(`{"topic":"alerts"}`)},
		"unknown type":  {Type: "ntfy.nope"},
	} {
		if _, err := New().Fetch(context.Background(), c, env()); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	// No messages at all is an empty list, not an error.
	u := newUpstream(t)
	u.set(0, []byte(""))
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","topic":"alerts"}`), env())
	if err != nil || len(items(t, v)) != 0 {
		t.Errorf("empty: %v %s", err, v.Data)
	}
}
