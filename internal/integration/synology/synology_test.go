package synology

import (
	"context"
	"encoding/json"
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
)

const password = "correct-horse-dsm-password"

type request struct{ method, uri, body, cookie, token string }

// fake is a DSM serving fixtures behind its form login (always HTTP 200).
type fake struct {
	mu       sync.Mutex
	n        int
	sid      string
	token    string
	reqs     []request
	files    map[string]string // api name to the body to answer
	loginErr int               // error.code of a refused login
	override map[string]string // api name to a raw body, whatever the session
	wrongPW  bool
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, request{r.Method, r.URL.RequestURI(), string(raw), r.Header.Get("Cookie"), r.Header.Get("X-SYNO-TOKEN")})
	if r.URL.Path != "/webapi/entry.cgi" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		form, _ := url.ParseQuery(string(raw))
		switch form.Get("method") {
		case "login":
			if f.wrongPW || form.Get("passwd") != password || form.Get("account") != "navidock" {
				_, _ = fmt.Fprintf(w, `{"success":false,"error":{"code":%d}}`, max(f.loginErr, 400))
				return
			}
			f.n++
			f.sid, f.token = fmt.Sprintf("dsm-sid-%d", f.n), fmt.Sprintf("dsm-token-%d", f.n)
			http.SetCookie(w, &http.Cookie{Name: "id", Value: f.sid, Path: "/"})
			_, _ = fmt.Fprintf(w, `{"success":true,"data":{"sid":%q,"synotoken":%q}}`, f.sid, f.token)
		case "logout":
			f.sid = ""
			_, _ = io.WriteString(w, `{"success":true}`)
		}
		return
	}
	api := r.URL.Query().Get("api")
	if f.sid == "" || r.Header.Get("Cookie") != "id="+f.sid || r.Header.Get("X-SYNO-TOKEN") != f.token {
		_, _ = io.WriteString(w, `{"success":false,"error":{"code":119}}`)
		return
	}
	if body, ok := f.override[api]; ok {
		_, _ = io.WriteString(w, body)
		return
	}
	body, ok := f.files[api]
	if !ok {
		_, _ = io.WriteString(w, `{"success":false,"error":{"code":102}}`)
		return
	}
	_, _ = io.WriteString(w, body)
}

func (f *fake) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, q := range f.reqs {
		if strings.Contains(q.body, "method="+method) {
			n++
		}
	}
	return n
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	conn integration.Connection
	spec integration.SecretSpec
	now  time.Time
	mu   sync.Mutex
}

func (r *rig) clock() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.now }
func (r *rig) advance(d time.Duration) {
	r.mu.Lock()
	r.now = r.now.Add(d)
	r.mu.Unlock()
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f := &fake{files: map[string]string{
		"SYNO.Core.System.Utilization": read(t, "utilization.json"),
		"SYNO.Storage.CGI.Storage":     read(t, "storage.json"),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("synology")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"navidock"}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, conn: conn, spec: *m.Connection.Secret, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	src := secrets{"c1": {Integration: "synology", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: r.clock,
	})
	return r
}

func (r *rig) fetch(typ string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Start(card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

func (r *rig) value(typ string) integration.Value {
	r.t.Helper()
	res := r.fetch(typ)
	if res.Error != nil || res.Value == nil {
		r.t.Fatalf("result %+v", res)
	}
	checkValue(r.t, typ, *res.Value)
	return *res.Value
}

func checkValue(t *testing.T, typ string, v integration.Value) {
	t.Helper()
	m := New().Manifest()
	for _, c := range m.Cards {
		if c.Type == typ {
			if _, err := integration.CheckValueWith(c.View, c.Stat, v, m.I18n["en"]); err != nil {
				t.Fatalf("CheckValueWith: %v", err)
			}
			return
		}
	}
	t.Fatalf("no card %s", typ)
}

func wantCode(t *testing.T, res integration.Result, code string) {
	t.Helper()
	if res.Error == nil || res.Error.Code != code {
		t.Fatalf("result %+v, want %s", res, code)
	}
}

// M19d2 AC2.
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, ok := reg.Integration("synology")
	if !ok {
		t.Fatal("synology is not registered")
	}
	if m.Category != integration.CategoryServer || m.Private {
		t.Errorf("category %q private %v", m.Category, m.Private)
	}
	c := m.Connection
	if !c.InsecureTLS || c.URLField != "url" || c.Secret == nil || c.Secret.Optional || c.Secret.UserField != "username" || c.Secret.In != integration.SecretInSession {
		t.Errorf("connection %+v", c)
	}
	if _, ok := any(New()).(integration.ConnectionTester); !ok {
		t.Error("no ConnectionTester")
	}
	for _, loc := range []string{"en", "es"} {
		if len(m.I18n[loc]) == 0 || len(m.I18n[loc]) != len(m.I18n["en"]) {
			t.Errorf("texts of %s differ from en", loc)
		}
	}
	if !strings.Contains(m.I18n["en"]["usernameHelp"], "2FA") || !strings.Contains(m.I18n["en"]["usernameHelp"], "administrators") {
		t.Error("the help text must name 2FA and the permission")
	}
}

// M19d2 AC3.
func TestSystem(t *testing.T) {
	type gauge struct {
		Items []struct {
			LabelKey string `json:"labelKey"`
			Percent  int64  `json:"percent"`
			Level    string `json:"level"`
		} `json:"items"`
	}
	for _, tt := range []struct {
		name, file string
		want       []string // labelKey:percent:level
		stat       string
	}{
		{"normal load", "utilization.json", []string{"cpu:18:", "memory:41:"}, "18"},
		{"strings and high load", "utilization-high.json", []string{"cpu:97:error", "memory:86:warning"}, "97"},
		{"missing numbers mean no meter", "utilization-partial.json", []string{}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.files["SYNO.Core.System.Utilization"] = read(t, tt.file)
			v := r.value("synology.system")
			var g gauge
			if err := json.Unmarshal(v.Data, &g); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, it := range g.Items {
				got = append(got, fmt.Sprintf("%s:%d:%s", it.LabelKey, it.Percent, it.Level))
			}
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Fatalf("items %v, want %v", got, tt.want)
			}
			if (v.Stat == nil) != (tt.stat == "") || v.Stat != nil && v.Stat.Value != tt.stat {
				t.Fatalf("stat %+v, want %q", v.Stat, tt.stat)
			}
		})
	}
}

