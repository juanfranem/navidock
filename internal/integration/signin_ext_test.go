package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Threat tests of ADR 0062 for the shapes of ADR 0081: a form login with
// constants whose answer is always "200" (DSM-like) and a nested JSON login
// (OpenMediaVault-like). The fakes only follow the public shape of the
// requests; nothing leaves the process.

const extPassword = "ext-pass-word-1"

type extCall struct {
	method, path, contentType, body, cookie, token string
}

// extServer is a fake service. json = false is the form/constants shape.
type extServer struct {
	mu    sync.Mutex
	json  bool
	pass  string
	n     int
	sid   string
	token string
	calls []extCall
	// loginCode is the "error.code" of a refused login (form shape).
	loginCode int
	// dataCode, when not 0, makes every data call answer 200 with that error code.
	dataCode int
	// stolenToken makes data answers carry a data.synotoken to be ignored.
	stolenToken bool
	// bigData makes data answers larger than the body check reads.
	bigData bool
	// bigExpired makes data answers carry an expired code inside a body over
	// the 64 KiB the check reads.
	bigExpired bool
}

func newExtServer(t *testing.T, jsonShape bool) (*extServer, *httptest.Server) {
	t.Helper()
	e := &extServer{json: jsonShape, pass: extPassword, loginCode: 400}
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return e, srv
}

func (e *extServer) cookieName() string {
	if e.json {
		return "X-OPENMEDIAVAULT-SESSIONID"
	}
	return "id"
}

func (e *extServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	defer e.mu.Unlock()
	c := extCall{method: r.Method, path: r.URL.RequestURI(), contentType: r.Header.Get("Content-Type"),
		body: string(raw), cookie: r.Header.Get("Cookie"), token: r.Header.Get("X-SYNO-TOKEN")}
	e.calls = append(e.calls, c)
	isPost := r.Method == http.MethodPost
	switch {
	case isPost && e.json && strings.Contains(c.body, `"method":"login"`):
		e.loginJSON(w, c)
	case isPost && e.json && strings.Contains(c.body, `"method":"logout"`):
		e.sid = ""
		_, _ = io.WriteString(w, `{"response":null,"error":null}`)
	case isPost && !e.json && strings.Contains(c.body, "method=login"):
		e.loginForm(w, c)
	case isPost && !e.json && strings.Contains(c.body, "method=logout"):
		e.sid = ""
		_, _ = io.WriteString(w, `{"success":true}`)
	default:
		e.data(w, c)
	}
}

func (e *extServer) loginJSON(w http.ResponseWriter, c extCall) {
	var in struct {
		Params map[string]string `json:"params"`
	}
	if json.Unmarshal([]byte(c.body), &in) != nil || in.Params["password"] != e.pass {
		_, _ = io.WriteString(w, `{"response":{"authenticated":false,"permissions":{}},"error":null}`)
		return
	}
	e.n++
	e.sid = fmt.Sprintf("omv-sid-%d", e.n)
	http.SetCookie(w, &http.Cookie{Name: e.cookieName(), Value: e.sid, Path: "/"})
	_, _ = io.WriteString(w, `{"response":{"authenticated":true},"error":null}`)
}

func (e *extServer) loginForm(w http.ResponseWriter, c extCall) {
	form, _ := url.ParseQuery(c.body)
	if form.Get("passwd") != e.pass {
		_, _ = fmt.Fprintf(w, `{"success":false,"error":{"code":%d}}`, e.loginCode)
		return
	}
	e.n++
	e.sid = fmt.Sprintf("dsm-sid-%d", e.n)
	e.token = fmt.Sprintf("dsm-token-%d", e.n)
	http.SetCookie(w, &http.Cookie{Name: e.cookieName(), Value: e.sid, Path: "/"})
	_, _ = fmt.Fprintf(w, `{"success":true,"data":{"sid":%q,"synotoken":%q}}`, e.sid, e.token)
}

