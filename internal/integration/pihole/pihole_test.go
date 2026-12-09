package pihole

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

const password = "correct-horse-app-password"

// fake is a Pi-hole v6 serving the fixtures behind a JSON login.
type fake struct {
	mu      sync.Mutex
	logins  int
	logouts int
	methods []string // every request except the login and the logout
	paths   []string
	sid     string
	files   map[string]string // API path (after /api/) to the fixture or raw JSON
	status  map[string]int    // API path to a status to answer instead
	wrongPW bool
	posts   []post // every POST except the login
}

// post is one write the fake received.
type post struct{ path, body, contentType string }

// fixture is read under another name inside tests that decode series.
func fixture(t *testing.T, name string) string { return read(t, name) }

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/api/auth" && r.Method == http.MethodPost {
		f.logins++
		raw, _ := io.ReadAll(r.Body)
		var in map[string]string
		if f.wrongPW || json.Unmarshal(raw, &in) != nil || in["password"] != password {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, f.files["auth-wrong"])
			return
		}
		f.sid = "sid-from-pihole-" + fmt.Sprint(f.logins)
		_, _ = fmt.Fprintf(w, `{"session":{"valid":true,"sid":%q,"validity":300}}`, f.sid)
		return
	}
	if r.URL.Path == "/api/auth" && r.Method == http.MethodDelete {
		f.logouts++
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f.methods = append(f.methods, r.Method)
	f.paths = append(f.paths, r.URL.Path)
	if f.sid == "" || r.Header.Get("X-FTL-SID") != f.sid {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"key":"unauthorized","message":"Unauthorized","hint":null}}`)
		return
	}
	if r.Method == http.MethodPost {
		raw, _ := io.ReadAll(r.Body)
		f.posts = append(f.posts, post{path: r.URL.Path, body: string(raw), contentType: r.Header.Get("Content-Type")})
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/")
	if st := f.status[name]; st != 0 {
		w.WriteHeader(st)
		return
	}
	body, ok := f.files[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = io.WriteString(w, body)
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	conn integration.Connection
	src  secrets
	spec integration.SecretSpec
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f := &fake{files: map[string]string{
		"stats/summary": read(t, "summary.json"),
		"dns/blocking":  read(t, "blocking-enabled.json"),
		"history":       read(t, "history.json"),
		"auth-wrong":    read(t, "auth-wrong.json"),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("pihole")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, conn: conn, spec: *m.Connection.Secret}
	r.src = secrets{"c1": {Integration: "pihole", Origin: conn.Origin, Value: password, Rev: "r1"}}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return now },
	})
	return r
}

func (r *rig) fetch(typ, options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Start(card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

func (r *rig) value(typ, options string) json.RawMessage {
	r.t.Helper()
	res := r.fetch(typ, options)
	if res.Error != nil || res.Value == nil {
		r.t.Fatalf("result %+v", res)
	}
	return res.Value.Data
}

func wantCode(t *testing.T, res integration.Result, code string) {
	t.Helper()
	if res.Error == nil || res.Error.Code != code {
		t.Fatalf("result %+v, want %s", res, code)
	}
}

// M14b1 AC4: the manifest.
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, ok := reg.Integration("pihole")
	if !ok {
		t.Fatal("pihole is not registered")
	}
	if m.Private {
		t.Error("the integration is private: it shows aggregate numbers only")
	}
	c := m.Connection
	if !c.InsecureTLS || c.URLField != "url" || c.Secret == nil || !c.Secret.Optional || c.Secret.UserField != "" {
		t.Errorf("connection %+v", c)
	}
	want := integration.SessionSpec{
		Login:   integration.SessionLogin{Path: "/api/auth", Body: "json", Password: "password"},
		Value:   integration.SessionValue{From: "json", Pointer: "/session/sid"},
		Send:    integration.SessionSend{In: "header", Name: "X-FTL-SID"},
		Expired: []int{401},
		Logout:  &integration.SessionLogout{Path: "/api/auth"},
	}
	got := *c.Secret.Session
	if fmt.Sprint(got.Login, got.Value, got.Send, got.Expired, *got.Logout) != fmt.Sprint(want.Login, want.Value, want.Send, want.Expired, *want.Logout) {
		t.Errorf("session %+v", got)
	}
	if len(m.Cards) != 3 || m.Cards[0].View != "counts" || m.Cards[1].View != "gauge" || m.Cards[2].View != "chart" {
		t.Errorf("cards %+v", m.Cards)
	}
	for _, loc := range []string{"en", "es"} {
		if len(m.I18n[loc]) == 0 || len(m.I18n[loc]) != len(m.I18n["en"]) {
			t.Errorf("texts of %s differ from en", loc)
		}
	}
}

// M14b1 AC5.
func TestSummary(t *testing.T) {
	r := newRig(t)
	res := r.fetch("pihole.summary", `{}`)
	if res.Error != nil {
		t.Fatalf("%+v", res.Error)
	}
	var d integration.CountsData
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	type kv struct {
		key string
		n   int64
		url string
	}
	var got []kv
	for _, it := range d.Items {
		got = append(got, kv{it.LabelKey, it.Value, it.URL})
	}
	base := r.srv.URL
	want := []kv{
		{"queries", 18342, base + "/admin/queries"}, {"blocked", 4021, base + "/admin/queries"},
		{"cached", 5556, base + "/admin/"}, {"forwarded", 8765, base + "/admin/"},
		{"domains", 1893, base + "/admin/"}, {"clients", 14, base + "/admin/"},
		{"blocklist", 1284563, base + "/admin/"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("items %v\nwant %v", got, want)
	}
	if s := res.Value.Stat; s == nil || s.Value != "21.9" || s.Unit != "%" || s.Label != "" {
		t.Fatalf("stat %+v", s)
	}
	checkValue(t, "pihole.summary", *res.Value)
}

func TestSummaryLeavesOutWhatIsMissing(t *testing.T) {
	r := newRig(t)
	r.f.files["stats/summary"] = read(t, "summary-partial.json")
	res := r.fetch("pihole.summary", `{}`)
	if res.Error != nil {
		t.Fatalf("%+v", res.Error)
	}
	var d integration.CountsData
	_ = json.Unmarshal(res.Value.Data, &d)
	var keys []string
	for _, it := range d.Items {
		keys = append(keys, it.LabelKey)
	}
	if fmt.Sprint(keys) != "[queries cached clients]" {
		t.Fatalf("items %v: a missing, null or negative number must be left out", keys)
	}
	if s := res.Value.Stat; s == nil || s.Value != "0.0" {
		t.Fatalf("stat %+v", res.Value.Stat)
	}
	checkValue(t, "pihole.summary", *res.Value)
}

// M14b1 AC6.
func TestBlocked(t *testing.T) {
	for _, tt := range []struct {
		name, file, summary, key, level string
	}{
		{"enabled", "blocking-enabled.json", "", "blocked", ""},
		{"disabled", "blocking-disabled.json", "", "blockedOff", "warning"},
		{"failed", "blocking-failed.json", "", "blockedFailed", "error"},
		{"unknown", "", `{"blocking":"unknown","timer":null}`, "blocked", ""},
		{"something new", "", `{"blocking":"paused-by-the-moon"}`, "blocked", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.file != "" {
				r.f.files["dns/blocking"] = read(t, tt.file)
			} else {
				r.f.files["dns/blocking"] = tt.summary
			}
			res := r.fetch("pihole.blocked", `{}`)
			if res.Error != nil {
				t.Fatalf("%+v", res.Error)
			}
			var d integration.GaugeData
			if err := json.Unmarshal(res.Value.Data, &d); err != nil || len(d.Items) != 1 {
				t.Fatalf("data %s: %v", res.Value.Data, err)
			}
			it := d.Items[0]
			if it.LabelKey != tt.key || it.Level != tt.level || it.Percent != 22 || it.Value == nil || *it.Value != 21.9 || it.Unit != "%" {
				t.Fatalf("item %+v", it)
			}
			checkValue(t, "pihole.blocked", *res.Value)
		})
	}
}

func TestBlockedPercentIsRoundedAndClamped(t *testing.T) {
	for _, tt := range []struct {
		percent string
		want    int64
	}{
		{"0", 0}, {"0.4", 0}, {"0.5", 1}, {"99.6", 100}, {"100", 100}, {"130.5", 100}, {"-4", 0},
	} {
		t.Run(tt.percent, func(t *testing.T) {
			r := newRig(t)
			r.f.files["stats/summary"] = `{"queries":{"total":10,"percent_blocked":` + tt.percent + `}}`
			var d integration.GaugeData
			if err := json.Unmarshal(r.value("pihole.blocked", `{}`), &d); err != nil || d.Items[0].Percent != tt.want {
				t.Fatalf("%+v %v, want %d", d, err, tt.want)
			}
		})
	}
}

func TestBlockedNeedsBothRequests(t *testing.T) {
	r := newRig(t)
	r.f.status = map[string]int{"dns/blocking": 500}
	wantCode(t, r.fetch("pihole.blocked", `{}`), integration.CodeUpstreamStatus)
	r = newRig(t)
	r.f.files["stats/summary"] = `{"queries":{"total":10}}`
	wantCode(t, r.fetch("pihole.blocked", `{}`), integration.CodeInvalidResponse)
	r = newRig(t)
	r.f.files["dns/blocking"] = `{"timer":null}`
	wantCode(t, r.fetch("pihole.blocked", `{}`), integration.CodeInvalidResponse)
}

// M14b1 AC7.
func TestActivity(t *testing.T) {
	type series struct {
		LabelKey string
		Min      *float64
		Points   []struct {
			T string
			V *float64
		}
	}
	read := func(t *testing.T, raw json.RawMessage) []series {
		t.Helper()
		var d struct{ Series []series }
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		return d.Series
	}
	for _, tt := range []struct {
		options string
		keys    []string
	}{
		{`{}`, []string{"queries", "blocked"}},
		{`{"series":"both"}`, []string{"queries", "blocked"}},
		{`{"series":"total"}`, []string{"queries"}},
		{`{"series":"blocked"}`, []string{"blocked"}},
	} {
		t.Run(tt.options, func(t *testing.T) {
			r := newRig(t)
			raw := r.value("pihole.activity", tt.options)
			got := read(t, raw)
			var keys []string
			for _, s := range got {
				keys = append(keys, s.LabelKey)
				if len(s.Points) != 144 {
					t.Fatalf("series %s: %d points", s.LabelKey, len(s.Points))
				}
			}
			if fmt.Sprint(keys) != fmt.Sprint(tt.keys) {
				t.Fatalf("series %v, want %v", keys, tt.keys)
			}
			first := got[0].Points[0]
			if first.T != "2025-12-08T08:00:00Z" || first.V == nil || *first.V != map[string]float64{"queries": 200, "blocked": 40}[got[0].LabelKey] {
				t.Fatalf("first point %+v", first)
			}
			if last := got[0].Points[143].T; last != "2025-12-09T07:50:00Z" {
				t.Fatalf("last point %s", last)
			}
			checkValue(t, "pihole.activity", integration.Value{Data: raw})
		})
	}
	t.Run("bad rows are dropped and the rest is oldest first", func(t *testing.T) {
		r := newRig(t)
		r.f.files["history"] = fixture(t, "history-bad-rows.json")
		got := read(t, r.value("pihole.activity", `{}`))
		var times []string
		for _, p := range got[0].Points {
			times = append(times, p.T)
		}
		if fmt.Sprint(times) != "[2025-12-08T08:00:00Z 2025-12-08T08:10:00Z 2025-12-08T08:40:00Z]" {
			t.Fatalf("times %v", times)
		}
	})
	t.Run("only the rows of the chosen series count", func(t *testing.T) {
		r := newRig(t)
		r.f.files["history"] = fixture(t, "history-bad-rows.json")
		if n := len(read(t, r.value("pihole.activity", `{"series":"total"}`))[0].Points); n != 4 {
			t.Fatalf("total: %d points, want 4", n)
		}
		if n := len(read(t, r.value("pihole.activity", `{"series":"blocked"}`))[0].Points); n != 4 {
			t.Fatalf("blocked: %d points, want 4", n)
		}
	})
	t.Run("the newest 150 are kept", func(t *testing.T) {
		r := newRig(t)
		var rows []string
		for i := range 200 {
			rows = append(rows, fmt.Sprintf(`{"timestamp":%d,"total":%d,"blocked":1}`, 1765180800+i*600, i))
		}
		r.f.files["history"] = `{"history":[` + strings.Join(rows, ",") + `]}`
		got := read(t, r.value("pihole.activity", `{"series":"total"}`))
		if n := len(got[0].Points); n != integration.MaxChartPoints || *got[0].Points[0].V != 50 || *got[0].Points[149].V != 199 {
			t.Fatalf("%d points, first %v", n, *got[0].Points[0].V)
		}
	})
	t.Run("an empty history is a chart without points", func(t *testing.T) {
		r := newRig(t)
		r.f.files["history"] = `{"history":[]}`
		res := r.fetch("pihole.activity", `{}`)
		if res.Error != nil {
			t.Fatalf("%+v", res.Error)
		}
	})
	t.Run("a bad option is refused", func(t *testing.T) {
		r := newRig(t)
		res := r.fetch("pihole.activity", `{"series":"all"}`)
		if res.Error == nil {
			t.Fatal("accepted")
		}
	})
}

// M14b1 AC8.
func TestErrors(t *testing.T) {
	t.Run("a wrong password is upstream_unauthorized, and it is not tried again", func(t *testing.T) {
		r := newRig(t)
		r.f.wrongPW = true
		wantCode(t, r.fetch("pihole.summary", `{}`), integration.CodeUpstreamUnauthorized)
		wantCode(t, r.fetch("pihole.blocked", `{}`), integration.CodeUpstreamUnauthorized)
		if r.f.logins != 1 {
			t.Fatalf("%d logins, want 1", r.f.logins)
		}
	})
	t.Run("no secret on a Pi-hole with a password", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		wantCode(t, r.fetch("pihole.summary", `{}`), integration.CodeUpstreamUnauthorized)
		if r.f.logins != 0 {
			t.Fatal("a login without a secret")
		}
	})
	for _, tt := range []struct {
		name, code string
		status     int
		body       string
	}{
		{"404 (/admin typed, or Pi-hole v5)", integration.CodeUpstreamStatus, 404, ""},
		{"503", integration.CodeUpstreamStatus, 503, ""},
		{"429", integration.CodeUpstreamRateLimited, 429, ""},
		{"not JSON", integration.CodeInvalidResponse, 0, "<html>nope</html>"},
		{"no queries", integration.CodeInvalidResponse, 0, `{"took":0.1}`},
		{"queries is a number", integration.CodeInvalidResponse, 0, `{"queries":5}`},
		{"over 1 MiB", integration.CodeInvalidResponse, 0, `{"queries":{"total":1},"pad":"` + strings.Repeat("x", 1<<20) + `"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.status != 0 {
				r.f.status = map[string]int{"stats/summary": tt.status}
			} else {
				r.f.files["stats/summary"] = tt.body
			}
			wantCode(t, r.fetch("pihole.summary", `{}`), tt.code)
		})
	}
	t.Run("no history array", func(t *testing.T) {
		r := newRig(t)
		r.f.files["history"] = `{"took":1}`
		wantCode(t, r.fetch("pihole.activity", `{}`), integration.CodeInvalidResponse)
	})
	t.Run("no usable count", func(t *testing.T) {
		r := newRig(t)
		r.f.files["stats/summary"] = `{"queries":{"total":-1}}`
		wantCode(t, r.fetch("pihole.summary", `{}`), integration.CodeInvalidResponse)
	})
	t.Run("every data request is a GET, and the session is the only credential", func(t *testing.T) {
		r := newRig(t)
		for _, c := range []string{"pihole.summary", "pihole.blocked", "pihole.activity"} {
			if res := r.fetch(c, `{}`); res.Error != nil {
				t.Fatalf("%s: %+v", c, res.Error)
			}
		}
		for i, m := range r.f.methods {
			if m != http.MethodGet {
				t.Errorf("request %d (%s) was a %s", i, r.f.paths[i], m)
			}
		}
		if r.f.logins != 1 || len(r.f.methods) != 4 {
			t.Fatalf("%d logins, %d data requests, want 1 and 4", r.f.logins, len(r.f.methods))
		}
	})
}

