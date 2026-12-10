package dnssummary

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/adguard"
	"github.com/juanfranem/navidock/internal/integration/pihole"
	"github.com/juanfranem/navidock/internal/integration/technitium"
)

var now = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

const (
	phPassword = "pihole-app-password-1"
	agPassword = "adguard-password-2"
	tnToken    = "technitium-token-3"
)

// seen is one request a fake saw.
type seen struct{ method, path, sid, auth string }

// server is a fake DNS server answering from the fixtures of its package.
type server struct {
	id string

	mu     sync.Mutex
	reqs   []seen
	logins int
	status int    // when not 0, every data answer
	body   string // when set, replaces the fixture
	*httptest.Server
}

func fixture(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (s *server) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *server) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seen(nil), s.reqs...)
}

func (s *server) loginCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

func (s *server) answer(w http.ResponseWriter, fallback string) {
	s.mu.Lock()
	status, body := s.status, s.body
	s.mu.Unlock()
	if status != 0 {
		http.Error(w, "x", status)
		return
	}
	if body == "" {
		body = fallback
	}
	_, _ = w.Write([]byte(body))
}

func newPihole(t *testing.T) *server {
	t.Helper()
	summary := fixture(t, "../pihole/testdata/summary.json")
	s := &server{id: "pihole"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" && r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			var in map[string]string
			s.mu.Lock()
			s.logins++
			s.mu.Unlock()
			if json.Unmarshal(raw, &in) != nil || in["password"] != phPassword {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = fmt.Fprint(w, `{"session":{"valid":true,"sid":"ph-sid","validity":300}}`)
			return
		}
		if r.URL.Path == "/api/auth" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		sr := seen{r.Method, r.URL.Path, r.Header.Get("X-FTL-SID"), r.Header.Get("Authorization")}
		s.mu.Lock()
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if sr.sid != "ph-sid" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/stats/summary" {
			http.NotFound(w, r)
			return
		}
		s.answer(w, summary)
	}))
	t.Cleanup(s.Close)
	return s
}

func newAdGuard(t *testing.T) *server {
	t.Helper()
	stats := fixture(t, "../adguard/testdata/stats-hours.json")
	s := &server{id: "adguard"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sr := seen{r.Method, r.URL.Path, r.Header.Get("X-FTL-SID"), r.Header.Get("Authorization")}
		s.mu.Lock()
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if sr.auth != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+agPassword)) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/control/stats" {
			http.NotFound(w, r)
			return
		}
		s.answer(w, stats)
	}))
	t.Cleanup(s.Close)
	return s
}

func newTechnitium(t *testing.T) *server {
	t.Helper()
	stats := fixture(t, "../technitium/testdata/stats-lastday.json")
	s := &server{id: "technitium"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sr := seen{r.Method, r.URL.Path, r.Header.Get("X-FTL-SID"), r.Header.Get("Authorization")}
		s.mu.Lock()
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if r.URL.Path != "/api/dashboard/stats/get" {
			http.NotFound(w, r)
			return
		}
		if sr.auth != "Bearer "+tnToken {
			_, _ = w.Write([]byte(`{"status":"invalid-token"}`))
			return
		}
		s.answer(w, stats)
	}))
	t.Cleanup(s.Close)
	return s
}

type secretMap map[string]integration.Secret

func (s secretMap) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	ph, ag, tn *server
	fetcher    *integration.Fetcher
	secrets    secretMap
	reg        *integration.Registry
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

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{ph: newPihole(t), ag: newAdGuard(t), tn: newTechnitium(t)}
	reg, err := integration.NewRegistry(pihole.New(), adguard.New(), technitium.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	r.secrets = secretMap{}
	for _, c := range []struct {
		s  *server
		pw string
	}{{r.ph, phPassword}, {r.ag, agPassword}, {r.tn, tnToken}} {
		r.secrets["c-"+c.s.id] = integration.Secret{Integration: c.s.id, Origin: origin(t, c.s.URL), Value: c.pw, Rev: "r1"}
	}
	r.fetcher = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.secrets, Now: func() time.Time { return now }})
	return r
}

