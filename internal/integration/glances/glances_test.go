package glances

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const password = "correct-horse-battery"

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type request struct{ method, path, auth string }

// fake is a Glances server made of fixtures: plugin -> body. With needAuth it
// wants HTTP Basic glances:password, as Glances started with --password.
type fake struct {
	t        *testing.T
	srv      *httptest.Server
	mu       sync.Mutex
	version  string
	prefix   string
	needAuth bool
	bodies   map[string]string
	status   map[string]int
	delay    time.Duration
	inflight int
	peak     int
	seen     []request
}

func newFake(t *testing.T) *fake {
	f := &fake{t: t, version: "5", needAuth: true, status: map[string]int{}, bodies: map[string]string{
		"cpu": fixture(t, "cpu.json"), "mem": fixture(t, "mem.json"), "memswap": fixture(t, "memswap.json"),
		"load": fixture(t, "load.json"), "fs": fixture(t, "fs.json"),
	}}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.seen = append(f.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization")})
	f.inflight++
	f.peak = max(f.peak, f.inflight)
	delay, version, prefix := f.delay, f.version, f.prefix
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.inflight--; f.mu.Unlock() }()
	if delay > 0 {
		time.Sleep(delay)
	}
	if r.Method != http.MethodGet {
		f.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.needAuth && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("glances:"+password)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Glances"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	plugin, ok := strings.CutPrefix(r.URL.Path, prefix+"/api/"+version+"/")
	body, known := f.bodies[plugin]
	if !ok || !known {
		http.NotFound(w, r)
		return
	}
	if s := f.status[plugin]; s != 0 {
		w.WriteHeader(s)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func (f *fake) requests() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.seen...)
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
	clk  time.Time
}

func newRig(t *testing.T) *rig { return newRigWith(t, "5", "") }

func newRigWith(t *testing.T, version, prefix string) *rig {
	t.Helper()
	f := newFake(t)
	f.version, f.prefix = version, prefix
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("glances")
	opts, _ := json.Marshal(map[string]string{"url": f.srv.URL + prefix, "apiVersion": version, "username": "glances"})
	conn, err := integration.ResolveConnection(m.Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, reg: reg, conn: conn, clk: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "glances", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.clk },
	})
	return r
}

func (r *rig) card(typ string) integration.Card {
	c := r.conn
	return integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

// fetch asks the host's fetcher for the card now, skipping the cache.
func (r *rig) fetch(typ string) integration.Result {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, r.card(typ)).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

func errCode(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

// direct runs Fetch with a plain client (no host injection) for the tests of
// the parsing; the fake there needs no password.
func direct(t *testing.T, f *fake, typ string, rec func(string, float64) []integration.ChartPoint) (integration.Value, error) {
	t.Helper()
	f.needAuth = false
	opts, _ := json.Marshal(map[string]string{"url": f.srv.URL, "apiVersion": f.version, "username": "glances"})
	c := integration.Connection{ID: "c1", Options: opts}
	c.URL = f.srv.URL
	return New().Fetch(t.Context(), integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}, integration.Env{
		HTTP:      outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true}),
		UserAgent: "NaviDock-test", Now: time.Now, Recorder: rec,
	})
}

func checked(t *testing.T, typ string, v integration.Value) {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	spec, _, ok := reg.Lookup(typ)
	if !ok {
		t.Fatal("no card " + typ)
	}
	out, err := integration.CheckValueWith(spec.View, spec.Stat, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(out.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, out.Data)
	}
}