// A sub-path of the address is kept for the data requests and the links.
func TestSubPath(t *testing.T) {
	r := newRig(t)
	proxy := httptest.NewServer(http.StripPrefix("/pi", r.f))
	t.Cleanup(proxy.Close)
	m, _, _ := mustRegistry(t).Integration("pihole")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, proxy.URL+"/pi/")), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r.conn = conn
	r.src["c1"] = integration.Secret{Integration: "pihole", Origin: conn.Origin, Value: password, Rev: "r1"}
	res := r.fetch("pihole.summary", `{}`)
	if res.Error != nil {
		t.Fatalf("%+v", res.Error)
	}
	var d integration.CountsData
	_ = json.Unmarshal(res.Value.Data, &d)
	if got := d.Items[2].URL; got != proxy.URL+"/pi/admin/" {
		t.Fatalf("link %q", got)
	}
}

func mustRegistry(t *testing.T) *integration.Registry {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// M14b1 AC4/AC8: the Test button.
func TestTestConnection(t *testing.T) {
	test := func(r *rig, pw string) *integration.ErrorInfo {
		secret := integration.Secret{Integration: "pihole", Origin: r.conn.Origin, Value: pw}
		return r.fr.TestConnection(t.Context(), New(), r.conn, &r.spec, &secret)
	}
	t.Run("works with the password, and signs out", func(t *testing.T) {
		r := newRig(t)
		if info := test(r, password); info != nil {
			t.Fatalf("%+v", info)
		}
		if len(r.f.paths) != 1 || r.f.paths[0] != "/api/stats/summary" {
			t.Fatalf("paths %v", r.f.paths)
		}
		for range 500 {
			r.f.mu.Lock()
			n := r.f.logouts
			r.f.mu.Unlock()
			if n == 1 {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the Test did not sign its session out")
	})
	t.Run("a wrong password", func(t *testing.T) {
		r := newRig(t)
		if info := test(r, "wrong"); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("not Pi-hole", func(t *testing.T) {
		r := newRig(t)
		r.f.files["stats/summary"] = `{"hello":"world"}`
		if info := test(r, password); info == nil || info.Code != integration.CodeInvalidResponse {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("404", func(t *testing.T) {
		r := newRig(t)
		r.f.status = map[string]int{"stats/summary": 404}
		if info := test(r, password); info == nil || info.Code != integration.CodeUpstreamStatus {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("no password on Pi-hole: no secret, no login", func(t *testing.T) {
		r := newRig(t)
		r.f.sid = "open"
		r.f.files["stats/summary"] = read(t, "summary.json")
		// A Pi-hole without a password lets requests in bare.
		open := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, read(t, "summary.json"))
		}))
		t.Cleanup(open.Close)
		m, _, _ := mustRegistry(t).Integration("pihole")
		conn, err := integration.ResolveConnection(m.Connection, "c2", json.RawMessage(fmt.Sprintf(`{"url":%q}`, open.URL)), false)
		if err != nil {
			t.Fatal(err)
		}
		if info := r.fr.TestConnection(t.Context(), New(), conn, &r.spec, nil); info != nil {
			t.Fatalf("%+v", info)
		}
	})
}

func checkValue(t *testing.T, typ string, v integration.Value) {
	t.Helper()
	for _, c := range New().Manifest().Cards {
		if c.Type == typ {
			if _, err := integration.CheckValueWith(c.View, c.Stat, v, New().Manifest().I18n["en"]); err != nil {
				t.Fatalf("CheckValueWith: %v", err)
			}
			return
		}
	}
	t.Fatalf("no card %s", typ)
}
