package nowplayingcard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/emby"
	"github.com/juanfranem/navidock/internal/integration/jellyfin"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
	"github.com/juanfranem/navidock/internal/integration/plex"
)

var now = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	jfKey    = "jellyfin-key-0123456789abcdef"
	plexTok  = "plex-token-ABCDEF"
	embyKey  = "emby-key-fedcba9876543210"
	jfHeader = `MediaBrowser Token="` + jfKey + `"`
)

// seen is one request a fake saw.
type seen struct{ path, query, credential string }

// server is a fake media server: it answers a fixture once the request has
// been recorded, unless status or body override it.
type fake struct {
	id, path, header, want string
	fixture                string

	mu     sync.Mutex
	reqs   []seen
	status int
	body   string
	*httptest.Server
}

func (s *fake) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *fake) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seen(nil), s.reqs...)
}

func newServer(t *testing.T, id, path, header, want, fixturePath string) *fake {
	t.Helper()
	b, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	s := &fake{id: id, path: path, header: header, want: want, fixture: string(b)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cred := r.Header.Get(header)
		s.mu.Lock()
		s.reqs = append(s.reqs, seen{r.URL.Path, r.URL.RawQuery, cred})
		status, body := s.status, s.body
		s.mu.Unlock()
		switch {
		case cred != want:
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		case status != 0:
			http.Error(w, "x", status)
		case r.URL.Path != path:
			http.NotFound(w, r)
		default:
			if body == "" {
				body = s.fixture
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(s.Close)
	return s
}

type secretMap map[string]integration.Secret

func (s secretMap) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	jf, plex, emby *fake
	fetcher        *integration.Fetcher
	secrets        secretMap
	reg            *integration.Registry
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		jf:   newServer(t, "jellyfin", "/Sessions", "Authorization", jfHeader, "../jellyfin/testdata/sessions.json"),
		plex: newServer(t, "plex", "/status/sessions", "X-Plex-Token", plexTok, "../plex/testdata/sessions.json"),
		emby: newServer(t, "emby", "/emby/Sessions", "X-Emby-Token", embyKey, "../emby/testdata/sessions.json"),
	}
	reg, err := integration.NewRegistry(jellyfin.New(), plex.New(), emby.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	r.secrets = secretMap{}
	for _, c := range []struct {
		s *fake
		v string
	}{{r.jf, jfKey}, {r.plex, plexTok}, {r.emby, embyKey}} {
		r.secrets["c-"+c.s.id] = integration.Secret{Integration: c.s.id, Origin: origin(t, c.s.URL), Value: c.v, Rev: "r1"}
	}
	r.fetcher = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.secrets, Now: func() time.Time { return now }})
	return r
}

func origin(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := integration.Origin(u)
	if !ok {
		t.Fatal(raw)
	}
	return o
}

var names = map[string]string{"jellyfin": "Den Jellyfin", "plex": "Attic Plex", "emby": ""}