// AC4
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("glances")
	if m.Private {
		t.Error("glances is public")
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || !c.Testable {
		t.Fatalf("connection = %+v", c)
	}
	s := c.Secret
	if s == nil || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional {
		t.Errorf("secret = %+v", s)
	}
	fields := map[string]integration.Field{}
	for _, f := range c.Fields {
		fields[f.Key] = f
	}
	if !fields["url"].Required || fields["url"].Type != integration.FieldURL {
		t.Errorf("url field = %+v", fields["url"])
	}
	if v := fields["apiVersion"]; v.Type != integration.FieldSelect || len(v.Choices) != 2 || string(v.Default) != `"5"` || v.Choices[0].Value != "5" || v.Choices[1].Value != "4" {
		t.Errorf("apiVersion field = %+v", v)
	}
	if u := fields["username"]; u.Type != integration.FieldText || string(u.Default) != `"glances"` || u.Required {
		t.Errorf("username field = %+v", u)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	want := map[string]struct {
		view string
		ttl  time.Duration
		w, h int
	}{
		"glances.system":  {"gauge", 30 * time.Second, 2, 2},
		"glances.history": {"chart", time.Minute, 2, 2},
		"glances.disks":   {"status", 5 * time.Minute, 2, 2},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("%d cards", len(m.Cards))
	}
	for _, cs := range m.Cards {
		w := want[cs.Type]
		if cs.View != w.view || cs.TTL != w.ttl || cs.W != w.w || cs.H != w.h || cs.Stat || cs.Private != (cs.Type == "glances.disks") {
			t.Errorf("card %s = %+v", cs.Type, cs)
		}
		if got := len(integration.ValidateOptions(cs.Fields, json.RawMessage(`{"connection":"c1"}`), "options")); got != 0 {
			t.Errorf("%s: options invalid", cs.Type)
		}
		if got := len(integration.ValidateOptions(cs.Fields, json.RawMessage(`{}`), "options")); got == 0 {
			t.Errorf("%s: the connection is required", cs.Type)
		}
	}
	if len(m.I18n["en"]) == 0 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts en %d es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "apiVersion", "apiVersionHelp", "username", "usernameHelp",
			"password", "passwordHelp", "server", "system", "systemHelp", "history", "historyHelp", "disks", "disksHelp",
			"cpu", "memory", "swap", "load"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text %s", loc, k)
			}
		}
	}
}

// AC4: the host sends the Basic header to the bound origin and nowhere else;
// with no secret nothing is sent; the path follows the API version.
func TestBasicHeaderAndPaths(t *testing.T) {
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("glances:"+password))
	for _, version := range []string{"5", "4"} {
		r := newRigWith(t, version, "/glances")
		res := r.fetch("glances.system")
		if res.Error != nil {
			t.Fatalf("v%s: %+v", version, res.Error)
		}
		reqs := r.f.requests()
		if len(reqs) != 4 {
			t.Fatalf("v%s: %d requests", version, len(reqs))
		}
		paths := map[string]bool{}
		for _, q := range reqs {
			paths[q.path] = true
			if q.method != http.MethodGet || q.auth != basic {
				t.Errorf("request %+v", q)
			}
		}
		for _, p := range []string{"cpu", "mem", "memswap", "load"} {
			if !paths["/glances/api/"+version+"/"+p] {
				t.Errorf("v%s: no request for %s: %v", version, p, paths)
			}
		}
	}

	t.Run("no secret, no header", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		if res := r.fetch("glances.system"); res.Error != nil {
			t.Fatalf("%+v", res.Error)
		}
		for _, q := range r.f.requests() {
			if q.auth != "" {
				t.Errorf("a header went out without a secret: %+v", q)
			}
		}
	})

	t.Run("a redirect to another origin carries no credential", func(t *testing.T) {
		var mu sync.Mutex
		var foreign []string
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			foreign = append(foreign, r.Header.Get("Authorization"))
			mu.Unlock()
			_, _ = w.Write([]byte(fixture(t, "cpu.json")))
		}))
		defer other.Close()
		r := newRig(t)
		r.f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, other.URL+req.URL.Path, http.StatusFound)
		})
		_ = r.fetch("glances.disks")
		mu.Lock()
		defer mu.Unlock()
		if len(foreign) == 0 {
			t.Fatal("the redirect was not followed; the test proves nothing")
		}
		for _, a := range foreign {
			if a != "" {
				t.Errorf("a credential reached another origin: %q", a)
			}
		}
	})

	t.Run("a secret bound to another origin is not sent", func(t *testing.T) {
		r := newRig(t)
		other := newFake(t)
		s := r.src["c1"]
		s.Origin = other.srv.URL
		r.src["c1"] = s
		res := r.fetch("glances.system")
		if code(res) != integration.CodeMissingSecret {
			t.Errorf("code %q", code(res))
		}
		if len(r.f.requests()) != 0 {
			t.Error("a request was sent")
		}
	})
}

