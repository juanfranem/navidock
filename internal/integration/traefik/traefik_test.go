package traefik

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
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

type rec struct{ method, path, query, auth string }

// fake is a Traefik API serving the fixtures, behind HTTP Basic when needAuth
// is set. Paths without a body answer 404, as a Traefik without that kind of
// entry point does.
type fake struct {
	mu       sync.Mutex
	prefix   string
	needAuth bool
	reqs     []rec
	body     map[string]string // "overview", "http/routers", ...: raw JSON
	status   int               // every answer, when set
	raw      string            // overrides the body of every answer, when set
	inflight int
	maxSeen  int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
	f.inflight++
	f.maxSeen = max(f.maxSeen, f.inflight)
	f.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	f.mu.Lock()
	defer func() { f.inflight--; f.mu.Unlock() }()
	name := strings.TrimPrefix(r.URL.Path, f.prefix+"/api/")
	body, ok := f.body[name]
	if !strings.HasPrefix(r.URL.Path, f.prefix+"/api/") || !ok || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if f.needAuth && r.Header.Get("Authorization") != wantBasic {
		w.Header().Set("WWW-Authenticate", `Basic realm="traefik"`)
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
		"overview":      read(t, "overview.json"),
		"http/routers":  read(t, "http-routers.json"),
		"http/services": read(t, "http-services.json"),
		"tcp/routers":   read(t, "tcp-routers.json"),
		"udp/services":  read(t, "udp-services.json"),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("traefik")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"admin"}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 9, 15, 42, 7, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "traefik", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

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
	m, _, _ := r.reg.Integration("traefik")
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

// AC2
func TestHostSendsBasicToTheOriginOnly(t *testing.T) {
	r := newRig(t)
	r.data("traefik.overview", conf)
	reqs := r.f.requests()
	if len(reqs) != 1 || reqs[0].path != "/api/overview" || reqs[0].method != http.MethodGet || reqs[0].auth != wantBasic {
		t.Fatalf("requests %+v", reqs)
	}

	var mu sync.Mutex
	var foreign []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		foreign = append(foreign, req.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(read(t, "login-page.html")))
	}))
	defer other.Close()
	// A forwardAuth login page the proxy sends the client to.
	r.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, other.URL+"/login", http.StatusFound)
	})
	res := r.fetch("traefik.problems", conf)
	if code(res) != integration.CodeInvalidResponse {
		t.Fatalf("result %+v", res.Error)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) == 0 {
		t.Fatal("the other server saw nothing")
	}
	for _, a := range foreign {
		if a != "" {
			t.Errorf("the other server saw Authorization %q", a)
		}
	}
}

func TestNoSecretNoHeader(t *testing.T) {
	t.Run("an open API needs none", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		r.data("traefik.overview", conf)
		if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].auth != "" {
			t.Errorf("requests %+v, want one without a header", reqs)
		}
	})
	t.Run("an API that asks for a password", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		res := r.fetch("traefik.overview", conf)
		if code(res) != integration.CodeUpstreamUnauthorized || r.f.requests()[0].auth != "" {
			t.Errorf("result %+v, requests %+v", res.Error, r.f.requests())
		}
	})
}

func TestRefusedPasswordClosesTheGate(t *testing.T) {
	r := newRig(t)
	r.src["c1"] = integration.Secret{Integration: "traefik", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
	if res := r.fetch("traefik.overview", conf); code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 401 {
		t.Fatalf("result %+v", res.Error)
	}
	r.now = r.now.Add(4 * time.Minute)
	for _, typ := range []string{"traefik.overview", "traefik.problems"} {
		if res := r.fetch(typ, conf); code(res) != integration.CodeUpstreamUnauthorized {
			t.Fatalf("%s: code %q", typ, code(res))
		}
	}
	if n := len(r.f.requests()); n != 1 {
		t.Fatalf("%d requests after the refusal, want 1 in all", n)
	}
}

func TestConnectionTest(t *testing.T) {
	r := newRig(t)
	secret := r.src["c1"]
	spec := New().Manifest().Connection.Secret
	run := func() *integration.ErrorInfo {
		return r.fr.TestConnection(r.t.Context(), New(), r.conn, spec, &secret)
	}
	if info := run(); info != nil {
		t.Fatalf("test: %+v", info)
	}
	if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].path != "/api/overview" || reqs[0].auth != wantBasic {
		t.Fatalf("requests %+v", reqs)
	}
	r.f.raw = read(t, "login-page.html")
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Errorf("html: %+v", info)
	}
	r.f.raw = ""
	secret.Value = "not-the-password"
	info := run()
	if info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong password: %+v", info)
	}
	if b, _ := json.Marshal(info); strings.Contains(string(b), "not-the-password") || strings.Contains(string(b), password) {
		t.Error("a password is in the error")
	}
}

func TestSubPathIsKept(t *testing.T) {
	r := newRigAt(t, "/traefik")
	r.data("traefik.overview", conf)
	if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].path != "/traefik/api/overview" {
		t.Errorf("requests %+v", reqs)
	}
}