func (e *extServer) data(w http.ResponseWriter, c extCall) {
	okCookie := e.sid != "" && c.cookie == e.cookieName()+"="+e.sid
	if e.json {
		if !okCookie {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"response":{"hostname":"nas"},"error":null}`)
		return
	}
	if e.bigExpired {
		_, _ = fmt.Fprintf(w, `{"success":false,"error":{"code":119},"pad":"%s"}`, strings.Repeat("a", 100<<10))
		return
	}
	if e.dataCode != 0 || !okCookie || c.token != e.token {
		code := e.dataCode
		if code == 0 {
			code = 119
		}
		_, _ = fmt.Fprintf(w, `{"success":false,"error":{"code":%d}}`, code)
		return
	}
	if e.bigData {
		_, _ = fmt.Fprintf(w, `{"success":true,"data":{"pad":"%s"}}`, strings.Repeat("a", 1<<20))
		return
	}
	extra := ""
	if e.stolenToken {
		extra = `,"synotoken":"stolen-token"`
	}
	_, _ = fmt.Fprintf(w, `{"success":true,"data":{"cpu":1%s}}`, extra)
}

func (e *extServer) count(pred func(extCall) bool) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, c := range e.calls {
		if pred(c) {
			n++
		}
	}
	return n
}

func (e *extServer) logins() int {
	return e.count(func(c extCall) bool {
		return strings.Contains(c.body, "method=login") || strings.Contains(c.body, `"method":"login"`)
	})
}

func (e *extServer) logouts() int {
	return e.count(func(c extCall) bool {
		return strings.Contains(c.body, "method=logout") || strings.Contains(c.body, `"method":"logout"`)
	})
}

func (e *extServer) datas() []extCall {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []extCall
	for _, c := range e.calls {
		if c.method == http.MethodGet || !strings.Contains(c.body, "method") {
			out = append(out, c)
		}
	}
	return out
}

// newExtRig is a fetcher whose connection signs in with spec. Fetch asks for
// the data path; lastBody holds the answer body the integration saw.
func newExtRig(t *testing.T, spec *SessionSpec, srvURL string, other string) (*rig, *atomicString) {
	t.Helper()
	r := &rig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}}
	last := &atomicString{}
	m := extManifest(spec)
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"admin"}`, srvURL)), false)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: extPassword, Rev: "r1"}}
	fetch := func(ctx context.Context, card Card, env Env) (Value, error) {
		target := strings.TrimRight(card.Connection.URL, "/") + "/data?x=1"
		if other != "" && card.Options != nil && strings.Contains(string(card.Options), `"other":true`) {
			target = other + "/data"
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return Value{}, err
		}
		resp, err := env.HTTP.Do(req)
		if err != nil {
			return Value{}, err
		}
		if req.Header.Get("Cookie") != "" || req.Header.Get("X-SYNO-TOKEN") != "" ||
			resp.Request.Header.Get("Cookie") != "" || resp.Request.Header.Get("X-SYNO-TOKEN") != "" ||
			len(resp.Header.Values("Set-Cookie")) > 0 {
			_ = resp.Body.Close()
			return Value{}, invalidValue("the session reached the integration")
		}
		body, err := ReadBody(resp, 2<<20)
		if err != nil {
			return Value{}, err
		}
		last.set(string(body))
		if err := StatusError(resp.StatusCode); err != nil {
			return Value{}, err
		}
		return listValue("ok"), nil
	}
	reg, err := NewRegistry(connFake{m: m, fetch: fetch})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return r, last
}

type atomicString struct {
	mu sync.Mutex
	s  string
}

func (a *atomicString) set(s string) { a.mu.Lock(); a.s = s; a.mu.Unlock() }
func (a *atomicString) get() string  { a.mu.Lock(); defer a.mu.Unlock(); return a.s }

// M19d2 AC1: login with constants, token header and cookie, form shape.
func TestExtFormLoginConstantsAndHeaders(t *testing.T) {
	e, srv := newExtServer(t, false)
	r, _ := newExtRig(t, formExtSession(), srv.URL, "")
	r.mustOK(1)
	r.mustOK(2)
	if e.logins() != 1 {
		t.Fatalf("%d logins, want 1", e.logins())
	}
	login := e.calls[0]
	form, _ := url.ParseQuery(login.body)
	want := map[string]string{"api": "SYNO.API.Auth", "version": "6", "method": "login", "format": "cookie",
		"enable_syno_token": "yes", "account": "admin", "passwd": extPassword}
	if login.contentType != "application/x-www-form-urlencoded" || len(form) != len(want) {
		t.Fatalf("login %+v", login)
	}
	for k, v := range want {
		if form.Get(k) != v {
			t.Errorf("form %s = %q, want %q", k, form.Get(k), v)
		}
	}
	d := e.datas()
	if len(d) != 2 {
		t.Fatalf("%d data calls", len(d))
	}
	for _, c := range d {
		if c.cookie != "id="+e.sid || c.token != e.token {
			t.Errorf("data call carried cookie %q token %q", c.cookie, c.token)
		}
		if strings.Contains(c.path, e.sid) || strings.Contains(c.path, e.token) || strings.Contains(c.path, extPassword) {
			t.Errorf("secret in the URL %s", c.path)
		}
		if strings.Contains(c.body, extPassword) {
			t.Error("password in a data call")
		}
	}
}