// AC7 and ADR 0062: a refusal stops further requests until the secret
// changes, and the password is in nothing the fetch returns.
func TestWrongPasswordGate(t *testing.T) {
	r := newRig(t)
	r.src["c1"] = integration.Secret{Integration: "glances", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
	for range 4 {
		if c := code(r.fetch("glances.system")); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
	}
	if n := len(r.f.requests()); n > 4 {
		t.Errorf("%d requests after a refusal, want at most the first fetch's 4 in flight", n)
	}
	n := len(r.f.requests())
	r.fetch("glances.system")
	if len(r.f.requests()) != n {
		t.Error("requests were sent after the gate closed")
	}
}

func TestNoSecretLeaks(t *testing.T) {
	r := newRig(t)
	for _, typ := range []string{"glances.system", "glances.history", "glances.disks"} {
		b, _ := json.Marshal(r.fetch(typ))
		if strings.Contains(string(b), password) || strings.Contains(string(b), base64.StdEncoding.EncodeToString([]byte("glances:"+password))) {
			t.Errorf("%s: a secret reached the result", typ)
		}
	}
	// A body that echoes the credential is refused by the host.
	r.f.bodies["fs"] = `[{"mnt_point":"` + password + `","size":100,"used":1}]`
	if c := code(r.fetch("glances.disks")); c != integration.CodeInvalidValue {
		t.Errorf("echo code %q, want invalid_value", c)
	}
}

// AC5
func TestSystem(t *testing.T) {
	f := newFake(t)
	v, err := direct(t, f, "glances.system", nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"items":[` +
		`{"labelKey":"cpu","percent":12},` +
		`{"labelKey":"memory","percent":46,"value":7.2,"unit":"GiB"},` +
		`{"labelKey":"swap","percent":25},` +
		`{"labelKey":"load","percent":31,"value":1.25}]}`
	if string(v.Data) != want || v.Stat != nil {
		t.Errorf("data = %s", v.Data)
	}
	checked(t, "glances.system", v)
	if len(f.requests()) != 4 {
		t.Errorf("requests = %+v", f.requests())
	}
}

func TestSystemRequestsRunTwoAtATime(t *testing.T) {
	f := newFake(t)
	f.delay = 40 * time.Millisecond
	if _, err := direct(t, f, "glances.system", nil); err != nil {
		t.Fatal(err)
	}
	if f.peak > 2 || f.peak < 2 {
		t.Errorf("peak concurrency %d, want 2", f.peak)
	}
}

func TestSystemLevelsAndEdges(t *testing.T) {
	tests := []struct {
		name   string
		bodies map[string]string
		want   string
	}{
		{"levels at the limits",
			map[string]string{"cpu": `{"total":75}`, "mem": `{"percent":89.6,"used":1073741824,"total":2147483648}`, "memswap": `{"percent":90,"total":10}`, "load": `{"min1":3.0,"cpucore":4}`},
			`{"items":[{"labelKey":"cpu","percent":75,"level":"warning"},{"labelKey":"memory","percent":90,"value":1,"unit":"GiB","level":"error"},{"labelKey":"swap","percent":90,"level":"error"},{"labelKey":"load","percent":75,"value":3,"level":"warning"}]}`},
		{"just under warning",
			map[string]string{"cpu": `{"total":74.4}`, "mem": `{"percent":0,"used":0}`, "memswap": `{"total":0}`, "load": `{"min1":0,"cpucore":2}`},
			`{"items":[{"labelKey":"cpu","percent":74},{"labelKey":"memory","percent":0,"value":0,"unit":"GiB"},{"labelKey":"load","percent":0,"value":0}]}`},
		{"values are clamped",
			map[string]string{"cpu": `{"total":140}`, "mem": `{"percent":-3,"used":0}`, "memswap": `{"percent":25,"total":0}`, "load": `{"min1":12.346,"cpucore":4}`},
			`{"items":[{"labelKey":"cpu","percent":100,"level":"error"},{"labelKey":"memory","percent":0,"value":0,"unit":"GiB"},{"labelKey":"load","percent":100,"value":12.35,"level":"error"}]}`},
		{"no cpucore leaves load out",
			map[string]string{"cpu": `{"total":10}`, "mem": `{"percent":10,"used":0}`, "memswap": `{"total":5,"percent":1}`, "load": `{"min1":1,"cpucore":0}`},
			`{"items":[{"labelKey":"cpu","percent":10},{"labelKey":"memory","percent":10,"value":0,"unit":"GiB"},{"labelKey":"swap","percent":1}]}`},
		{"no cpucore field at all",
			map[string]string{"cpu": `{"total":10}`, "mem": `{"percent":10,"used":0}`, "memswap": `{"total":0}`, "load": `{"min1":1}`},
			`{"items":[{"labelKey":"cpu","percent":10},{"labelKey":"memory","percent":10,"value":0,"unit":"GiB"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			for k, v := range tt.bodies {
				f.bodies[k] = v
			}
			v, err := direct(t, f, "glances.system", nil)
			if err != nil {
				t.Fatal(err)
			}
			if string(v.Data) != tt.want {
				t.Errorf("data = %s\nwant   %s", v.Data, tt.want)
			}
			checked(t, "glances.system", v)
		})
	}
}

func TestSystemFixtureWithoutSwap(t *testing.T) {
	f := newFake(t)
	f.bodies["memswap"] = fixture(t, "memswap-none.json")
	v, err := direct(t, f, "glances.system", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(v.Data), "swap") || !strings.Contains(string(v.Data), `"load"`) {
		t.Errorf("data = %s", v.Data)
	}
}

func TestSystemPartialFailure(t *testing.T) {
	for _, plugin := range []string{"cpu", "mem", "memswap", "load"} {
		for name, setup := range map[string]func(*fake){
			"500":      func(f *fake) { f.status[plugin] = 500 },
			"not JSON": func(f *fake) { f.bodies[plugin] = "<html>" },
			"no field": func(f *fake) { f.bodies[plugin] = `{}` },
		} {
			t.Run(plugin+" "+name, func(t *testing.T) {
				f := newFake(t)
				setup(f)
				v, err := direct(t, f, "glances.system", nil)
				if err != nil {
					t.Fatal(err)
				}
				var d struct{ Items []struct{ LabelKey string } }
				if err := json.Unmarshal(v.Data, &d); err != nil {
					t.Fatal(err)
				}
				labels := map[string]string{"cpu": "cpu", "mem": "memory", "memswap": "swap", "load": "load"}
				if len(d.Items) != 3 {
					t.Fatalf("items = %s", v.Data)
				}
				for _, it := range d.Items {
					if it.LabelKey == labels[plugin] {
						t.Errorf("gauge %s must be left out", it.LabelKey)
					}
				}
				checked(t, "glances.system", v)
			})
		}
	}
}

func TestSystemAllFail(t *testing.T) {
	f := newFake(t)
	for k := range f.bodies {
		f.status[k] = 500
	}
	if _, err := direct(t, f, "glances.system", nil); err == nil {
		t.Fatal("no error")
	} else if c, s := errCode(err); c != integration.CodeUpstreamStatus || s != 500 {
		t.Errorf("err = %v", err)
	}
	f = newFake(t)
	for k := range f.bodies {
		f.bodies[k] = `{}`
	}
	if _, err := direct(t, f, "glances.system", nil); err == nil {
		t.Fatal("no error")
	} else if c, _ := errCode(err); c != integration.CodeInvalidResponse {
		t.Errorf("err = %v", err)
	}
}

// testRecorder keeps points per series like the host does, oldest first.
type testRecorder struct {
	n      int
	series map[string][]integration.ChartPoint
}

func (r *testRecorder) record(name string, v float64) []integration.ChartPoint {
	r.n++
	val := v
	r.series[name] = append(r.series[name], integration.ChartPoint{T: fmt.Sprintf("2026-12-07T10:%02d:00Z", len(r.series[name])), V: &val})
	return append([]integration.ChartPoint(nil), r.series[name]...)
}

// AC6
func TestHistory(t *testing.T) {
	f := newFake(t)
	rec := &testRecorder{series: map[string][]integration.ChartPoint{}}
	var v integration.Value
	for range 3 {
		var err error
		if v, err = direct(t, f, "glances.history", rec.record); err != nil {
			t.Fatal(err)
		}
	}
	var d integration.ChartData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Series) != 2 {
		t.Fatalf("series = %s", v.Data)
	}
	for i, want := range []struct {
		key  string
		last float64
	}{{"cpu", 12.3}, {"memory", 46.4}} {
		s := d.Series[i]
		if s.LabelKey != want.key || s.Unit != "%" || s.Min == nil || *s.Min != 0 || s.Max == nil || *s.Max != 100 || len(s.Points) != 3 {
			t.Fatalf("series %d = %+v", i, s)
		}
		if *s.Points[2].V != want.last || s.Points[0].T >= s.Points[2].T {
			t.Errorf("points = %+v", s.Points)
		}
	}
	if _, ok := rec.series["cpu"]; !ok || len(rec.series["mem"]) != 3 {
		t.Errorf("recorded series = %v", rec.series)
	}
	checked(t, "glances.history", v)

	t.Run("no recorder: one point per series", func(t *testing.T) {
		v, err := direct(t, newFake(t), "glances.history", nil)
		if err != nil {
			t.Fatal(err)
		}
		var d integration.ChartData
		if err := json.Unmarshal(v.Data, &d); err != nil {
			t.Fatal(err)
		}
		if len(d.Series) != 2 || len(d.Series[0].Points) != 1 || len(d.Series[1].Points) != 1 {
			t.Errorf("series = %s", v.Data)
		}
		checked(t, "glances.history", v)
	})

	t.Run("a missing number records nothing for that series", func(t *testing.T) {
		f := newFake(t)
		f.bodies["mem"] = `{"total": 1}`
		rec := &testRecorder{series: map[string][]integration.ChartPoint{}}
		v, err := direct(t, f, "glances.history", rec.record)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := rec.series["mem"]; ok || len(rec.series["cpu"]) != 1 {
			t.Errorf("recorded = %v", rec.series)
		}
		var d integration.ChartData
		_ = json.Unmarshal(v.Data, &d)
		if len(d.Series) != 1 || d.Series[0].LabelKey != "cpu" {
			t.Errorf("series = %s", v.Data)
		}
	})

	t.Run("both missing fails the card", func(t *testing.T) {
		f := newFake(t)
		f.bodies["mem"], f.bodies["cpu"] = `{}`, `{}`
		if _, err := direct(t, f, "glances.history", nil); err == nil {
			t.Error("no error")
		}
	})

	t.Run("only cpu and mem are requested", func(t *testing.T) {
		f := newFake(t)
		if _, err := direct(t, f, "glances.history", nil); err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, q := range f.requests() {
			got[q.path] = true
		}
		if len(got) != 2 || !got["/api/5/cpu"] || !got["/api/5/mem"] {
			t.Errorf("requests = %v", got)
		}
	})
}