// AC3
func TestOverview(t *testing.T) {
	tests := []struct {
		name, body, want string
		stat             string
	}{
		{"all sections", "overview.json",
			`{"items":[{"labelKey":"routers","value":10},{"labelKey":"services","value":8},{"labelKey":"middlewares","value":5},{"labelKey":"warnings","value":3},{"labelKey":"errors","value":4}]}`, "10"},
		{"http only: the rest counts as zero", "overview-http-only.json",
			`{"items":[{"labelKey":"routers","value":3},{"labelKey":"services","value":3},{"labelKey":"middlewares","value":0},{"labelKey":"warnings","value":0},{"labelKey":"errors","value":0}]}`, "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.body["overview"] = read(t, tt.body)
			v := r.data("traefik.overview", conf)
			if string(v.Data) != tt.want {
				t.Errorf("data = %s", v.Data)
			}
			if v.Stat == nil || v.Stat.Value != tt.stat || v.Stat.Label != "" {
				t.Errorf("stat = %+v", v.Stat)
			}
		})
	}
	t.Run("no section at all", func(t *testing.T) {
		for _, body := range []string{`{}`, `{"features":{}}`, `[]`, `null`} {
			r := newRig(t)
			r.f.body["overview"] = body
			if res := r.fetch("traefik.overview", conf); code(res) != integration.CodeInvalidResponse {
				t.Errorf("%s: result %+v", body, res.Error)
			}
		}
	})
}

// AC4
func TestProblems(t *testing.T) {
	r := newRig(t)
	v := r.data("traefik.problems", conf)
	var got struct {
		Items []struct{ Title, Source, Summary, Level string }
	}
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 200)
	want := []string{
		// errors first, by name
		"alpha@file|HTTP router|" + long + "|error",
		"blog@file|HTTP service|1/1 DOWN|error",
		"ssh@file|TCP router|service \"ssh\" does not exist|error",
		"wiki@docker|HTTP router|middleware \"missing-auth@file\" does not exist|error",
		// then warnings
		"blog@file|HTTP router|the router has a warning only|warning",
		"dnsudp@file|UDP service||warning",
		"wiki@docker|HTTP service|2/3 DOWN|warning",
	}
	var have []string
	for _, it := range got.Items {
		have = append(have, strings.Join([]string{it.Title, it.Source, it.Summary, it.Level}, "|"))
	}
	if strings.Join(have, "\n") != strings.Join(want, "\n") {
		t.Errorf("items:\n%s\nwant:\n%s", strings.Join(have, "\n"), strings.Join(want, "\n"))
	}
	if v.Stat == nil || v.Stat.Value != "7" || v.Stat.Label != "" || v.Stat.LabelKeys != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	// Six lists, two requests at a time, each the first page of 100.
	reqs := r.f.requests()
	if len(reqs) != 6 || r.f.maxSeen > 2 {
		t.Errorf("%d requests, %d at once", len(reqs), r.f.maxSeen)
	}
	for _, q := range reqs {
		if q.method != http.MethodGet || q.query != "per_page=100" || q.auth != wantBasic {
			t.Errorf("request %+v", q)
		}
	}
	// Nothing of the setup reaches the value.
	for _, secret := range []string{"secret.example.com", "192.0.2.", "Host(", "PathPrefix", "entryPoints", "websecure", "http://"} {
		if strings.Contains(string(v.Data), secret) {
			t.Errorf("the value holds %q", secret)
		}
	}
}

// AC4: Traefik embeds rules and server URLs in its error texts.
func TestProblemsScrubsErrorTexts(t *testing.T) {
	r := newRig(t)
	for k := range r.f.body {
		if k != "overview" {
			r.f.body[k] = `[]`
		}
	}
	r.f.body["http/routers"] = `[
	 {"name":"a@file","status":"disabled","error":["error while parsing rule Host(` + "`internal.lan`" + `) && PathPrefix(` + "`/secret`" + `): unexpected token"]},
	 {"name":"b@file","status":"disabled","error":["error while adding rule Host(` + "`internal.lan`" + `): boom"]},
	 {"name":"c@file","status":"disabled","error":["dial failed for https://svc.internal.lan:9000/path ok"]}]`
	r.f.body["http/services"] = `[
	 {"name":"d@file","status":"disabled","error":["error parsing server URL http://user:pass@192.0.2.9: invalid port"]},
	 {"name":"e@file","status":"disabled","error":["error building proxy for server URL http://192.0.2.9:80: x"]}]`
	r.f.body["tcp/routers"] = `[
	 {"name":"f@file","status":"disabled","error":["invalid rule: \"HostSNI(` + "`db.internal.lan`" + `)\" , has HostSNI matcher, but no TLS on router"]},
	 {"name":"g@file","status":"disabled","error":["invalid rule: \"HostSNI(` + "`db.internal.lan`" + `) && ClientIP(` + "`10.0.0.1`" + `)\" , boom"]}]`
	v := r.data("traefik.problems", conf)
	var got struct {
		Items []struct{ Title, Summary string }
	}
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"f@file": "invalid rule",
		"g@file": "invalid rule",
		"a@file": "error while parsing rule",
		"b@file": "error while adding rule",
		"c@file": "dial failed for <url> ok",
		"d@file": "error parsing server URL",
		"e@file": "error building proxy for server URL",
	}
	if len(got.Items) != len(want) {
		t.Fatalf("items %s", v.Data)
	}
	for _, it := range got.Items {
		if it.Summary != want[it.Title] {
			t.Errorf("%s: summary %q, want %q", it.Title, it.Summary, want[it.Title])
		}
	}
	for _, leak := range []string{"internal.lan", "secret", "user", "pass", "192.0.2", "Host(", "HostSNI", "10.0.0.1", "PathPrefix", "http://", "https://"} {
		if strings.Contains(string(v.Data), leak) {
			t.Errorf("the value holds %q", leak)
		}
	}
}

