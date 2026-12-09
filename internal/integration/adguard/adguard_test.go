package adguard

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const password = "s3cret-Pa55-0123456789"

var wantBasic = "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:"+password))

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// rec is one request the fake saw.
type rec struct{ method, path, auth, accept string }

// fake is an AdGuard Home serving the fixtures, behind HTTP Basic when
// needAuth is set.
type fake struct {
	mu       sync.Mutex
	prefix   string
	needAuth bool
	reqs     []rec
	body     map[string]string // "status" and "stats": a fixture file or raw JSON
	status   int               // every answer, when set
	raw      string            // overrides the body of every answer, when set
	posts    []post            // writes to /control/protection
}

// post is one write the fake received.
type post struct{ path, body, contentType, auth string }

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept")})
	if r.Method == http.MethodPost && r.URL.Path == f.prefix+"/control/protection" {
		raw, _ := io.ReadAll(r.Body)
		if f.needAuth && r.Header.Get("Authorization") != wantBasic {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		f.posts = append(f.posts, post{path: r.URL.Path, body: string(raw), contentType: r.Header.Get("Content-Type"), auth: r.Header.Get("Authorization")})
		if f.status != 0 {
			http.Error(w, "x", f.status)
			return
		}
		_, _ = w.Write([]byte("OK"))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, f.prefix+"/control/")
	body, ok := f.body[name]
	if !strings.HasPrefix(r.URL.Path, f.prefix+"/control/") || !ok || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if f.needAuth && r.Header.Get("Authorization") != wantBasic {
		w.Header().Set("WWW-Authenticate", `Basic realm="AdGuard Home"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		http.Error(w, "x", f.status)
		return
	}
	if f.raw != "" {
		body = f.raw
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func (f *fake) requests() []rec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]rec(nil), f.reqs...)
}

func (f *fake) set(name, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.body[name] = body
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
	now  time.Time
}

func newRig(t *testing.T) *rig { return newRigAt(t, "") }

func newRigAt(t *testing.T, prefix string) *rig {
	t.Helper()
	f := &fake{needAuth: true, prefix: prefix, body: map[string]string{
		"status": read(t, "status.json"), "stats": read(t, "stats-hours.json"),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("adguard")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"admin"}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 9, 15, 42, 7, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "adguard", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

// fetch asks for a card now, skipping the cache.
func (r *rig) fetch(typ, options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &conn}
	res, ok := r.fr.Refresh(r.reg, card).Wait(r.t.Context())
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

// data fetches a card, checks its value as the host does and returns it.
func (r *rig) data(typ, options string) integration.Value {
	r.t.Helper()
	res := r.fetch(typ, options)
	if res.Error != nil || res.Value == nil {
		r.t.Fatalf("%s: result %+v", typ, res.Error)
	}
	spec, _, _ := r.reg.Lookup(typ)
	m, _, _ := r.reg.Integration("adguard")
	if _, err := integration.CheckValueWith(spec.View, spec.Stat, *res.Value, m.I18n["en"]); err != nil {
		r.t.Fatalf("%s: CheckValueWith: %v", typ, err)
	}
	return *res.Value
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

const conf = `{"connection":"c1"}`

// AC1
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("adguard")
	if m.ID != "adguard" || m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || !c.Testable {
		t.Fatalf("connection = %+v", c)
	}
	if s := c.Secret; s == nil || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional {
		t.Errorf("secret = %+v", s)
	}
	keys := map[string]bool{}
	for _, f := range c.Fields {
		keys[f.Key] = true
	}
	if !keys["url"] || !keys["username"] || len(keys) != 2 {
		t.Errorf("fields = %v", keys)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	want := map[string]struct {
		view string
		stat bool
		ttl  time.Duration
		w, h int
	}{
		"adguard.summary":  {"counts", true, time.Minute, 2, 2},
		"adguard.blocked":  {"gauge", false, time.Minute, 1, 2},
		"adguard.activity": {"chart", false, 5 * time.Minute, 2, 2},
	}
	for typ, w := range want {
		spec, _, ok := reg.Lookup(typ)
		if !ok || spec.View != w.view || spec.Stat != w.stat || spec.TTL != w.ttl || spec.W != w.w || spec.H != w.h {
			t.Errorf("%s: spec %+v", typ, spec)
		}
	}
	spec, _, _ := reg.Lookup("adguard.activity")
	for opts, valid := range map[string]bool{
		`{"connection":"c1"}`:                    true,
		`{"connection":"c1","series":"total"}`:   true,
		`{"connection":"c1","series":"blocked"}`: true,
		`{"connection":"c1","series":"both"}`:    true,
		`{"connection":"c1","series":"other"}`:   false,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	if len(m.I18n["en"]) < 20 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts: en %d, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k, v := range m.I18n["en"] {
		if m.I18n["es"][k] == "" || v == "" {
			t.Errorf("text %s missing in es", k)
		}
	}
}

var authCode = regexp.MustCompile(`SetBasicAuth|BasicAuth\(|"Authorization"|\.User\b`)

// AC2: the header is the host's: the package never builds one.
func TestPackageNeverBuildsTheHeader(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if code, _, _ := strings.Cut(line, "//"); authCode.MatchString(code) && !strings.Contains(code, "u.User = nil") {
				t.Errorf("%s:%d builds or reads credentials: %s", f, i+1, line)
			}
		}
	}
}

// AC2: Basic goes to the bound origin only, built by the host; every request
// is a GET; the secret is in no value.
func TestBasicFromTheHost(t *testing.T) {
	for _, prefix := range []string{"", "/adguard"} {
		r := newRigAt(t, prefix)
		v := r.data("adguard.summary", conf)
		reqs := r.f.requests()
		if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != prefix+"/control/stats" ||
			reqs[0].auth != wantBasic || reqs[0].accept != "application/json" {
			t.Errorf("%q: requests %+v", prefix, reqs)
		}
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), password) || strings.Contains(string(b), base64.StdEncoding.EncodeToString([]byte("admin:"+password))) {
			t.Error("the password reached the value")
		}
	}
}

func TestBasicNotSentToAnotherHost(t *testing.T) {
	r := newRig(t)
	var mu sync.Mutex
	var foreign []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		foreign = append(foreign, req.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(read(t, "stats-hours.json")))
	}))
	defer other.Close()
	// A reverse proxy in front of AdGuard Home that sends the client elsewhere.
	r.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, other.URL+req.URL.Path, http.StatusFound)
	})
	res := r.fetch("adguard.summary", conf)
	if res.Error != nil {
		t.Fatalf("result %+v", res.Error)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0] != "" {
		t.Errorf("the other server saw Authorization %q, want one request without it", foreign)
	}
}

func TestNoSecretNoHeader(t *testing.T) {
	t.Run("a server without users needs none", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		r.data("adguard.summary", conf)
		if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].auth != "" {
			t.Errorf("requests %+v, want one without a header", reqs)
		}
	})
	t.Run("a server that asks for a password", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		res := r.fetch("adguard.summary", conf)
		if code(res) != integration.CodeUpstreamUnauthorized || r.f.requests()[0].auth != "" {
			t.Errorf("result %+v, requests %+v", res.Error, r.f.requests())
		}
	})
	t.Run("a secret of another origin is not used", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "adguard", Origin: "http://127.0.0.1:1", Value: password, Rev: "r1"}
		r.fetch("adguard.summary", conf)
		for _, q := range r.f.requests() {
			if q.auth != "" {
				t.Errorf("a header went out: %q", q.auth)
			}
		}
	})
}

// AC3: a refusal closes the gate; the Test opens it again.
func TestRefusedPasswordFollowsTheGate(t *testing.T) {
	r := newRig(t)
	r.src["c1"] = integration.Secret{Integration: "adguard", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
	if res := r.fetch("adguard.summary", conf); code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 401 {
		t.Fatalf("result %+v", res.Error)
	}
	if n := len(r.f.requests()); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
	r.now = r.now.Add(4 * time.Minute)
	for _, typ := range []string{"adguard.summary", "adguard.blocked", "adguard.activity"} {
		if res := r.fetch(typ, conf); code(res) != integration.CodeUpstreamUnauthorized {
			t.Fatalf("%s: code %q", typ, code(res))
		}
	}
	if n := len(r.f.requests()); n != 1 {
		t.Fatalf("%d requests after the refusal, want 1 in all", n)
	}
	// Fixing the password and pressing Test sends again.
	good := r.src["c1"]
	good.Value, good.Rev = password, ""
	if info := r.fr.TestConnection(r.t.Context(), New(), r.conn, New().Manifest().Connection.Secret, &good); info != nil {
		t.Fatalf("test: %+v", info)
	}
}

// AC4
func TestSummary(t *testing.T) {
	r := newRig(t)
	v := r.data("adguard.summary", conf)
	dash, logs := r.srv.URL+"/#", r.srv.URL+"/#logs"
	want := fmt.Sprintf(`{"items":[{"labelKey":"queries","value":12345,"url":%q},{"labelKey":"blocked","value":2469,"url":%q},`+
		`{"labelKey":"safeBrowsing","value":12,"url":%[1]q},{"labelKey":"parental","value":5,"url":%[1]q},`+
		`{"labelKey":"safeSearch","value":34,"url":%[1]q},{"labelKey":"avgMs","value":12,"url":%[1]q}]}`, dash, logs)
	if string(v.Data) != want {
		t.Errorf("data = %s\nwant   %s", v.Data, want)
	}
	if v.Stat == nil || *v.Stat != (integration.Stat{Value: "20.0", Unit: "%"}) {
		t.Errorf("stat = %+v", v.Stat)
	}
	for _, private := range []string{"192.168.1.20", "ads.example.net", "example.com"} {
		if strings.Contains(string(v.Data), private) {
			t.Errorf("%s reached the value", private)
		}
	}

	t.Run("a sub-path is kept in the links", func(t *testing.T) {
		r := newRigAt(t, "/adguard")
		v := r.data("adguard.summary", conf)
		if !strings.Contains(string(v.Data), `"url":"`+r.srv.URL+`/adguard/#logs"`) {
			t.Errorf("data = %s", v.Data)
		}
	})
	t.Run("missing and negative numbers are left out", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", read(t, "stats-partial.json"))
		v := r.data("adguard.summary", conf)
		if want := fmt.Sprintf(`{"items":[{"labelKey":"queries","value":500,"url":%q}]}`, r.srv.URL+"/#"); string(v.Data) != want {
			t.Errorf("data = %s", v.Data)
		}
		if v.Stat != nil {
			t.Errorf("stat = %+v, want none without blocked", v.Stat)
		}
	})
	t.Run("no queries, no stat", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", `{"num_dns_queries":0,"num_blocked_filtering":0}`)
		v := r.data("adguard.summary", conf)
		if v.Stat != nil || !strings.Contains(string(v.Data), `"labelKey":"queries","value":0`) {
			t.Errorf("value = %s %+v", v.Data, v.Stat)
		}
	})
	t.Run("the share has one decimal", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", `{"num_dns_queries":3,"num_blocked_filtering":1}`)
		if v := r.data("adguard.summary", conf); v.Stat == nil || v.Stat.Value != "33.3" {
			t.Errorf("stat = %+v", v.Stat)
		}
	})
	t.Run("nothing usable is invalid_response", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", `{"num_dns_queries":-1}`)
		if c := code(r.fetch("adguard.summary", conf)); c != integration.CodeInvalidResponse {
			t.Errorf("code %q", c)
		}
	})
}

// AC5
func TestBlocked(t *testing.T) {
	pct := func(p int, v, key, level string) string {
		l := ""
		if level != "" {
			l = `,"level":"` + level + `"`
		}
		return fmt.Sprintf(`{"items":[{"labelKey":%q,"percent":%d,"value":%s,"unit":"%%"%s}]}`, key, p, v, l)
	}
	tests := []struct{ name, status, stats, want string }{
		{"enabled", "status.json", "stats-hours.json", pct(20, "20", "blocked", "")},
		{"disabled", "status-disabled.json", "stats-hours.json", pct(20, "20", "blockedOff", "warning")},
		{"paused", "status-paused.json", "stats-hours.json", pct(20, "20", "blockedOff", "warning")},
		{"not running", "status-not-running.json", "stats-hours.json", pct(20, "20", "notRunning", "error")},
		{"one decimal and a rounded ring", "status.json", `{"num_dns_queries":3,"num_blocked_filtering":1}`, pct(33, "33.3", "blocked", "")},
		{"no queries", "status.json", `{"num_dns_queries":0,"num_blocked_filtering":0}`, pct(0, "0", "blocked", "")},
		{"more blocked than queries is clamped", "status.json", `{"num_dns_queries":2,"num_blocked_filtering":3}`, pct(100, "150", "blocked", "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.set("status", read(t, tt.status))
			if strings.HasSuffix(tt.stats, ".json") {
				r.f.set("stats", read(t, tt.stats))
			} else {
				r.f.set("stats", tt.stats)
			}
			v := r.data("adguard.blocked", conf)
			if string(v.Data) != tt.want {
				t.Errorf("data = %s\nwant   %s", v.Data, tt.want)
			}
			paths := map[string]int{}
			for _, q := range r.f.requests() {
				paths[q.path]++
				if q.method != http.MethodGet || q.auth != wantBasic {
					t.Errorf("request %+v", q)
				}
			}
			if len(paths) != 2 || paths["/control/status"] != 1 || paths["/control/stats"] != 1 {
				t.Errorf("paths %v", paths)
			}
		})
	}
	for name, body := range map[string]string{
		"no blocked number": `{"num_dns_queries":5}`,
		"negative queries":  `{"num_dns_queries":-5,"num_blocked_filtering":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.set("stats", body)
			if c := code(r.fetch("adguard.blocked", conf)); c != integration.CodeInvalidResponse {
				t.Errorf("code %q", c)
			}
		})
	}
	t.Run("a status without protection_enabled is invalid_response", func(t *testing.T) {
		r := newRig(t)
		r.f.set("status", `{"version":"v0.107.52"}`)
		if c := code(r.fetch("adguard.blocked", conf)); c != integration.CodeInvalidResponse {
			t.Errorf("code %q", c)
		}
	})
	t.Run("either request failing fails the card", func(t *testing.T) {
		for _, bad := range []string{"status", "stats"} {
			r := newRig(t)
			r.f.set(bad, "<html>")
			if c := code(r.fetch("adguard.blocked", conf)); c != integration.CodeInvalidResponse {
				t.Errorf("%s: code %q", bad, c)
			}
		}
	})
}

type chart struct {
	Series []struct {
		LabelKey string
		Min, Max *float64
		Points   []struct {
			T string
			V *float64
		}
	}
}

func (r *rig) chart(options string) chart {
	r.t.Helper()
	var c chart
	if err := json.Unmarshal(r.data("adguard.activity", options).Data, &c); err != nil {
		r.t.Fatal(err)
	}
	return c
}

// AC6
func TestActivity(t *testing.T) {
	t.Run("hours end at the current hour, oldest first", func(t *testing.T) {
		r := newRig(t)
		c := r.chart(conf)
		if len(c.Series) != 2 || c.Series[0].LabelKey != "queries" || c.Series[1].LabelKey != "blocked" {
			t.Fatalf("series %+v", c.Series)
		}
		for _, s := range c.Series {
			if s.Min == nil || *s.Min != 0 || s.Max == nil || *s.Max <= 0 || len(s.Points) != 24 {
				t.Fatalf("%s: min %v, %d points", s.LabelKey, s.Min, len(s.Points))
			}
			if s.Points[23].T != "2026-12-09T15:00:00Z" || s.Points[0].T != "2026-12-08T16:00:00Z" || s.Points[22].T != "2026-12-09T14:00:00Z" {
				t.Errorf("%s: times %s .. %s", s.LabelKey, s.Points[0].T, s.Points[23].T)
			}
		}
		if *c.Series[0].Points[0].V != 100 || *c.Series[0].Points[23].V != 200 || *c.Series[1].Points[18].V != 80 {
			t.Errorf("values %v %v", *c.Series[0].Points[0].V, *c.Series[0].Points[23].V)
		}
	})
	t.Run("days end at 00:00 UTC of today", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", read(t, "stats-days.json"))
		s := r.chart(`{"connection":"c1","series":"total"}`).Series
		if len(s) != 1 || s[0].LabelKey != "queries" || len(s[0].Points) != 30 {
			t.Fatalf("series %+v", s)
		}
		if s[0].Points[29].T != "2026-12-09T00:00:00Z" || s[0].Points[28].T != "2026-12-08T00:00:00Z" || s[0].Points[0].T != "2026-11-10T00:00:00Z" {
			t.Errorf("times %s .. %s", s[0].Points[0].T, s[0].Points[29].T)
		}
	})
	t.Run("one series only", func(t *testing.T) {
		r := newRig(t)
		if s := r.chart(`{"connection":"c1","series":"blocked"}`).Series; len(s) != 1 || s[0].LabelKey != "blocked" {
			t.Errorf("series %+v", s)
		}
	})
	t.Run("unequal arrays are aligned on their last entry", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", read(t, "stats-uneven.json"))
		c := r.chart(conf)
		total, blocked := c.Series[0].Points, c.Series[1].Points
		if len(total) != 4 || len(blocked) != 2 {
			t.Fatalf("%d and %d points", len(total), len(blocked))
		}
		if total[3].T != "2026-12-09T15:00:00Z" || blocked[1].T != total[3].T || blocked[0].T != total[2].T || total[0].T != "2026-12-09T12:00:00Z" {
			t.Errorf("times %v / %v", total, blocked)
		}
	})
	t.Run("the newest 150 are kept", func(t *testing.T) {
		r := newRig(t)
		vals := make([]string, 200)
		for i := range vals {
			vals[i] = fmt.Sprint(i)
		}
		arr := "[" + strings.Join(vals, ",") + "]"
		r.f.set("stats", `{"time_units":"hours","num_dns_queries":1,"dns_queries":`+arr+`,"blocked_filtering":`+arr+`}`)
		p := r.chart(conf).Series[0].Points
		if len(p) != 150 || *p[0].V != 50 || *p[149].V != 199 || p[149].T != "2026-12-09T15:00:00Z" {
			t.Errorf("%d points, first %v last %v at %s", len(p), *p[0].V, *p[149].V, p[149].T)
		}
	})
	t.Run("a negative or null entry is a hole", func(t *testing.T) {
		r := newRig(t)
		r.f.set("stats", `{"time_units":"hours","num_dns_queries":1,"dns_queries":[1,null,-3,4],"blocked_filtering":[]}`)
		p := r.chart(conf).Series[0].Points
		if p[0].V == nil || p[1].V != nil || p[2].V != nil || p[3].V == nil {
			t.Errorf("points %+v", p)
		}
	})
	t.Run("the clock moves the end", func(t *testing.T) {
		r := newRig(t)
		r.now = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		p := r.chart(conf).Series[0].Points
		if p[23].T != "2026-12-10T00:00:00Z" {
			t.Errorf("last %s", p[23].T)
		}
	})
	t.Run("no arrays or unknown units are invalid_response", func(t *testing.T) {
		for _, body := range []string{
			`{"time_units":"hours","num_dns_queries":1}`,
			`{"time_units":"weeks","num_dns_queries":1,"dns_queries":[1],"blocked_filtering":[1]}`,
			`{"num_dns_queries":1,"dns_queries":[1],"blocked_filtering":[1]}`,
		} {
			r := newRig(t)
			r.f.set("stats", body)
			if c := code(r.fetch("adguard.activity", conf)); c != integration.CodeInvalidResponse {
				t.Errorf("%s: code %q", body, c)
			}
		}
	})
}