func (r *rig) conn(t *testing.T, s *fake) integration.Connection {
	t.Helper()
	m, _, _ := r.reg.Integration(s.id)
	c, err := integration.ResolveConnection(m.Connection, "c-"+s.id, json.RawMessage(fmt.Sprintf(`{"url":%q}`, s.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	c.Integration, c.SecretRev, c.Name = s.id, "r1", names[s.id]
	return c
}

func (r *rig) card(t *testing.T, options string, chosen ...*fake) integration.Card {
	t.Helper()
	conns := map[string]integration.Connection{}
	for _, s := range chosen {
		conns[s.id] = r.conn(t, s)
	}
	return integration.Card{Type: sessionType, Options: json.RawMessage(options), Connections: conns}
}

func (r *rig) all(t *testing.T, extra string) integration.Card {
	return r.card(t, `{"jellyfin":"c-jellyfin","plex":"c-plex","emby":"c-emby"`+extra+`}`, r.jf, r.plex, r.emby)
}

func (r *rig) fetch(t *testing.T, card integration.Card) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fetcher.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

type row struct {
	Title, TitleKey, Subtitle, State string
	Progress                         *int64
}

func rows(t *testing.T, v *integration.Value) []row {
	t.Helper()
	if v == nil {
		t.Fatal("no value")
	}
	var d struct{ Items []row }
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC2
func TestManifest(t *testing.T) {
	m := New().Manifest()
	if err := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); err != nil {
		t.Fatal(err)
	}
	if m.ID != "nowplaying" || m.Connection != nil || !m.Private || m.Category != integration.CategoryMedia || len(m.Cards) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	c := m.Cards[0]
	if c.Type != "nowplaying.sessions" || c.View != "progress" || !c.Stat || c.TTL != 30*time.Second || c.W != 2 || c.H != 2 {
		t.Fatalf("card %+v", c)
	}
	var keys []string
	for _, f := range c.Fields {
		keys = append(keys, f.Key)
		switch f.Key {
		case "jellyfin", "plex", "emby":
			if f.Type != integration.FieldConnection || f.Integration != f.Key || f.Required {
				t.Errorf("field %+v", f)
			}
		case "limit":
			if *f.Min != 1 || *f.Max != 50 || string(f.Default) != "10" {
				t.Errorf("limit %+v", f)
			}
		}
	}
	if strings.Join(keys, ",") != "jellyfin,plex,emby,showUsers,limit" {
		t.Fatalf("fields %v", keys)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"sessions", "serverHelp", "jellyfin", "plex", "emby", "showUsers", "showUsersHelp", "limit",
			"jellyfinDown", "jellyfinAuth", "plexDown", "plexAuth", "embyDown", "embyAuth"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s text %q missing", loc, k)
			}
		}
	}
}

func TestOptionsNeedAtLeastOneServer(t *testing.T) {
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{}`, []integration.Problem{{Path: "options.jellyfin", Code: "required"}, {Path: "options.plex", Code: "required"}, {Path: "options.emby", Code: "required"}}},
		{`{"limit":3,"plex":""}`, []integration.Problem{{Path: "options.jellyfin", Code: "required"}, {Path: "options.plex", Code: "required"}, {Path: "options.emby", Code: "required"}}},
		{`{"plex":"c1"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.opts, func(t *testing.T) {
			spec := New().Manifest().Cards[0]
			got := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.opts), "options")
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

// AC3
func TestMergesTheThreeServers(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.all(t, `,"limit":50`))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// 4 Jellyfin + 3 Plex + 3 Emby sessions.
	if len(got) != 10 || res.Value.Stat == nil || res.Value.Stat.Value != "10" {
		t.Fatalf("rows %d, stat %+v: %+v", len(got), res.Value.Stat, got)
	}
	prefix := []string{"Den Jellyfin", "Attic Plex", "Emby"} // an empty connection name falls back to the product
	at := 0
	for i, p := range prefix {
		n := []int{4, 3, 3}[i]
		for _, it := range got[at : at+n] {
			if it.Subtitle != p && !strings.HasPrefix(it.Subtitle, p+" · ") || it.State == "warning" || it.TitleKey != "" {
				t.Errorf("row %+v does not belong to %q", it, p)
			}
		}
		at += n
	}
	for _, private := range []string{"Robin", "Sam", "alice", "bob", "Firefox", "Chrome"} {
		if strings.Contains(string(res.Value.Data), private) {
			t.Errorf("value contains %q with showUsers off: %s", private, res.Value.Data)
		}
	}
	if _, err := integration.CheckValue("progress", true, *res.Value); err != nil {
		t.Error(err)
	}
}

func TestShowUsersAndOrder(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"jellyfin":"c-jellyfin","showUsers":true,"limit":50}`, r.jf))
	got := rows(t, res.Value)
	var subs []string
	for _, it := range got {
		subs = append(subs, it.Subtitle)
	}
	// By user within the server, as the sessions come with names.
	want := []string{"Den Jellyfin · Robin · Chrome", "Den Jellyfin · Robin · Pixel", "Den Jellyfin · Robin · Robin's living room TV", "Den Jellyfin · Sam · Firefox"}
	if strings.Join(subs, "|") != strings.Join(want, "|") {
		t.Errorf("subtitles %q, want %q", subs, want)
	}
}

func TestEachServerSeesOnlyItsOwnCredential(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.all(t, ``))
	for _, it := range rows(t, res.Value) {
		if it.State == "warning" {
			t.Fatalf("warning row %+v: a server got the wrong credential", it)
		}
	}
	for _, s := range []*fake{r.jf, r.plex, r.emby} {
		reqs := s.requests()
		if len(reqs) != 1 || reqs[0].path != s.path || reqs[0].credential != s.want {
			t.Errorf("%s requests %+v", s.id, reqs)
		}
	}
}

func TestNothingGoesToAServerThatIsNotChosen(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"emby":"c-emby"}`, r.emby))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if len(r.jf.requests())+len(r.plex.requests()) != 0 {
		t.Fatal("a request went to a server that was not chosen")
	}
}

func TestLimitCutsTheRowsNotTheStat(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.all(t, `,"limit":2`))
	if got := rows(t, res.Value); len(got) != 2 || res.Value.Stat.Value != "10" {
		t.Fatalf("rows %+v, stat %+v", got, res.Value.Stat)
	}
}