func TestFetchListsCancelledIsAnError(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	base, _ := url.Parse(r.srv.URL)
	if _, err := fetchLists(ctx, integration.Env{HTTP: r.srv.Client()}, base); err == nil {
		t.Error("a cancelled context returned a list as success")
	}
}

func TestProblemsLimit(t *testing.T) {
	r := newRig(t)
	for limit, want := range map[string]int{`{"connection":"c1","limit":3}`: 3, `{"connection":"c1","limit":1}`: 1, conf: 7} {
		var got struct{ Items []struct{ Title string } }
		v := r.data("traefik.problems", limit)
		_ = json.Unmarshal(v.Data, &got)
		if len(got.Items) != want || v.Stat.Value != "7" {
			t.Errorf("%s: %d items, stat %+v, want %d and 7", limit, len(got.Items), v.Stat, want)
		}
	}
	for _, bad := range []string{`{"connection":"c1","limit":0}`, `{"connection":"c1","limit":51}`} {
		if res := r.fetch("traefik.problems", bad); res.Error == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func TestProblemsNone(t *testing.T) {
	r := newRig(t)
	ok := `[{"name":"a@file","status":"enabled","rule":"Host(` + "`h.example.com`" + `)"}]`
	for k := range r.f.body {
		if k != "overview" {
			r.f.body[k] = ok
		}
	}
	r.f.body["http/services"] = `[{"name":"s@file","status":"enabled","serverStatus":{"http://192.0.2.1:80":"UP"}}]`
	v := r.data("traefik.problems", conf)
	if string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" || v.Stat.LabelKeys != "allWorking" {
		t.Errorf("value %s %+v", v.Data, v.Stat)
	}
}

func TestProblemsMissingTCPAndUDPListsAreEmpty(t *testing.T) {
	r := newRig(t)
	delete(r.f.body, "tcp/routers")
	delete(r.f.body, "udp/services")
	v := r.data("traefik.problems", conf)
	if v.Stat.Value != "5" {
		t.Errorf("stat = %+v", v.Stat)
	}
	// A 404 on an http list is an error: the API is off or the path is wrong.
	delete(r.f.body, "http/routers")
	if res := r.fetch("traefik.problems", conf); code(res) != integration.CodeUpstreamStatus {
		t.Errorf("result %+v", res.Error)
	}
}

// AC5
func TestErrors(t *testing.T) {
	big := `{"http":{"routers":{"total":1}},"pad":"` + strings.Repeat("a", 2<<20) + `"}`
	tests := []struct {
		name   string
		status int
		raw    string
		want   string
	}{
		{"401", 401, "", integration.CodeUpstreamUnauthorized},
		{"403", 403, "", integration.CodeUpstreamUnauthorized},
		{"404", 404, "", integration.CodeUpstreamStatus},
		{"500", 500, "", integration.CodeUpstreamStatus},
		{"not JSON", 0, "no json here", integration.CodeInvalidResponse},
		{"an HTML page", 0, "<!doctype html><html></html>", integration.CodeInvalidResponse},
		{"a list that is not a list", 0, `{"http":{}}`, ""},
		{"over 2 MiB", 0, big, integration.CodeInvalidResponse},
	}
	for _, typ := range []string{"traefik.overview", "traefik.problems"} {
		for _, tt := range tests {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				r := newRig(t)
				r.f.status, r.f.raw = tt.status, tt.raw
				want := tt.want
				if want == "" { // an overview with an empty section is fine, a list is not
					want = map[string]string{"traefik.overview": "", "traefik.problems": integration.CodeInvalidResponse}[typ]
				}
				if res := r.fetch(typ, conf); code(res) != want {
					t.Errorf("result %+v, want %s", res.Error, want)
				}
				for _, q := range r.f.requests() {
					if q.method != http.MethodGet {
						t.Errorf("request %+v is not a GET", q)
					}
				}
			})
		}
	}
}