func (r *rig) conn(t *testing.T, s *server) integration.Connection {
	t.Helper()
	opts := fmt.Sprintf(`{"url":%q}`, s.URL)
	if s.id == "adguard" {
		opts = fmt.Sprintf(`{"url":%q,"username":"ana"}`, s.URL)
	}
	m, _, _ := r.reg.Integration(s.id)
	c, err := integration.ResolveConnection(m.Connection, "c-"+s.id, json.RawMessage(opts), false)
	if err != nil {
		t.Fatal(err)
	}
	c.Integration, c.SecretRev = s.id, "r1"
	return c
}

func (r *rig) card(t *testing.T, options string, chosen ...*server) integration.Card {
	t.Helper()
	conns := map[string]integration.Connection{}
	for _, s := range chosen {
		conns[s.id] = r.conn(t, s)
	}
	return integration.Card{Type: "dns.summary", Options: json.RawMessage(options), Connections: conns}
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

type row struct{ Title, TitleKey, Source, Level, URL string }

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

const both = `{"pihole":"c-pihole","adguard":"c-adguard"}`

func (r *rig) both(t *testing.T) integration.Card { return r.card(t, both, r.ph, r.ag) }

// AC2
func TestManifest(t *testing.T) {
	m := New().Manifest()
	if err := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); err != nil {
		t.Fatal(err)
	}
	if m.ID != "dns" || m.Category != integration.CategoryNetwork || m.Connection != nil || m.Private || len(m.Cards) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	c := m.Cards[0]
	if c.Type != "dns.summary" || c.View != "list" || !c.Stat || c.TTL != time.Minute || c.W != 2 || c.H != 2 {
		t.Fatalf("card %+v", c)
	}
	var keys []string
	for _, f := range c.Fields {
		keys = append(keys, f.Key)
		if f.Type != integration.FieldConnection || f.Integration != f.Key || f.Required {
			t.Errorf("field %+v", f)
		}
	}
	if strings.Join(keys, ",") != "pihole,adguard,technitium" {
		t.Fatalf("fields %v", keys)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"summary", "clientHelp", "pihole", "adguard", "total", "piholeDown", "piholeAuth", "adguardDown", "adguardAuth", "technitium", "technitiumDown", "technitiumAuth"} {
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
		{`{}`, []integration.Problem{{Path: "options.pihole", Code: "required"}, {Path: "options.adguard", Code: "required"}, {Path: "options.technitium", Code: "required"}}},
		{`{"pihole":" ","adguard":""}`, []integration.Problem{{Path: "options.pihole", Code: "required"}, {Path: "options.adguard", Code: "required"}, {Path: "options.technitium", Code: "required"}}},
		{`{"adguard":"c1"}`, nil},
		{`{"pihole":"c1","adguard":"c2"}`, nil},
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
func TestMergesBothServers(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.both(t))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// Pi-hole 18342 / 4021, AdGuard 12345 / 2469: 30687 queries, 6490 blocked, 21.1 %.
	want := []row{
		{Title: "Total", TitleKey: "total", Source: "30687 · 6490 · 21.1 %"},
		{Title: "Pi-hole", Source: "18342 · 4021 · 21.9 %", URL: r.ph.URL + "/admin/"},
		{Title: "AdGuard Home", Source: "12345 · 2469 · 20.0 %", URL: r.ag.URL + "/#"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("rows %+v\nwant %+v", got, want)
	}
	if s := res.Value.Stat; s == nil || s.Value != "21.1" || s.Unit != "%" || s.Label != "" {
		t.Fatalf("stat %+v", s)
	}
	checked, err := integration.CheckValueWith("list", true, *res.Value, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatal(err)
	}
	if string(checked.Data) != string(res.Value.Data) || fmt.Sprint(*checked.Stat) != fmt.Sprint(*res.Value.Stat) {
		t.Fatalf("CheckValue changed the value: %s vs %s", checked.Data, res.Value.Data)
	}
}

func TestEachServerSeesOnlyItsOwnCredential(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.both(t))
	for _, it := range rows(t, res.Value) {
		if it.Level == "warning" {
			t.Fatalf("warning row %+v: a server got the wrong credential", it)
		}
	}
	for _, q := range r.ph.requests() {
		if q.sid != "ph-sid" || q.auth != "" || q.method != http.MethodGet {
			t.Errorf("Pi-hole request %+v", q)
		}
	}
	if len(r.ph.requests()) != 1 || r.ph.loginCount() != 1 {
		t.Errorf("Pi-hole got %d requests and %d sign-ins", len(r.ph.requests()), r.ph.loginCount())
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ana:"+agPassword))
	if len(r.ag.requests()) != 1 {
		t.Fatalf("AdGuard requests %+v", r.ag.requests())
	}
	if q := r.ag.requests()[0]; q.auth != basic || q.sid != "" || q.method != http.MethodGet {
		t.Errorf("AdGuard request %+v", q)
	}
}

func TestNothingGoesToAServerThatIsNotChosen(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"adguard":"c-adguard"}`, r.ag))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if len(r.ph.requests())+r.ph.loginCount() != 0 {
		t.Fatal("a request went to a server that was not chosen")
	}
	// One server: its row only, no total.
	got := rows(t, res.Value)
	if len(got) != 1 || got[0].Title != "AdGuard Home" {
		t.Fatalf("rows %+v", got)
	}
	if s := res.Value.Stat; s == nil || s.Value != "20.0" {
		t.Fatalf("stat %+v", s)
	}
}

func TestNoStatWithoutQueries(t *testing.T) {
	r := newRig(t)
	r.ag.set(0, `{"num_dns_queries":0,"num_blocked_filtering":0}`)
	res := r.fetch(t, r.card(t, `{"adguard":"c-adguard"}`, r.ag))
	if res.Error != nil || res.Value.Stat != nil {
		t.Fatalf("result %+v", res)
	}
}

// AC4
func TestOneServerDown(t *testing.T) {
	tests := []struct {
		name    string
		breakIt func(r *rig)
		key     string
	}{
		{"401", func(r *rig) { r.ag.set(http.StatusUnauthorized, "") }, "adguardAuth"},
		{"403", func(r *rig) { r.ag.set(http.StatusForbidden, "") }, "adguardAuth"},
		{"500", func(r *rig) { r.ag.set(http.StatusInternalServerError, "") }, "adguardDown"},
		{"broken JSON", func(r *rig) { r.ag.set(0, "{not json") }, "adguardDown"},
		{"no secret at all", func(r *rig) { delete(r.secrets, "c-adguard") }, "adguardAuth"},
		{"no usable secret", func(r *rig) {
			s := r.secrets["c-adguard"]
			s.Origin = "http://moved.example"
			r.secrets["c-adguard"] = s
		}, "adguardAuth"},
		{"Pi-hole refuses the sign-in", func(r *rig) {
			r.secrets["c-pihole"] = integration.Secret{Integration: "pihole", Origin: r.secrets["c-pihole"].Origin, Value: "wrong", Rev: "r1"}
		}, "piholeAuth"},
		{"Pi-hole 500", func(r *rig) { r.ph.set(http.StatusInternalServerError, "") }, "piholeDown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.breakIt(r)
			res := r.fetch(t, r.both(t))
			if res.Error != nil {
				t.Fatalf("error %+v", res.Error)
			}
			got := rows(t, res.Value)
			if len(got) != 2 {
				t.Fatalf("rows %+v", got)
			}
			warn := got[0]
			if warn.TitleKey != tt.key || warn.Level != "warning" || warn.Source != "" || warn.Title == "" {
				t.Fatalf("first row %+v", warn)
			}
			if got[1].Level != "" || got[1].Source == "" {
				t.Errorf("the other server's row %+v", got[1])
			}
			// The stat is the one server's share.
			if s := res.Value.Stat; s == nil || (s.Value != "20.0" && s.Value != "21.9") {
				t.Errorf("stat %+v", s)
			}
			if tt.name == "no usable secret" && len(r.ag.requests()) != 0 {
				t.Fatalf("%d requests sent to a server without a usable secret", len(r.ag.requests()))
			}
		})
	}
}

func TestEveryChosenServerFailing(t *testing.T) {
	r := newRig(t)
	r.ph.set(http.StatusInternalServerError, "")
	r.ag.set(http.StatusUnauthorized, "")
	res := r.fetch(t, r.both(t))
	// The first server's error in field order: Pi-hole's 500.
	if res.Error == nil || res.Error.Code != integration.CodeUpstreamStatus || res.Error.Status != 500 || res.Value != nil {
		t.Fatalf("result %+v", res)
	}
}

func TestTheFailedServersTextIsNeverTheUpstreams(t *testing.T) {
	r := newRig(t)
	r.ag.set(0, `{"message": "secret internal path /srv/x"}`)
	res := r.fetch(t, r.both(t))
	raw, _ := json.Marshal(res.Value)
	if strings.Contains(string(raw), "secret internal") || strings.Contains(string(raw), "/srv/x") {
		t.Fatalf("value %s", raw)
	}
	if rows(t, res.Value)[0].TitleKey != "adguardDown" {
		t.Fatalf("rows %+v", rows(t, res.Value))
	}
}

func TestTimeoutIsAWarningRow(t *testing.T) {
	r := newRig(t)
	block := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-block }))
	t.Cleanup(hung.Close)
	t.Cleanup(func() { close(block) })
	card := r.both(t)
	conn := card.Connections["adguard"]
	conn.Options = json.RawMessage(`{"url":"` + hung.URL + `"}`)
	card.Connections["adguard"] = conn
	env := integration.Env{Now: func() time.Time { return now }, ClientFor: func(key string) (*http.Client, error) {
		if key == "adguard" {
			return &http.Client{Timeout: 50 * time.Millisecond}, nil
		}
		return &http.Client{Transport: signedIn{}}, nil
	}}
	v, err := New().Fetch(t.Context(), card, env)
	if err != nil {
		t.Fatal(err)
	}
	got := rows(t, &v)
	if len(got) != 2 || got[0].TitleKey != "adguardDown" || got[0].Level != "warning" || got[1].Title != "Pi-hole" {
		t.Fatalf("rows %+v", got)
	}
}

// signedIn adds Pi-hole's session id to every request, as the host does.
type signedIn struct{}

func (signedIn) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-FTL-SID", "ph-sid")
	return http.DefaultTransport.RoundTrip(r)
}

func TestBadOptionsAreNotConfigured(t *testing.T) {
	r := newRig(t)
	ok := func(string) (*http.Client, error) { return http.DefaultClient, nil }
	tests := []struct {
		name string
		card integration.Card
		env  integration.Env
	}{
		{"no connection from the host", r.card(t, `{"adguard":"c-adguard"}`), integration.Env{ClientFor: ok}},
		{"no server chosen", r.card(t, `{}`), integration.Env{ClientFor: ok}},
		{"no per-connection clients", r.card(t, `{"adguard":"c-adguard"}`, r.ag), integration.Env{}},
		{"unknown card", integration.Card{Type: "dns.other", Options: json.RawMessage(`{"adguard":"c"}`)}, integration.Env{ClientFor: ok}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New().Fetch(t.Context(), tt.card, tt.env)
			var e *integration.Error
			if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
				t.Fatalf("error %v", err)
			}
		})
	}
}

// AC6
func TestTheCacheKeyFollowsTheConnectionsOptionsAndSecret(t *testing.T) {
	r := newRig(t)
	base := r.both(t)
	key := func(c integration.Card) string { return integration.Key(c, "1.0.0") }
	if key(base) != key(r.both(t)) {
		t.Fatal("identical cards have different keys")
	}
	changed := map[string]func(c *integration.Card){
		"options": func(c *integration.Card) { c.Options = json.RawMessage(`{"pihole":"c-pihole"}`) },
		"connection": func(c *integration.Card) {
			x := c.Connections["adguard"]
			x.ID = "other"
			c.Connections["adguard"] = x
		},
		"secret revision": func(c *integration.Card) {
			x := c.Connections["pihole"]
			x.SecretRev = "r2"
			c.Connections["pihole"] = x
		},
	}
	for name, f := range changed {
		c := r.both(t)
		f(&c)
		if key(c) == key(base) {
			t.Errorf("%s does not change the key", name)
		}
	}
}

func TestOneSignInIsSharedWithTheSingleCard(t *testing.T) {
	r := newRig(t)
	conn := r.conn(t, r.ph)
	merged := r.card(t, `{"pihole":"c-pihole"}`, r.ph)
	single := integration.Card{Type: "pihole.summary", Options: json.RawMessage(`{"connection":"c-pihole"}`), Connection: &conn}
	if res := r.fetch(t, merged); res.Error != nil {
		t.Fatalf("merged %+v", res.Error)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if res, ok := r.fetcher.Refresh(r.reg, single).Wait(ctx); !ok || res.Error != nil {
		t.Fatalf("single %+v", res)
	}
	if n := r.ph.loginCount(); n != 1 {
		t.Fatalf("%d sign-ins, want 1", n)
	}
}

func TestARefusedPasswordCountsOnceForTwoCards(t *testing.T) {
	r := newRig(t)
	r.secrets["c-pihole"] = integration.Secret{Integration: "pihole", Origin: r.secrets["c-pihole"].Origin, Value: "wrong", Rev: "r1"}
	conn := r.conn(t, r.ph)
	merged := r.card(t, `{"pihole":"c-pihole"}`, r.ph)
	single := integration.Card{Type: "pihole.summary", Options: json.RawMessage(`{"connection":"c-pihole"}`), Connection: &conn}
	r.fetch(t, merged)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if res, ok := r.fetcher.Refresh(r.reg, single).Wait(ctx); !ok || res.Error == nil {
		t.Fatalf("single %+v", res)
	}
	if n := r.ph.loginCount(); n != 1 {
		t.Fatalf("%d sign-in attempts with a refused password, want 1", n)
	}
}

// AC6: Technitium is the third source.
func TestTechnitiumRow(t *testing.T) {
	r := newRig(t)
	card := r.card(t, `{"technitium":"c-technitium","adguard":"c-adguard"}`, r.tn, r.ag)
	res := r.fetch(t, card)
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// AdGuard 12345 / 2469 and Technitium 12345 / 2469: 24690 queries, 4938 blocked.
	want := []row{
		{Title: "Total", TitleKey: "total", Source: "24690 · 4938 · 20.0 %"},
		{Title: "AdGuard Home", Source: "12345 · 2469 · 20.0 %", URL: r.ag.URL + "/#"},
		{Title: "Technitium DNS", Source: "12345 · 2469 · 20.0 %", URL: r.tn.URL + "/"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("rows %+v\nwant %+v", got, want)
	}
	if reqs := r.tn.requests(); len(reqs) != 1 || reqs[0].auth != "Bearer "+tnToken {
		t.Errorf("requests %+v", reqs)
	}
	if _, err := integration.CheckValueWith("list", true, *res.Value, New().Manifest().I18n["en"]); err != nil {
		t.Fatal(err)
	}
}

func TestTechnitiumFailureIsAWarning(t *testing.T) {
	r := newRig(t)
	r.secrets["c-technitium"] = integration.Secret{Integration: "technitium", Origin: r.secrets["c-technitium"].Origin, Value: "wrong", Rev: "r1"}
	res := r.fetch(t, r.card(t, `{"technitium":"c-technitium","adguard":"c-adguard"}`, r.tn, r.ag))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	if len(got) == 0 || got[0].TitleKey != "technitiumAuth" || got[0].Level != "warning" || got[0].Title != "Technitium DNS: check the API token" {
		t.Fatalf("rows %+v", got)
	}
}

func TestTechnitiumLabel(t *testing.T) {
	m := New().Manifest()
	if m.I18n["en"]["summary"] != "DNS (Pi-hole, AdGuard Home, Technitium)" || m.I18n["es"]["summary"] != "DNS (Pi-hole, AdGuard Home, Technitium)" {
		t.Errorf("summary %q", m.I18n["en"]["summary"])
	}
	if m.I18n["es"]["technitiumAuth"] != "Technitium DNS: revisa el token de API" {
		t.Errorf("es auth %q", m.I18n["es"]["technitiumAuth"])
	}
}