// AC7
func TestDisks(t *testing.T) {
	f := newFake(t)
	v, err := direct(t, f, "glances.disks", nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"items":[` +
		`{"name":"/","state":"ok","usage":{"used":125026965504,"total":500107862016}},` +
		`{"name":"/boot/efi","state":"warning","usage":{"used":457003315,"total":536870912}},` +
		`{"name":"/mnt/data","state":"error","usage":{"used":3880763419915,"total":4000787030016}},` +
		`{"name":"/mnt/media","state":"ok","usage":{"used":6401250577612,"total":8001563222016}}]}`
	if string(v.Data) != want || v.Stat != nil {
		t.Errorf("data = %s", v.Data)
	}
	checked(t, "glances.disks", v)
	if reqs := f.requests(); len(reqs) != 1 || reqs[0].path != "/api/5/fs" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestDisksLimitsAndEdges(t *testing.T) {
	var many []string
	for i := 0; i < 70; i++ {
		many = append(many, fmt.Sprintf(`{"mnt_point":"/m%02d","size":100,"used":10,"percent":10}`, i))
	}
	tests := []struct {
		name, body string
		n          int
		first      string
	}{
		{"capped at 50 after sorting", "[" + strings.Join(many, ",") + "]", 50, "/m00"},
		{"empty list", `[]`, 0, ""},
		{"no mount point is dropped", `[{"size":100,"used":1},{"mnt_point":"/a","size":100,"used":1}]`, 1, "/a"},
		{"used over size is clamped", `[{"mnt_point":"/a","size":100,"used":500,"percent":500}]`, 1, "/a"},
		{"no percent: computed", `[{"mnt_point":"/a","size":100,"used":96}]`, 1, "/a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.bodies["fs"] = tt.body
			v, err := direct(t, f, "glances.disks", nil)
			if err != nil {
				t.Fatal(err)
			}
			var d struct {
				Items []struct{ Name, State string }
			}
			if err := json.Unmarshal(v.Data, &d); err != nil {
				t.Fatal(err)
			}
			if len(d.Items) != tt.n || tt.n > 0 && d.Items[0].Name != tt.first {
				t.Errorf("items = %+v", d.Items)
			}
			if tt.name == "no percent: computed" && d.Items[0].State != "error" {
				t.Errorf("state = %s", d.Items[0].State)
			}
			if tt.name == "used over size is clamped" && d.Items[0].State != "error" {
				t.Errorf("state = %s", d.Items[0].State)
			}
			checked(t, "glances.disks", v)
		})
	}
}

// AC7: errors for every card, from Fetch through the host.
func TestFetchErrors(t *testing.T) {
	big := `{"total":1` + strings.Repeat(" ", maxBodyBytes) + `}`
	bigList := `[]` + strings.Repeat(" ", maxBodyBytes)
	type tc struct {
		name  string
		setup func(*fake)
		code  string
		up    int
	}
	for typ, plugins := range map[string][]string{
		"glances.system": {"cpu", "mem", "memswap", "load"}, "glances.history": {"cpu", "mem"}, "glances.disks": {"fs"},
	} {
		cases := []tc{
			{"404 wrong API version", func(f *fake) { f.version = "4" }, integration.CodeUpstreamStatus, 404},
		}
		for _, p := range plugins {
			_ = p
		}
		set := func(body string, status int) func(*fake) {
			return func(f *fake) {
				for _, p := range plugins {
					if body != "" {
						f.bodies[p] = body
					}
					f.status[p] = status
				}
			}
		}
		cases = append(cases,
			tc{"500", set("", 500), integration.CodeUpstreamStatus, 500},
			tc{"503", set("", 503), integration.CodeUpstreamStatus, 503},
			tc{"not JSON", set("<html>Login</html>", 0), integration.CodeInvalidResponse, 0},
			tc{"over 1 MiB", set(map[bool]string{true: bigList, false: big}[typ == "glances.disks"], 0), integration.CodeInvalidResponse, 0},
		)
		for _, tt := range cases {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				r := newRig(t)
				tt.setup(r.f)
				res := r.fetch(typ)
				if res.Error == nil || res.Error.Code != tt.code || res.Error.Status != tt.up {
					t.Fatalf("result = %+v, want %s %d", res.Error, tt.code, tt.up)
				}
			})
		}
		t.Run(typ+" 401 without a password", func(t *testing.T) {
			r := newRig(t)
			delete(r.src, "c1")
			res := r.fetch(typ)
			if code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 401 {
				t.Fatalf("result = %+v", res.Error)
			}
			for _, q := range r.f.requests() {
				if q.auth != "" {
					t.Errorf("a header went out without a secret: %+v", q)
				}
			}
		})
		t.Run(typ+" 401 wrong password", func(t *testing.T) {
			r := newRig(t)
			r.src["c1"] = integration.Secret{Integration: "glances", Origin: r.conn.Origin, Value: "nope", Rev: "r1"}
			if c := code(r.fetch(typ)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("disks not an array", func(t *testing.T) {
		r := newRig(t)
		r.f.bodies["fs"] = `{"error":"x"}`
		if c := code(r.fetch("glances.disks")); c != integration.CodeInvalidResponse {
			t.Errorf("code %q", c)
		}
	})
}

func TestNotConfigured(t *testing.T) {
	env := integration.Env{HTTP: http.DefaultClient}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "glances.system", Options: json.RawMessage(`{}`)}, env); err == nil {
		t.Fatal("no error")
	} else if c, _ := errCode(err); c != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
	c := integration.Connection{Options: json.RawMessage(`{"url":"http://x","apiVersion":"3"}`)}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "glances.system", Options: json.RawMessage(`{}`), Connection: &c}, env); err == nil {
		t.Fatal("no error")
	} else if cd, _ := errCode(err); cd != integration.CodeInvalidOptions {
		t.Errorf("err = %v", err)
	}
	c = integration.Connection{Options: json.RawMessage(`{"url":"http://x"}`)}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "glances.nope", Options: json.RawMessage(`{}`), Connection: &c}, env); err == nil {
		t.Fatal("no error")
	} else if cd, _ := errCode(err); cd != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
}

// An address with user info sends no Authorization header, with no saved
// password: only the host adds credentials.
func TestAddressUserInfoIsDropped(t *testing.T) {
	f := newFake(t)
	f.needAuth = false
	withInfo := strings.Replace(f.srv.URL, "http://", "http://ana:hunter2@", 1)
	opts, _ := json.Marshal(map[string]string{"url": withInfo, "apiVersion": "5"})
	c := integration.Connection{Options: opts}
	env := integration.Env{HTTP: outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, NoLocalAfterPublic: true})}
	for _, typ := range []string{"glances.system", "glances.disks"} {
		if _, err := New().Fetch(t.Context(), integration.Card{Type: typ, Options: json.RawMessage(`{}`), Connection: &c}, env); err != nil {
			t.Fatal(err)
		}
	}
	if err := New().TestConnection(t.Context(), c, env); err != nil {
		t.Fatal(err)
	}
	reqs := f.requests()
	if len(reqs) == 0 {
		t.Fatal("no request")
	}
	for _, q := range reqs {
		if q.auth != "" {
			t.Errorf("a credential from the address was sent: %+v", q)
		}
	}
}

// A connection without apiVersion uses API 5.
func TestDefaultVersion(t *testing.T) {
	f := newFake(t)
	f.needAuth = false
	c := integration.Connection{Options: json.RawMessage(fmt.Sprintf(`{"url":%q}`, f.srv.URL))}
	env := integration.Env{HTTP: outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, NoLocalAfterPublic: true})}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "glances.disks", Options: json.RawMessage(`{}`), Connection: &c}, env); err != nil {
		t.Fatal(err)
	}
	if reqs := f.requests(); len(reqs) != 1 || reqs[0].path != "/api/5/fs" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestTestConnection(t *testing.T) {
	r := newRig(t)
	secret := r.src["c1"]
	secret.Rev = ""
	spec := New().Manifest().Connection.Secret
	run := func() *integration.ErrorInfo {
		return r.fr.TestConnection(t.Context(), New(), r.conn, spec, &secret)
	}
	if info := run(); info != nil {
		t.Fatalf("test: %+v", info)
	}
	reqs := r.f.requests()
	if len(reqs) != 1 || reqs[0].path != "/api/5/cpu" || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	r.f.bodies["cpu"] = `{"idle": 1}`
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Errorf("no total: %+v", info)
	}
	r.f.bodies["cpu"] = `<html>`
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Errorf("not JSON: %+v", info)
	}
	r.f.bodies["cpu"] = fixture(t, "cpu.json")
	r.f.status["cpu"] = 500
	if info := run(); info == nil || info.Code != integration.CodeUpstreamStatus {
		t.Errorf("500: %+v", info)
	}
	delete(r.f.status, "cpu")
	secret.Value = "not-the-password"
	if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong password: %+v", info)
	}
}