// The nested JSON login holds exactly the constants and the nest.
func TestExtJSONLoginBody(t *testing.T) {
	e, srv := newExtServer(t, true)
	r, _ := newExtRig(t, jsonExtSession(), srv.URL, "")
	r.mustOK(1)
	want := `{"method":"login","params":{"password":"` + extPassword + `","username":"admin"},"service":"session"}`
	if got := e.calls[0]; got.contentType != "application/json" || got.body != want {
		t.Fatalf("login %+v, want body %s", got, want)
	}
	if d := e.datas(); len(d) != 1 || d[0].cookie != "X-OPENMEDIAVAULT-SESSIONID="+e.sid {
		t.Fatalf("data calls %+v", d)
	}
}

// Success needs the status and the pointer: a "200" with a refusal in the body
// closes the gate (a body 400 code, or authenticated:false).
func TestExtRefusalClosesTheGate(t *testing.T) {
	for _, jsonShape := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%v", jsonShape), func(t *testing.T) {
			e, srv := newExtServer(t, jsonShape)
			spec := formExtSession()
			if jsonShape {
				spec = jsonExtSession()
			}
			r, _ := newExtRig(t, spec, srv.URL, "")
			e.pass = "another-password"
			wantCode(t, r.run(1), CodeUpstreamUnauthorized)
			r.clk.add(10 * time.Minute)
			wantCode(t, r.run(2), CodeUpstreamUnauthorized)
			if e.logins() != 1 || len(e.datas()) != 0 {
				t.Fatalf("%d logins and %d data calls, want 1 and 0", e.logins(), len(e.datas()))
			}
		})
	}
}

// A "200" with an expired code signs in once and repeats the request once; a
// code that stays is returned to the integration as it is.
func TestExtExpiredBodyCode(t *testing.T) {
	for _, code := range []int{106, 107, 119} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			e, srv := newExtServer(t, false)
			r, _ := newExtRig(t, formExtSession(), srv.URL, "")
			r.mustOK(1)
			e.mu.Lock()
			e.sid = "" // DSM forgot the session
			e.mu.Unlock()
			r.clk.add(2 * time.Minute)
			r.mustOK(2)
			if e.logins() != 2 {
				t.Fatalf("%d logins, want 2", e.logins())
			}
			e.mu.Lock()
			e.dataCode = code
			e.mu.Unlock()
			r.clk.add(2 * time.Minute)
			res := r.run(3)
			if res.Error != nil {
				t.Fatalf("an expired code left in the answer is the integration's to map: %+v", res.Error)
			}
			if e.logins() != 3 {
				t.Fatalf("%d logins, want 3 (one re-login, one retry)", e.logins())
			}
			r.fr.signIns.waitLogouts()
			if e.logouts() != 0 {
				t.Fatalf("%d logouts after expired answers", e.logouts())
			}
		})
	}
}

// Another code (105, permission) and a large body reach the integration as they are.
func TestExtOtherBodiesPassThrough(t *testing.T) {
	e, srv := newExtServer(t, false)
	r, last := newExtRig(t, formExtSession(), srv.URL, "")
	r.mustOK(1)
	e.mu.Lock()
	e.dataCode = 105
	e.mu.Unlock()
	r.mustOK(2)
	if got := last.get(); got != `{"success":false,"error":{"code":105}}` {
		t.Fatalf("answer %q", got)
	}
	if e.logins() != 1 {
		t.Fatalf("%d logins for a permission code", e.logins())
	}
	e.mu.Lock()
	e.dataCode, e.bigData = 0, true
	e.mu.Unlock()
	r.mustOK(3)
	if got := last.get(); len(got) < 1<<20 || !strings.HasSuffix(got, `"}}`) {
		t.Fatalf("a body over the check size was cut: %d bytes", len(got))
	}
}

// The expired code is looked for in the first 64 KiB only: a larger body goes
// through whole and does not sign in again.
func TestExtExpiredCodeInBigBodyIsNotChecked(t *testing.T) {
	e, srv := newExtServer(t, false)
	r, last := newExtRig(t, formExtSession(), srv.URL, "")
	r.mustOK(1)
	e.mu.Lock()
	e.bigExpired = true
	e.mu.Unlock()
	r.mustOK(2)
	if got := last.get(); len(got) < 100<<10 || !strings.HasSuffix(got, `"}`) {
		t.Fatalf("the body was cut: %d bytes", len(got))
	}
	if e.logins() != 1 {
		t.Fatalf("%d logins, want 1", e.logins())
	}
}