// AC7
func TestErrors(t *testing.T) {
	cards := []string{"adguard.summary", "adguard.blocked", "adguard.activity"}
	for _, typ := range cards {
		for status, want := range map[int]string{
			403: integration.CodeUpstreamUnauthorized, 404: integration.CodeUpstreamStatus,
			500: integration.CodeUpstreamStatus, 503: integration.CodeUpstreamStatus,
		} {
			t.Run(fmt.Sprintf("%s %d", typ, status), func(t *testing.T) {
				r := newRig(t)
				r.f.status = status
				if c := code(r.fetch(typ, conf)); c != want {
					t.Errorf("code %q, want %q", c, want)
				}
			})
		}
		t.Run(typ+" 401", func(t *testing.T) {
			r := newRig(t)
			delete(r.src, "c1")
			if res := r.fetch(typ, conf); code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 401 {
				t.Errorf("result %+v", res.Error)
			}
		})
		for name, body := range map[string]string{
			"not JSON": "<html>login</html>", "an array": `[]`, "empty": ``,
			"no num_dns_queries": `{"num_blocked_filtering":1,"time_units":"hours","dns_queries":[],"blocked_filtering":[]}`,
			"over 1 MiB":         `{"num_dns_queries":1` + strings.Repeat(" ", maxBodyBytes) + `}`,
		} {
			t.Run(typ+" "+name, func(t *testing.T) {
				r := newRig(t)
				r.f.raw = body
				if body == "" {
					r.f.raw, r.f.body["stats"], r.f.body["status"] = "", "", ""
				}
				if c := code(r.fetch(typ, conf)); c != integration.CodeInvalidResponse {
					t.Errorf("code %q", c)
				}
			})
		}
	}
	t.Run("every request is a GET", func(t *testing.T) {
		r := newRig(t)
		for _, typ := range cards {
			r.data(typ, conf)
		}
		for _, q := range r.f.requests() {
			if q.method != http.MethodGet {
				t.Errorf("request %+v", q)
			}
		}
	})
	t.Run("not configured", func(t *testing.T) {
		r := newRig(t)
		res, ok := r.fr.Refresh(r.reg, integration.Card{Type: "adguard.summary", Options: json.RawMessage(conf)}).Wait(r.t.Context())
		if !ok || res.Error == nil {
			t.Fatalf("result %+v", res)
		}
		if n := len(r.f.requests()); n != 0 {
			t.Errorf("%d requests", n)
		}
	})
}