// M19d2 AC3.
func TestVolumes(t *testing.T) {
	r := newRig(t)
	v := r.value("synology.volumes")
	var d integration.StatusData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	type row struct {
		name, state string
		pct         int
	}
	want := []row{{"Volume 1", "ok", 50}, {"/volume2", "warning", 25}, {"Old", "error", -1}, {"Mystery", "unknown", -1}, {"Care", "warning", -1}}
	if len(d.Items) != len(want) {
		t.Fatalf("%d rows: %+v", len(d.Items), d.Items)
	}
	for i, w := range want {
		g := d.Items[i]
		pct := -1
		if g.Usage != nil {
			pct = int(g.Usage.Used * 100 / g.Usage.Total)
		}
		if g.Name != w.name || g.State != w.state || pct != w.pct {
			t.Errorf("row %d = %+v (usage %v), want %+v", i, g, g.Usage, w)
		}
	}
	if v.Stat == nil || v.Stat.Value != "1/5" {
		t.Fatalf("stat %+v", v.Stat)
	}
	t.Run("at most 50 rows", func(t *testing.T) {
		var vols []string
		for i := range 60 {
			vols = append(vols, fmt.Sprintf(`{"id":"v%d","status":"normal"}`, i))
		}
		r := newRig(t)
		r.f.files["SYNO.Storage.CGI.Storage"] = `{"success":true,"data":{"volumes":[` + strings.Join(vols, ",") + `]}}`
		v := r.value("synology.volumes")
		var d integration.StatusData
		_ = json.Unmarshal(v.Data, &d)
		if len(d.Items) != 50 {
			t.Fatalf("%d rows", len(d.Items))
		}
	})
}

// M19d2 AC4: DSM answers 200 with a code.
func TestErrors(t *testing.T) {
	for _, tt := range []struct {
		name, body, code string
		permission       string
	}{
		{"no permission", `{"success":false,"error":{"code":105}}`, integration.CodeMissingPermission, "administrators"},
		{"expired and not renewed", `{"success":false,"error":{"code":106}}`, integration.CodeUpstreamUnauthorized, ""},
		{"timed out session", `{"success":false,"error":{"code":107}}`, integration.CodeUpstreamUnauthorized, ""},
		{"unknown code", `{"success":false,"error":{"code":117}}`, integration.CodeUpstreamStatus, ""},
		{"no error member", `{"success":false}`, integration.CodeUpstreamStatus, ""},
		{"not JSON", `<html>Not DSM</html>`, integration.CodeInvalidResponse, ""},
		{"data is not an object", `{"success":true,"data":[1]}`, integration.CodeInvalidResponse, ""},
		{"over 1 MiB", `{"success":true,"data":{"pad":"` + strings.Repeat("a", 1<<20) + `"}}`, integration.CodeInvalidResponse, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.override = map[string]string{"SYNO.Core.System.Utilization": tt.body}
			res := r.fetch("synology.system")
			wantCode(t, res, tt.code)
			if tt.permission != "" && res.Error.Permission != tt.permission {
				t.Errorf("permission %q", res.Error.Permission)
			}
		})
	}
}

