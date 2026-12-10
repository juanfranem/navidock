package openmediavault

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	password   = "correct-horse-omv-password"
	cookieName = "X-OPENMEDIAVAULT-SESSIONID"
)

type request struct{ method, uri, body, cookie string }

// fake is an OpenMediaVault serving fixtures at /rpc.php.
type fake struct {
	mu       sync.Mutex
	n        int
	sid      string
	reqs     []request
	files    map[string]string // "service.method" to the body to answer
	override map[string]string // "service.method" to a raw body, whatever the session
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
	f.reqs = append(f.reqs, request{r.Method, r.URL.RequestURI(), string(raw), r.Header.Get("Cookie")})
	if r.URL.Path != "/rpc.php" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	var q struct {
		Service, Method string
		Params          map[string]any
	}
	_ = json.Unmarshal(raw, &q)
	key := q.Service + "." + q.Method
	switch key {
	case "session.login":
		if f.wrongPW || q.Params["password"] != password || q.Params["username"] != "navidock" {
			_, _ = io.WriteString(w, `{"response":{"authenticated":false,"username":"","permissions":{"role":"none"}},"error":null}`)
			return
		}
		f.n++
		f.sid = fmt.Sprintf("omv-sid-%d", f.n)
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: f.sid, Path: "/"})
		_, _ = io.WriteString(w, `{"response":{"authenticated":true,"username":"navidock"},"error":null}`)
		return
	case "session.logout":
		f.sid = ""
		_, _ = io.WriteString(w, `{"response":null,"error":null}`)
		return
	}
	if f.sid == "" || r.Header.Get("Cookie") != cookieName+"="+f.sid {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if body, ok := f.override[key]; ok {
		_, _ = io.WriteString(w, body)
		return
	}
	body, ok := f.files[key]
	if !ok {
		_, _ = io.WriteString(w, `{"response":null,"error":{"code":1,"message":"unknown","trace":"secret-trace"}}`)
		return
	}
	_, _ = io.WriteString(w, body)
}

func (f *fake) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	svc, m, _ := strings.Cut(key, ".")
	n := 0
	for _, q := range f.reqs {
		if strings.Contains(q.body, `"service":"`+svc+`"`) && strings.Contains(q.body, `"method":"`+m+`"`) {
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
		"system.getInformation":                      read(t, "information.json"),
		"filesystemmgmt.enumerateMountedFilesystems": read(t, "filesystems.json"),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("openmediavault")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"navidock"}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, conn: conn, spec: *m.Connection.Secret, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	src := secrets{"c1": {Integration: "openmediavault", Origin: conn.Origin, Value: password, Rev: "r1"}}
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
	m := New().Manifest()
	for _, c := range m.Cards {
		if c.Type == typ {
			if _, err := integration.CheckValueWith(c.View, c.Stat, *res.Value, m.I18n["en"]); err != nil {
				r.t.Fatalf("CheckValueWith: %v", err)
			}
		}
	}
	return *res.Value
}

func wantCode(t *testing.T, res integration.Result, code string) {
	t.Helper()
	if res.Error == nil || res.Error.Code != code {
		t.Fatalf("result %+v, want %s", res, code)
	}
}

// M19d2 AC5.
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, ok := reg.Integration("openmediavault")
	if !ok {
		t.Fatal("openmediavault is not registered")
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
}

// M19d2 AC6.
func TestSystem(t *testing.T) {
	type gauge struct {
		Items []struct {
			LabelKey string `json:"labelKey"`
			Percent  int64  `json:"percent"`
			Level    string `json:"level"`
		} `json:"items"`
		UpSince string `json:"upSince"`
	}
	for _, tt := range []struct {
		name, file string
		want       []string
		stat       string
		upSince    string
	}{
		{"normal load", "information.json", []string{"cpu:18:", "memory:40:"}, "18", "2026-12-06T07:56:56Z"},
		{"strings, bytes and high load", "information-high.json", []string{"cpu:97:error", "memory:86:warning"}, "97", "2026-12-07T09:59:00Z"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.files["system.getInformation"] = read(t, tt.file)
			v := r.value("openmediavault.system")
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
			if v.Stat == nil || v.Stat.Value != tt.stat {
				t.Fatalf("stat %+v, want %q", v.Stat, tt.stat)
			}
			if g.UpSince != tt.upSince {
				t.Fatalf("upSince %q, want %q", g.UpSince, tt.upSince)
			}
		})
	}
	t.Run("missing numbers mean no meter", func(t *testing.T) {
		r := newRig(t)
		r.f.files["system.getInformation"] = `{"response":{"hostname":"x"},"error":null}`
		v := r.value("openmediavault.system")
		if v.Stat != nil || !strings.Contains(string(v.Data), `"items":[]`) {
			t.Fatalf("%s %+v", v.Data, v.Stat)
		}
	})
}