// A password in the address is dropped, so Go's client never builds a header.
func TestUserInfoInTheAddressIsDropped(t *testing.T) {
	c := integration.Connection{Options: json.RawMessage(`{"url":"http://admin:hunter2@192.168.1.2:3000/adguard/?x=1#frag"}`)}
	u, err := baseURL(&c)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.String(); got != "http://192.168.1.2:3000/adguard" {
		t.Errorf("base = %s", got)
	}
}

func TestTestConnection(t *testing.T) {
	r := newRig(t)
	secret := r.src["c1"]
	secret.Rev = ""
	spec := New().Manifest().Connection.Secret
	run := func() *integration.ErrorInfo {
		return r.fr.TestConnection(r.t.Context(), New(), r.conn, spec, &secret)
	}
	if info := run(); info != nil {
		t.Fatalf("test: %+v", info)
	}
	if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].path != "/control/status" || reqs[0].method != http.MethodGet || reqs[0].auth != wantBasic {
		t.Fatalf("requests %+v", reqs)
	}
	r.f.set("status", `{"protection_enabled":true}`)
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Errorf("no version: %+v", info)
	}
	r.f.set("status", read(t, "status.json"))
	r.f.status = 500
	if info := run(); info == nil || info.Code != integration.CodeUpstreamStatus {
		t.Errorf("500: %+v", info)
	}
	r.f.status = 0
	secret.Value = "not-the-password"
	if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong password: %+v", info)
	}
	if b, _ := json.Marshal(run()); strings.Contains(string(b), "not-the-password") || strings.Contains(string(b), password) {
		t.Error("a password is in the error")
	}
}