// AC4
func TestOneServerDown(t *testing.T) {
	tests := []struct {
		name    string
		breakIt func(r *rig)
		key     string
	}{
		{"401", func(r *rig) { r.plex.set(http.StatusUnauthorized, "") }, "plexAuth"},
		{"403", func(r *rig) { r.plex.set(http.StatusForbidden, "") }, "plexAuth"},
		{"500", func(r *rig) { r.plex.set(http.StatusInternalServerError, "") }, "plexDown"},
		{"broken JSON", func(r *rig) { r.emby.set(0, "{not json") }, "embyDown"},
		{"no secret at all", func(r *rig) { delete(r.secrets, "c-jellyfin") }, "jellyfinAuth"},
		{"no usable secret", func(r *rig) {
			s := r.secrets["c-emby"]
			s.Origin = "http://moved.example"
			r.secrets["c-emby"] = s
		}, "embyAuth"},
		{"key refused", func(r *rig) {
			r.secrets["c-jellyfin"] = integration.Secret{Integration: "jellyfin", Origin: r.secrets["c-jellyfin"].Origin, Value: "wrong", Rev: "r1"}
		}, "jellyfinAuth"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.breakIt(r)
			res := r.fetch(t, r.all(t, `,"limit":50`))
			if res.Error != nil {
				t.Fatalf("error %+v", res.Error)
			}
			got := rows(t, res.Value)
			warn := got[0]
			if warn.TitleKey != tt.key || warn.State != "warning" || warn.Progress != nil || warn.Subtitle != "" || warn.Title == "" {
				t.Fatalf("first row %+v", warn)
			}
			if len(got) < 2 {
				t.Fatalf("the other servers are missing: %+v", got)
			}
			for _, it := range got[1:] {
				if it.State == "warning" {
					t.Errorf("a second warning row %+v", it)
				}
			}
			if tt.name == "no usable secret" && len(r.emby.requests()) != 0 {
				t.Fatalf("%d requests sent to a server without a usable secret", len(r.emby.requests()))
			}
		})
	}
}

func TestWarningRowsDoNotCountAgainstTheLimit(t *testing.T) {
	r := newRig(t)
	r.plex.set(http.StatusInternalServerError, "")
	r.emby.set(http.StatusInternalServerError, "")
	res := r.fetch(t, r.all(t, `,"limit":2`))
	got := rows(t, res.Value)
	if len(got) != 4 || got[0].State != "warning" || got[1].State != "warning" || got[2].State == "warning" {
		t.Fatalf("rows %+v", got)
	}
}

func TestEveryServerDownIsAnError(t *testing.T) {
	r := newRig(t)
	r.jf.set(http.StatusInternalServerError, "")
	r.plex.set(http.StatusUnauthorized, "")
	r.emby.set(http.StatusBadGateway, "")
	res := r.fetch(t, r.all(t, ``))
	// The first server's error in field order: Jellyfin's 500 (not Plex's 401).
	if res.Error == nil || res.Error.Code != integration.CodeUpstreamStatus || res.Error.Status != 500 || res.Value != nil {
		t.Fatalf("result %+v", res)
	}
}

// headerAdder adds a server's credential to every request, as the host does.
type headerAdder struct{ name, value string }

func (h headerAdder) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(h.name, h.value)
	return http.DefaultTransport.RoundTrip(r)
}

func TestTimeoutIsAWarningRow(t *testing.T) {
	r := newRig(t)
	block := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-block }))
	t.Cleanup(hung.Close)
	t.Cleanup(func() { close(block) })
	card := r.all(t, ``)
	conn := card.Connections["plex"]
	conn.Options = json.RawMessage(`{"url":"` + hung.URL + `"}`)
	card.Connections["plex"] = conn
	env := integration.Env{Now: func() time.Time { return now }, ClientFor: func(key string) (*http.Client, error) {
		switch key {
		case "plex":
			return &http.Client{Timeout: 50 * time.Millisecond}, nil
		case "jellyfin":
			return &http.Client{Transport: headerAdder{"Authorization", jfHeader}}, nil
		}
		return &http.Client{Transport: headerAdder{"X-Emby-Token", embyKey}}, nil
	}}
	v, err := New().Fetch(t.Context(), card, env)
	if err != nil {
		t.Fatal(err)
	}
	got := rows(t, &v)
	down := 0
	for _, it := range got {
		if it.TitleKey == "plexDown" && it.State == "warning" {
			down++
		}
	}
	// One warning row first, then the 4 Jellyfin and 3 Emby streams.
	if down != 1 || len(got) != 8 || got[0].TitleKey != "plexDown" {
		t.Fatalf("rows %+v", got)
	}
}

func TestAPanickingSourceIsAWarningRow(t *testing.T) {
	r := newRig(t)
	for i := range servers {
		if servers[i].key == "emby" {
			old := servers[i].read
			t.Cleanup(func() { servers[i].read = old })
			servers[i].read = func(context.Context, *integration.Connection, integration.Env, bool) ([]nowplaying.Session, error) {
				panic("boom")
			}
		}
	}
	res := r.fetch(t, r.all(t, `,"limit":50`))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// One warning row first, then 4 Jellyfin and 3 Plex streams.
	if len(got) != 8 || got[0].TitleKey != "embyDown" || got[0].State != "warning" {
		t.Fatalf("rows %+v", got)
	}
}
