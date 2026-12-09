package gotify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

const testToken = "CfictionalClientToken01"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, rawQuery, key string }

// upstream is a Gotify server made of fixtures; it checks the key header.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	status   int
	messages []byte
	user     []byte
	appsCode int
	seen     []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Gotify-Key")})
	status, msgs, user, appsCode := u.status, u.messages, u.user, u.appsCode
	u.mu.Unlock()
	if strings.Contains(r.URL.RawQuery, testToken) || strings.Contains(r.URL.Path, testToken) {
		u.t.Errorf("token in the URL: %s", r.URL)
	}
	path := strings.TrimPrefix(r.URL.Path, "/gotify")
	var body []byte
	switch {
	case path == "/current/user":
		body = fixture(u.t, "user.json")
		if len(user) > 0 {
			body = user
		}
	case path == "/application":
		if appsCode != 0 {
			w.WriteHeader(appsCode)
			return
		}
		body = fixture(u.t, "applications.json")
	case path == "/message" || (strings.HasPrefix(path, "/application/") && strings.HasSuffix(path, "/message")):
		body = fixture(u.t, "messages.json")
		if msgs != nil {
			body = msgs
		}
	default:
		http.NotFound(w, r)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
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
	return integration.Card{Type: "gotify.messages", Options: json.RawMessage(options), Connection: &c}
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

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "gotify", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
}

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

// AC4
func TestManifestIsValid(t *testing.T) {
	g := New()
	if _, err := integration.NewRegistry(g); err != nil {
		t.Fatal(err)
	}
	m := g.Manifest()
	if m.ID != "gotify" || m.Category != integration.CategoryMonitoring || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || len(c.Fields) != 1 {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Gotify-Key"}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 || m.Cards[0].Type != "gotify.messages" || m.Cards[0].View != "list" || !integration.PrivateCard(m, m.Cards[0]) {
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

// AC4
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/gotify/"), env()); err != nil {
		t.Fatal(err)
	}
	if r := u.requests(); len(r) != 1 || r[0].path != "/gotify/current/user" || r[0].method != http.MethodGet {
		t.Errorf("requests = %+v", r)
	}
	for name, tt := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"401":        {401, "", integration.CodeUpstreamUnauthorized},
		"403":        {403, "", integration.CodeUpstreamUnauthorized},
		"500":        {500, "", integration.CodeUpstreamStatus},
		"empty obj":  {200, `{}`, integration.CodeInvalidResponse},
		"null":       {200, `null`, integration.CodeInvalidResponse},
		"not an obj": {200, `<html>`, integration.CodeInvalidResponse},
	} {
		u.set(func(u *upstream) {
			u.status = tt.status
			u.user = []byte(tt.body)
		})
		if c, _ := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != tt.code {
			t.Errorf("%s: code = %q, want %s", name, c, tt.code)
		}
	}
}

// AC4
func TestTokenThroughHost(t *testing.T) {
	u := newUpstream(t)
	c := cardOf(t, u.srv.URL, `{"connection":"c1"}`)
	if r := fetchThroughHost(t, c, keyFor(t, u.srv.URL)); r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v", reqs)
	}
	for _, r := range reqs {
		if r.key != testToken {
			t.Errorf("%s: X-Gotify-Key = %q", r.path, r.key)
		}
	}

	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{"no secret": secrets{}, "other origin": keyFor(t, other.srv.URL)} {
		r := fetchThroughHost(t, c, src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if n := len(u.requests()) + len(other.requests()); n != 2 {
		t.Errorf("requests = %d, want only the first fetch's 2", n)
	}
}

// AC5, AC6
func TestMessages(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","limit":5}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var msgReq request
	for _, r := range u.requests() {
		if r.path == "/message" {
			msgReq = r
		}
	}
	if msgReq.rawQuery != "limit=5" {
		t.Errorf("messages request = %+v", msgReq)
	}
	want := []item{
		{Title: "Watchtower", Source: "Watchtower", Time: "2026-01-01T10:05:00Z", Summary: "Container <script>alert(1)</script> restarted", Level: "warning"},
		{Title: "Scrub finished without errors.", Source: "TrueNAS", Time: "2026-01-01T09:00:00Z"},
		{Title: "SMART", Source: "Watchtower", Time: "2026-01-01T07:00:00Z", Summary: "Disk failing", Level: "error"},
		{Title: "Old", Time: "2026-01-01T07:00:00Z", Summary: "From a deleted app"},
	}
	if got := items(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", got, want)
	}
	checked(t, v)
}

// AC5
func TestMessagesOfOneApp(t *testing.T) {
	u := newUpstream(t)
	if _, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","appId":2}`), env()); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, r := range u.requests() {
		if r.path == "/application/2/message" && r.rawQuery == "limit=10" {
			found = true
		}
	}
	if !found {
		t.Errorf("requests = %+v", u.requests())
	}
}

// AC5: app names are a nicety; their failure leaves the source empty.
func TestApplicationsFailure(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.appsCode = 500 })
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, v)
	if len(got) != 4 || got[0].Source != "" {
		t.Errorf("items = %+v", got)
	}
	checked(t, v)
}

// AC6
func TestMessagesAreCut(t *testing.T) {
	u := newUpstream(t)
	long := strings.Repeat("é", 1000)
	var msgs []map[string]any
	for i := range 40 {
		msgs = append(msgs, map[string]any{"id": i, "appid": 2, "title": long, "message": long + "\u0007", "priority": 1, "date": "2026-01-01T10:00:00Z"})
	}
	body, _ := json.Marshal(map[string]any{"messages": msgs})
	u.set(func(u *upstream) { u.messages = body })
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","limit":20}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, v)
	if len(got) != 20 {
		t.Fatalf("items = %d, want 20", len(got))
	}
	if n := len([]rune(got[0].Title)); n != maxTitle {
		t.Errorf("title runes = %d", n)
	}
	if n := len([]rune(got[0].Summary)); n != maxText {
		t.Errorf("summary runes = %d", n)
	}
	checked(t, v)
}

// AC5
func TestFetchErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"401", 401, `{}`, integration.CodeUpstreamUnauthorized},
		{"403", 403, `{}`, integration.CodeUpstreamUnauthorized},
		{"404", 404, `{}`, integration.CodeUpstreamStatus},
		{"500", 500, `{}`, integration.CodeUpstreamStatus},
		{"not JSON", 200, `<html>`, integration.CodeInvalidResponse},
		{"no messages field", 200, `{"other":1}`, integration.CodeInvalidResponse},
		{"over 1 MiB", 200, `{"messages":[]}` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.messages = tt.status, []byte(tt.body) })
			_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
			if c, _ := code(err); c != tt.code {
				t.Errorf("err = %v, want %s", err, tt.code)
			}
		})
	}
	for name, c := range map[string]integration.Card{
		"no connection": {Type: "gotify.messages", Options: json.RawMessage(`{}`)},
		"unknown type":  {Type: "gotify.nope"},
	} {
		if _, err := New().Fetch(context.Background(), c, env()); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