// M19d2 AC4: an expired session signs in once more and the request is repeated.
func TestExpiredSessionIsRenewedOnce(t *testing.T) {
	r := newRig(t)
	r.value("synology.system")
	r.f.mu.Lock()
	r.f.sid = "forgotten"
	r.f.mu.Unlock()
	r.advance(2 * time.Minute)
	r.value("synology.volumes")
	if n := r.f.count("login"); n != 2 {
		t.Fatalf("%d logins, want 2", n)
	}
}

// M19d2 AC8: the credential path.
func TestCredentialPath(t *testing.T) {
	t.Run("the password is only in the login body, to the bound origin", func(t *testing.T) {
		r := newRig(t)
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			t.Errorf("request to another origin: %s", req.URL)
		}))
		t.Cleanup(other.Close)
		r.value("synology.system")
		r.value("synology.volumes")
		if r.f.count("login") != 1 {
			t.Fatalf("%d logins", r.f.count("login"))
		}
		for i, q := range r.f.reqs {
			login := strings.Contains(q.body, "method=login")
			if strings.Contains(q.uri, password) || strings.Contains(q.cookie, password) || strings.Contains(q.token, password) {
				t.Errorf("request %d carries the password outside a body", i)
			}
			if !login && strings.Contains(q.body, password) {
				t.Errorf("request %d: the password is in a non-login body", i)
			}
			if login && (q.method != http.MethodPost || q.uri != "/webapi/entry.cgi") {
				t.Errorf("login %+v", q)
			}
			if !login && q.method == http.MethodGet && (q.cookie != "id="+r.f.sid || q.token != r.f.token) {
				t.Errorf("request %d lacks the session: %+v", i, q)
			}
			if strings.Contains(q.uri, r.f.sid) || strings.Contains(q.uri, r.f.token) {
				t.Errorf("session in a URL: %s", q.uri)
			}
		}
	})
	t.Run("a wrong password makes one login and no later fetch logs in", func(t *testing.T) {
		r := newRig(t)
		r.f.wrongPW = true
		wantCode(t, r.fetch("synology.system"), integration.CodeUpstreamUnauthorized)
		r.advance(10 * time.Minute)
		wantCode(t, r.fetch("synology.volumes"), integration.CodeUpstreamUnauthorized)
		if r.f.count("login") != 1 {
			t.Fatalf("%d logins, want 1", r.f.count("login"))
		}
		for _, q := range r.f.reqs {
			if q.method == http.MethodGet {
				t.Fatalf("a data request went out without a session: %+v", q)
			}
		}
	})
	t.Run("the values never carry the password, session or token", func(t *testing.T) {
		r := newRig(t)
		for _, typ := range []string{"synology.system", "synology.volumes"} {
			v := r.value(typ)
			all := string(v.Data)
			if v.Stat != nil {
				all += v.Stat.Value + v.Stat.Label
			}
			for _, s := range []string{password, r.f.sid, r.f.token} {
				if strings.Contains(all, s) {
					t.Errorf("%s value carries %q", typ, s)
				}
			}
		}
	})
}

// M19d2 AC2: the Test button.
func TestTestConnection(t *testing.T) {
	test := func(r *rig, pw string) *integration.ErrorInfo {
		secret := integration.Secret{Integration: "synology", Origin: r.conn.Origin, Value: pw}
		return r.fr.TestConnection(t.Context(), New(), r.conn, &r.spec, &secret)
	}
	t.Run("works with the password and signs out", func(t *testing.T) {
		r := newRig(t)
		if info := test(r, password); info != nil {
			t.Fatalf("%+v", info)
		}
		var utilization int
		for _, q := range r.f.reqs {
			if strings.Contains(q.uri, "SYNO.Core.System.Utilization") {
				utilization++
			}
		}
		if utilization != 1 {
			t.Fatalf("%d utilization calls, want 1", utilization)
		}
		for range 500 {
			if r.f.count("logout") == 1 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the Test did not sign its session out")
	})
	t.Run("a wrong password", func(t *testing.T) {
		if info := test(newRig(t), "wrong"); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("a 2FA account is a refusal", func(t *testing.T) {
		r := newRig(t)
		r.f.loginErr = 403
		if info := test(r, "wrong"); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("not DSM", func(t *testing.T) {
		r := newRig(t)
		r.f.files["SYNO.Core.System.Utilization"] = `{"hello":"world"}`
		if info := test(r, password); info == nil || info.Code == "" {
			t.Fatalf("%+v", info)
		}
	})
}