// M19d2 AC6.
func TestFilesystems(t *testing.T) {
	r := newRig(t)
	v := r.value("openmediavault.filesystems")
	var d integration.StatusData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	type row struct {
		name, state string
		pct         int
	}
	want := []row{{"data", "ok", 75}, {"/dev/sdb1", "stopped", 0}, {"gone", "error", -1}, {"busy", "warning", 50}, {"odd", "unknown", -1}}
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
	if v.Stat == nil || v.Stat.Value != "4/5" {
		t.Fatalf("stat %+v", v.Stat)
	}
	t.Run("at most 50 rows", func(t *testing.T) {
		var items []string
		for i := range 60 {
			items = append(items, fmt.Sprintf(`{"devicefile":"/dev/x%d","mounted":true,"status":1}`, i))
		}
		r := newRig(t)
		r.f.files["filesystemmgmt.enumerateMountedFilesystems"] = `{"response":[` + strings.Join(items, ",") + `],"error":null}`
		v := r.value("openmediavault.filesystems")
		var d integration.StatusData
		_ = json.Unmarshal(v.Data, &d)
		if len(d.Items) != 50 {
			t.Fatalf("%d rows", len(d.Items))
		}
	})
}

// M19d2 AC7: errors.
func TestErrors(t *testing.T) {
	for _, tt := range []struct {
		name, body, code string
	}{
		{"rpc error", `{"response":null,"error":{"code":5000,"message":"secret-message","trace":"secret-trace"}}`, integration.CodeUpstreamStatus},
		{"no response member", `{"error":null}`, integration.CodeInvalidResponse},
		{"not JSON", `<html>Not OMV</html>`, integration.CodeInvalidResponse},
		{"response of the wrong shape", `{"response":"text","error":null}`, integration.CodeInvalidResponse},
		{"over 1 MiB", `{"response":{"pad":"` + strings.Repeat("a", 1<<20) + `"},"error":null}`, integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.override = map[string]string{"system.getInformation": tt.body}
			res := r.fetch("openmediavault.system")
			wantCode(t, res, tt.code)
			if s := fmt.Sprint(res.Error); strings.Contains(s, "secret-") {
				t.Errorf("the RPC message reached the error: %s", s)
			}
		})
	}
}

// M19d2 AC7: a 401 signs in once more and repeats the request.
func TestExpiredSessionIsRenewedOnce(t *testing.T) {
	r := newRig(t)
	r.value("openmediavault.system")
	r.f.mu.Lock()
	r.f.sid = "forgotten"
	r.f.mu.Unlock()
	r.advance(2 * time.Minute)
	r.value("openmediavault.filesystems")
	if n := r.f.count("session.login"); n != 2 {
		t.Fatalf("%d logins, want 2", n)
	}
}

// M19d2 AC8: the credential path.
func TestCredentialPath(t *testing.T) {
	t.Run("the password is only in the login body, to the bound origin", func(t *testing.T) {
		r := newRig(t)
		r.value("openmediavault.system")
		r.value("openmediavault.filesystems")
		if r.f.count("session.login") != 1 {
			t.Fatalf("%d logins", r.f.count("session.login"))
		}
		for i, q := range r.f.reqs {
			login := strings.Contains(q.body, `"method":"login"`)
			if strings.Contains(q.uri, password) || strings.Contains(q.cookie, password) {
				t.Errorf("request %d carries the password outside a body", i)
			}
			if !login && strings.Contains(q.body, password) {
				t.Errorf("request %d: the password is in a non-login body", i)
			}
			if strings.Contains(q.uri, r.f.sid) {
				t.Errorf("session in a URL: %s", q.uri)
			}
			if !login && q.cookie != cookieName+"="+r.f.sid {
				t.Errorf("request %d lacks the session: %+v", i, q)
			}
		}
	})
	t.Run("a wrong password makes one login and no later fetch logs in", func(t *testing.T) {
		r := newRig(t)
		r.f.wrongPW = true
		wantCode(t, r.fetch("openmediavault.system"), integration.CodeUpstreamUnauthorized)
		r.advance(10 * time.Minute)
		wantCode(t, r.fetch("openmediavault.filesystems"), integration.CodeUpstreamUnauthorized)
		if r.f.count("session.login") != 1 {
			t.Fatalf("%d logins, want 1", r.f.count("session.login"))
		}
		if r.f.count("system.getInformation")+r.f.count("filesystemmgmt.enumerateMountedFilesystems") != 0 {
			t.Fatal("a data request went out without a session")
		}
	})
	t.Run("the values never carry the password or the session", func(t *testing.T) {
		r := newRig(t)
		for _, typ := range []string{"openmediavault.system", "openmediavault.filesystems"} {
			v := r.value(typ)
			all := string(v.Data)
			if v.Stat != nil {
				all += v.Stat.Value + v.Stat.Label
			}
			for _, s := range []string{password, r.f.sid} {
				if strings.Contains(all, s) {
					t.Errorf("%s value carries %q", typ, s)
				}
			}
		}
	})
}

// M19d2 AC5: the Test button.
func TestTestConnection(t *testing.T) {
	test := func(r *rig, pw string) *integration.ErrorInfo {
		secret := integration.Secret{Integration: "openmediavault", Origin: r.conn.Origin, Value: pw}
		return r.fr.TestConnection(t.Context(), New(), r.conn, &r.spec, &secret)
	}
	t.Run("works with the password and signs out", func(t *testing.T) {
		r := newRig(t)
		if info := test(r, password); info != nil {
			t.Fatalf("%+v", info)
		}
		if n := r.f.count("system.getInformation"); n != 1 {
			t.Fatalf("%d information calls, want 1", n)
		}
		for range 500 {
			if r.f.count("session.logout") == 1 {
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
	t.Run("not OpenMediaVault", func(t *testing.T) {
		r := newRig(t)
		r.f.files["system.getInformation"] = `{"hello":"world"}`
		if info := test(r, password); info == nil || info.Code == "" {
			t.Fatalf("%+v", info)
		}
	})
}