// A service that calls every fresh session expired (the token is missing, or
// the session is refused at once) must not make NaviDock sign in every minute:
// after two in a row the gate closes like a refused password and the dropped
// session is logged out.
func TestExtExpiredStraightAfterLoginClosesTheGate(t *testing.T) {
	e, srv := newExtServer(t, false)
	e.dataCode = 119
	r, _ := newExtRig(t, formExtSession(), srv.URL, "")
	r.mustOK(1) // the integration maps the expired code itself; one login, no re-login too soon
	r.clk.add(2 * time.Minute)
	r.mustOK(2) // a second fresh session called expired: the gate closes
	if e.logins() != 2 {
		t.Fatalf("%d logins, want 2", e.logins())
	}
	r.fr.signIns.waitLogouts()
	if e.logouts() != 1 {
		t.Fatalf("%d logouts, want the dropped session's one", e.logouts())
	}
	for i := 3; i < 6; i++ {
		r.clk.add(10 * time.Minute)
		wantCode(t, r.run(i), CodeUpstreamUnauthorized)
	}
	if e.logins() != 2 {
		t.Fatalf("%d logins after the gate closed, want 2", e.logins())
	}
}

// No value is taken from a non-login answer: a token in a data answer is ignored.
func TestExtNoValueFromDataAnswers(t *testing.T) {
	e, srv := newExtServer(t, false)
	r, _ := newExtRig(t, formExtSession(), srv.URL, "")
	e.stolenToken = true
	r.mustOK(1)
	r.mustOK(2)
	for _, c := range e.datas() {
		if c.token != e.token {
			t.Fatalf("a data call carried token %q", c.token)
		}
	}
}

// The session and the token go to the bound origin only, and never in a URL.
func TestExtSessionStaysOnItsOrigin(t *testing.T) {
	e, srv := newExtServer(t, false)
	e2, srv2 := newExtServer(t, false)
	r, _ := newExtRig(t, formExtSession(), srv.URL, srv2.URL)
	r.mustOK(1)
	c := r.card(2)
	c.Options = json.RawMessage(`{"n":2,"other":true}`)
	if res := wait(t, r.fr.Start(c)); res.Error != nil {
		t.Fatalf("%+v", res.Error)
	}
	if len(e2.calls) != 1 || e2.calls[0].cookie != "" || e2.calls[0].token != "" {
		t.Fatalf("other origin saw %+v", e2.calls)
	}
	if e2.logins() != 0 {
		t.Fatal("login to another origin")
	}
	_ = e
}

// A logout goes out once when the session is dropped, as a POST with the
// constant body, cookie and token.
func TestExtLogout(t *testing.T) {
	for _, jsonShape := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%v", jsonShape), func(t *testing.T) {
			e, srv := newExtServer(t, jsonShape)
			spec := formExtSession()
			if jsonShape {
				spec = jsonExtSession()
			}
			r, _ := newExtRig(t, spec, srv.URL, "")
			r.liveRev("r1")
			r.mustOK(1)
			r.liveRev("r2")
			r.fr.signIns.waitLogouts()
			r.liveRev("r2")
			r.fr.signIns.waitLogouts()
			if e.logouts() != 1 {
				t.Fatalf("%d logouts, want 1", e.logouts())
			}
			var lo extCall
			for _, c := range e.calls {
				if strings.Contains(c.body, "logout") {
					lo = c
				}
			}
			wantBody, wantCT := spec.Logout.Body, "application/x-www-form-urlencoded"
			if jsonShape {
				wantCT = "application/json"
			}
			if lo.method != http.MethodPost || lo.body != wantBody || lo.contentType != wantCT || lo.cookie == "" {
				t.Fatalf("logout %+v", lo)
			}
			if !jsonShape && lo.token == "" {
				t.Fatal("logout without the token")
			}
			if strings.Contains(lo.body, extPassword) || strings.Contains(lo.path, e.cookieName()) {
				t.Fatal("secret in the logout request")
			}
		})
	}
}

// A 401 on a data call is expired for the JSON shape too (one re-login).
func TestExtJSONStatusExpiry(t *testing.T) {
	e, srv := newExtServer(t, true)
	r, _ := newExtRig(t, jsonExtSession(), srv.URL, "")
	r.mustOK(1)
	e.mu.Lock()
	e.sid = ""
	e.mu.Unlock()
	r.clk.add(2 * time.Minute)
	r.mustOK(2)
	if e.logins() != 2 {
		t.Fatalf("%d logins, want 2", e.logins())
	}
}
