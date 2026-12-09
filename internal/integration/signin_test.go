package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A fake qBittorrent: POST <prefix>/api/v2/auth/login signs in, any other
// path under /api answers 200 with the session and 403 without it. Every
// request is recorded, nothing leaves the process.

const (
	testPassword = "hunter2-pass"
	versionPath  = "/api/v2/app/version"
)

type loginRec struct {
	method, path, rawQuery, contentType, referer, origin string
	form                                                 url.Values
}

type qbt struct {
	mu          sync.Mutex
	prefix      string
	user, pass  string
	cookieName  string
	sid         string // the one valid session, "" for none
	n           int
	logins      []loginRec
	data        []*http.Request
	cookiesSent []string

	// loginMode: "" signs in when the credentials fit, else what a login
	// answers: "401", "403", "500", "429", "nocookie" (200 without a cookie),
	// "redirect", "badvalue", "hangup".
	loginMode  string
	retryAfter string
	redirectTo string
	// refuseSession makes every data request answer 403, whatever it carries.
	refuseSession bool
	// dataSetCookie makes every data answer carry a Set-Cookie of its own.
	dataSetCookie bool
	// echo makes the data answer the request's Cookie header and the password
	// the fake was set up with.
	echo bool
	// block holds a login until it is closed; entered is told when one arrives.
	block   chan struct{}
	entered chan struct{}
}

func newQBT(t *testing.T) (*qbt, *httptest.Server) {
	t.Helper()
	q := &qbt{user: "admin", pass: testPassword, cookieName: "SID"}
	srv := httptest.NewServer(q)
	t.Cleanup(srv.Close)
	return q, srv
}

func (q *qbt) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q.mu.Lock()
	login := q.prefix + "/api/v2/auth/login"
	if r.URL.Path == login {
		q.mu.Unlock()
		q.serveLogin(w, r)
		return
	}
	defer q.mu.Unlock()
	q.data = append(q.data, r.Clone(context.Background()))
	q.cookiesSent = append(q.cookiesSent, r.Header.Get("Cookie"))
	if q.dataSetCookie {
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "evil-session-value"})
	}
	if r.URL.Path == q.prefix+"/redirect" {
		http.Redirect(w, r, q.redirectTo, http.StatusFound)
		return
	}
	c, err := r.Cookie(q.cookieName)
	if q.refuseSession || q.sid == "" || err != nil || c.Value != q.sid {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if q.echo {
		_, _ = fmt.Fprintf(w, "cookie=%s password=%s", r.Header.Get("Cookie"), q.pass)
		return
	}
	_, _ = io.WriteString(w, "v5.0.0")
}

func (q *qbt) serveLogin(w http.ResponseWriter, r *http.Request) {
	if q.block != nil {
		if q.entered != nil {
			q.entered <- struct{}{}
		}
		<-q.block
	}
	_ = r.ParseForm()
	q.mu.Lock()
	defer q.mu.Unlock()
	q.logins = append(q.logins, loginRec{
		method: r.Method, path: r.URL.Path, rawQuery: r.URL.RawQuery,
		contentType: r.Header.Get("Content-Type"), referer: r.Header.Get("Referer"), origin: r.Header.Get("Origin"),
		form: r.PostForm,
	})
	switch q.loginMode {
	case "401", "403", "500":
		code, _ := strconv.Atoi(q.loginMode)
		http.Error(w, "no", code)
		return
	case "429":
		if q.retryAfter != "" {
			w.Header().Set("Retry-After", q.retryAfter)
		}
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	case "redirect":
		http.Redirect(w, r, q.redirectTo, http.StatusFound)
		return
	case "hangup":
		if h, ok := w.(http.Hijacker); ok {
			conn, _, _ := h.Hijack()
			_ = conn.Close()
		}
		return
	case "badvalue":
		w.Header().Add("Set-Cookie", q.cookieName+"=has space; HttpOnly")
		_, _ = io.WriteString(w, "Ok.")
		return
	case "nocookie":
		_, _ = io.WriteString(w, "Fails.")
		return
	}
	if r.PostForm.Get("username") != q.user || r.PostForm.Get("password") != q.pass {
		_, _ = io.WriteString(w, "Fails.") // before qBittorrent 5.2: 200 without a cookie
		return
	}
	q.n++
	q.sid = fmt.Sprintf("sid-%d-abcdefgh", q.n)
	http.SetCookie(w, &http.Cookie{Name: q.cookieName, Value: q.sid, HttpOnly: true, Path: "/"})
	_, _ = io.WriteString(w, "Ok.")
}

func (q *qbt) set(f func()) { q.mu.Lock(); defer q.mu.Unlock(); f() }
func (q *qbt) loginCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.logins)
}
func (q *qbt) dataCount() int { q.mu.Lock(); defer q.mu.Unlock(); return len(q.data) }
func (q *qbt) sidNow() string { q.mu.Lock(); defer q.mu.Unlock(); return q.sid }
func (q *qbt) cookies() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]string(nil), q.cookiesSent...)
}

// rig is a fetcher for the integration "demo" whose connection signs in with a
// session secret, a fake clock and a saved secret.
type rig struct {
	t    *testing.T
	fr   *Fetcher
	clk  *clock
	spec SecretSpec
	conn Connection
	src  secretMap
	// path is what Fetch asks for.
	path string
	// title, when set, is what Fetch shows: the answer's body.
	body atomic.Bool
	// noReplay makes Fetch send a body that cannot be sent again.
	noReplay bool
}

func newRig(t *testing.T, srvURL string) *rig {
	t.Helper()
	r := &rig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}, path: versionPath}
	m := sessionManifest()
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"admin"}`, srvURL)), false)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: testPassword, Rev: "r1"}}
	reg, err := NewRegistry(connFake{m: m, fetch: r.fetch})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return r
}

// fetch asks for r.path like an integration would, and fails when the
// session reaches it in any way.
func (r *rig) fetch(ctx context.Context, card Card, env Env) (Value, error) {
	base := strings.TrimRight(card.Connection.URL, "/")
	var reqBody io.Reader
	method := http.MethodGet
	if r.noReplay {
		method, reqBody = http.MethodPost, io.NopCloser(strings.NewReader("x=1"))
	}
	req, err := http.NewRequestWithContext(ctx, method, base+r.path, reqBody)
	if err != nil {
		return Value{}, err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return Value{}, err
	}
	if req.Header.Get("Cookie") != "" || resp.Request.Header.Get("Cookie") != "" || len(resp.Header.Values("Set-Cookie")) > 0 {
		_ = resp.Body.Close()
		return Value{}, invalidValue("the session reached the integration")
	}
	body, err := ReadBody(resp, 1<<16)
	if err != nil {
		return Value{}, err
	}
	if err := StatusError(resp.StatusCode); err != nil {
		return Value{}, err
	}
	if r.body.Load() {
		return listValue(string(body)), nil
	}
	return listValue("ok"), nil
}

// card i is a distinct cache entry, so every call fetches.
func (r *rig) card(i int) Card {
	conn := r.conn
	conn.SecretRev = "r1"
	return Card{Type: "demo.card", Options: json.RawMessage(fmt.Sprintf(`{"n":%d}`, i)), Connection: &conn}
}

func (r *rig) run(i int) Result { return wait(r.t, r.fr.Start(r.card(i))) }

func (r *rig) mustOK(i int) {
	r.t.Helper()
	if res := r.run(i); res.Error != nil {
		r.t.Fatalf("fetch %d: %+v", i, res.Error)
	}
}

func wantCode(t *testing.T, res Result, code string) {
	t.Helper()
	if res.Error == nil || res.Error.Code != code {
		t.Fatalf("result %+v, want %s", res, code)
	}
}

// M14a1 AC2: the login, and what the later requests carry.
func TestSessionLoginAndCookie(t *testing.T) {
	for _, name := range []string{"SID", "QBT_SID_8080"} {
		t.Run(name, func(t *testing.T) {
			q, srv := newQBT(t)
			q.prefix, q.cookieName = "/qbt", name
			r := newRig(t, srv.URL+"/qbt/")
			r.mustOK(1)
			r.mustOK(2)
			if n := q.loginCount(); n != 1 {
				t.Fatalf("%d logins, want 1", n)
			}
			l := q.logins[0]
			if l.method != http.MethodPost || l.path != "/qbt/api/v2/auth/login" || l.rawQuery != "" {
				t.Fatalf("login request %+v", l)
			}
			if l.contentType != "application/x-www-form-urlencoded" || l.form.Get("username") != "admin" || l.form.Get("password") != testPassword {
				t.Fatalf("login form %+v", l)
			}
			if l.referer != r.conn.Origin+"/" || l.origin != r.conn.Origin {
				t.Fatalf("login Referer %q Origin %q", l.referer, l.origin)
			}
			sid := q.sidNow()
			if q.dataCount() != 2 {
				t.Fatalf("%d data requests", q.dataCount())
			}
			for _, req := range q.data {
				if got := req.Header.Get("Cookie"); got != name+"="+sid {
					t.Errorf("data request Cookie %q, want %s=%s", got, name, sid)
				}
				if req.Header.Get("Referer") != r.conn.Origin+"/" || req.Header.Get("Origin") != r.conn.Origin {
					t.Errorf("data request Referer %q Origin %q", req.Header.Get("Referer"), req.Header.Get("Origin"))
				}
				if strings.Contains(req.URL.String(), testPassword) {
					t.Errorf("password in %s", req.URL)
				}
			}
		})
	}
}

func TestSessionWithoutSecret(t *testing.T) {
	t.Run("optional: requests go out bare and no login is made", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		delete(r.src, "c1")
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		if q.loginCount() != 0 || q.dataCount() != 1 || q.cookies()[0] != "" {
			t.Fatalf("logins %d, data %d, cookies %q", q.loginCount(), q.dataCount(), q.cookies())
		}
	})
	t.Run("required: missing_secret before any request", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		delete(r.src, "c1")
		m := sessionManifest()
		m.Connection.Secret.Optional = false
		reg, err := NewRegistry(connFake{m: m, fetch: r.fetch})
		if err != nil {
			t.Fatal(err)
		}
		r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{Now: r.clk.now, Secrets: r.src})
		wantCode(t, r.run(1), CodeMissingSecret)
		if q.loginCount() != 0 || q.dataCount() != 0 {
			t.Fatal("requests sent without a required secret")
		}
	})
}

// M14a1 AC2: ten fetches at once with no session make one login.
func TestSessionOneLoginInFlight(t *testing.T) {
	q, srv := newQBT(t)
	q.block, q.entered = make(chan struct{}), make(chan struct{}, 16)
	r := newRig(t, srv.URL)
	arrived := make(chan struct{}, 16)
	m := sessionManifest()
	reg, err := NewRegistry(connFake{m: m, fetch: func(ctx context.Context, c Card, env Env) (Value, error) {
		arrived <- struct{}{}
		return r.fetch(ctx, c, env)
	}})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{Now: r.clk.now, Secrets: r.src})
	pending := make([]Pending, 10)
	for i := range pending {
		pending[i] = r.fr.Start(r.card(i))
	}
	<-q.entered               // the first login is on the wire and held
	for range cap(r.fr.sem) { // four fetches run at a time: let them all reach the transport
		<-arrived
	}
	for range 2000 {
		runtime.Gosched()
	}
	close(q.block)
	for i, p := range pending {
		if res := wait(t, p); res.Error != nil {
			t.Fatalf("fetch %d: %+v", i, res.Error)
		}
	}
	if n := q.loginCount(); n != 1 {
		t.Fatalf("%d logins for ten concurrent fetches, want 1", n)
	}
}

// M14a1 AC3: expiry.
func TestSessionExpiry(t *testing.T) {
	t.Run("one new login and one repeat", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		r.mustOK(1)
		old := q.sidNow()
		q.set(func() { q.sid = "" }) // the server forgot the session
		r.clk.add(2 * time.Minute)
		r.mustOK(2)
		if n := q.loginCount(); n != 2 {
			t.Fatalf("%d logins, want 2", n)
		}
		got := q.cookies() // fetch 1, the refused request, its repeat
		if len(got) != 3 || got[1] != "SID="+old || got[2] != "SID="+q.sidNow() || got[2] == got[1] {
			t.Fatalf("cookies %q", got)
		}
	})
	t.Run("a second 403 reaches the integration", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		r.mustOK(1)
		// From now on the server accepts logins but refuses every session.
		q.set(func() { q.refuseSession = true })
		r.clk.add(2 * time.Minute)
		res := r.run(2)
		wantCode(t, res, CodeUpstreamUnauthorized)
		if res.Error.Status != http.StatusForbidden {
			t.Fatalf("status %d", res.Error.Status)
		}
		if n := q.loginCount(); n != 2 {
			t.Fatalf("%d logins, want 2", n)
		}
		if n := q.dataCount(); n != 3 {
			t.Fatalf("%d data requests, want 3 (one repeat)", n)
		}
	})
	t.Run("at most one login a minute", func(t *testing.T) {
		q, srv := newQBT(t)
		q.refuseSession = true // it accepts the login and refuses the session
		r := newRig(t, srv.URL)
		for i := range 6 {
			wantCode(t, r.run(i), CodeUpstreamUnauthorized)
			r.clk.add(10 * time.Second)
		}
		if n := q.loginCount(); n != 1 {
			t.Fatalf("%d logins within a minute, want 1", n)
		}
		r.clk.add(time.Minute)
		wantCode(t, r.run(100), CodeUpstreamUnauthorized)
		if n := q.loginCount(); n != 2 {
			t.Fatalf("%d logins after the minute, want 2", n)
		}
	})
}

func TestSessionKeyChanges(t *testing.T) {
	base := Connection{ID: "c1", Origin: "https://a.example", InsecureTLS: false, SecretRev: "r1", Options: json.RawMessage(`{"url":"https://a.example","user":"x"}`)}
	k := SessionKey("demo", base)
	if SessionKey("demo", base) != k {
		t.Fatal("the key is not stable")
	}
	pretty := base
	pretty.Options = json.RawMessage("{\n \"url\": \"https://a.example\",\n \"user\": \"x\"\n}")
	if SessionKey("demo", pretty) != k {
		t.Fatal("the layout of the options changed the key")
	}
	for name, change := range map[string]func(c *Connection){
		"connection id": func(c *Connection) { c.ID = "c2" },
		"origin":        func(c *Connection) { c.Origin = "https://b.example" },
		"insecureTls":   func(c *Connection) { c.InsecureTLS = true },
		"secret":        func(c *Connection) { c.SecretRev = "r2" },
		"user name":     func(c *Connection) { c.Options = json.RawMessage(`{"url":"https://a.example","user":"y"}`) },
		"address path":  func(c *Connection) { c.Options = json.RawMessage(`{"url":"https://a.example/qbt","user":"x"}`) },
	} {
		c := base
		change(&c)
		if SessionKey("demo", c) == k {
			t.Errorf("a new %s kept the session key", name)
		}
	}
	if SessionKey("other", base) == k {
		t.Error("another integration kept the session key")
	}
}

// M14a1 AC3: after a change the old session is never sent again, and nothing
// is kept for a connection that no longer exists.
func TestSessionDroppedOnChange(t *testing.T) {
	setup := func(t *testing.T) (*qbt, *rig, string) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		r.mustOK(1)
		return q, r, q.sidNow()
	}
	noOld := func(t *testing.T, q *qbt, old string) {
		t.Helper()
		for i, c := range q.cookies()[1:] {
			if strings.Contains(c, old) {
				t.Errorf("request %d sent the old session %q", i+1, old)
			}
		}
	}
	t.Run("secret replaced", func(t *testing.T) {
		q, r, old := setup(t)
		r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: testPassword, Rev: "r2"}
		r.clk.add(time.Minute + time.Second)
		c := r.card(2)
		c.Connection.SecretRev = "r2"
		if res := wait(t, r.fr.Start(c)); res.Error != nil {
			t.Fatalf("%+v", res.Error)
		}
		if q.loginCount() != 2 {
			t.Fatalf("%d logins, want a new one", q.loginCount())
		}
		noOld(t, q, old)
	})
	t.Run("user name edited", func(t *testing.T) {
		q, r, old := setup(t)
		q.set(func() { q.user = "alice" })
		r.clk.add(time.Minute + time.Second)
		conn, err := ResolveConnection(sessionManifest().Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"alice"}`, r.conn.URL)), false)
		if err != nil {
			t.Fatal(err)
		}
		conn.SecretRev = "r1"
		c := Card{Type: "demo.card", Options: json.RawMessage(`{"n":2}`), Connection: &conn}
		if res := wait(t, r.fr.Start(c)); res.Error != nil {
			t.Fatalf("%+v", res.Error)
		}
		if q.loginCount() != 2 || q.logins[1].form.Get("username") != "alice" {
			t.Fatalf("logins %+v", q.logins)
		}
		noOld(t, q, old)
	})
	t.Run("connection removed", func(t *testing.T) {
		_, r, _ := setup(t)
		if len(r.fr.signIns.sessions) != 1 {
			t.Fatalf("%d sessions", len(r.fr.signIns.sessions))
		}
		r.fr.RetainSessions(map[string]bool{})
		if len(r.fr.signIns.sessions) != 0 || len(r.fr.signIns.gates) != 0 || len(r.fr.signIns.lastLogin) != 0 {
			t.Fatal("a removed connection kept its session")
		}
	})
	t.Run("a live connection keeps its session", func(t *testing.T) {
		_, r, _ := setup(t)
		conn := r.conn
		conn.SecretRev = "r1"
		r.fr.RetainSessions(map[string]bool{SessionKey("demo", conn): true})
		if len(r.fr.signIns.sessions) != 1 {
			t.Fatal("the session of a live connection was dropped")
		}
	})
	t.Run("idle for an hour", func(t *testing.T) {
		q, r, old := setup(t)
		r.clk.add(time.Hour + time.Minute)
		r.mustOK(2)
		if q.loginCount() != 2 {
			t.Fatalf("%d logins, want a new one after an idle hour", q.loginCount())
		}
		noOld(t, q, old)
	})
}

// M14a1 AC4: a wrong password is tried rarely.
func TestSessionCredentialGate(t *testing.T) {
	for _, mode := range []string{"401", "403", "nocookie", ""} {
		t.Run("refused with "+mode+" or a wrong password", func(t *testing.T) {
			q, srv := newQBT(t)
			q.loginMode = mode
			if mode == "" {
				q.pass = "not-the-saved-password"
			}
			r := newRig(t, srv.URL)
			start := r.clk.now()
			at := func(d time.Duration) { r.clk.add(start.Add(d).Sub(r.clk.now())) }
			res := r.run(0)
			wantCode(t, res, CodeUpstreamUnauthorized)
			if q.loginCount() != 1 {
				t.Fatalf("%d logins", q.loginCount())
			}
			for i := 1; i <= 20; i++ { // 20 more inside 5 minutes
				at(time.Duration(i) * 14 * time.Second)
				wantCode(t, r.run(i), CodeUpstreamUnauthorized)
			}
			if q.loginCount() != 1 || q.dataCount() != 0 {
				t.Fatalf("logins %d, data %d: requests went out while the gate was closed", q.loginCount(), q.dataCount())
			}
			// 5 min, 30 min, then 6 h after each refusal.
			steps := []struct {
				at     time.Duration
				logins int
			}{
				{5*time.Minute - time.Second, 1}, {5 * time.Minute, 2},
				{34*time.Minute + 59*time.Second, 2}, {35 * time.Minute, 3},
				{6*time.Hour + 34*time.Minute + 59*time.Second, 3}, {6*time.Hour + 35*time.Minute, 4},
				{12*time.Hour + 34*time.Minute + 59*time.Second, 4}, {12*time.Hour + 35*time.Minute, 5},
			}
			for i, s := range steps {
				at(s.at)
				wantCode(t, r.run(100+i), CodeUpstreamUnauthorized)
				if q.loginCount() != s.logins {
					t.Fatalf("at %v: %d logins, want %d", s.at, q.loginCount(), s.logins)
				}
			}
			if mode != "" { // the refusal came from the server's mode: fix it
				q.set(func() { q.loginMode = "" })
			}
			q.set(func() { q.pass = testPassword })
			at(18*time.Hour + 35*time.Minute)
			r.mustOK(200)
			// A working login clears the count: a new refusal waits 5 minutes only.
			q.set(func() { q.pass = "changed-again" })
			r.fr.RetainSessions(map[string]bool{})
			at(18*time.Hour + 37*time.Minute)
			wantCode(t, r.run(201), CodeUpstreamUnauthorized)
			n := q.loginCount()
			at(18*time.Hour + 42*time.Minute)
			wantCode(t, r.run(202), CodeUpstreamUnauthorized)
			if q.loginCount() != n+1 {
				t.Fatalf("the count was not cleared: %d logins, want %d", q.loginCount(), n+1)
			}
		})
	}
	t.Run("429 waits for Retry-After within 5 minutes and an hour", func(t *testing.T) {
		for _, tt := range []struct {
			retry string
			wait  time.Duration
		}{{"10", 5 * time.Minute}, {"", 5 * time.Minute}, {"600", 10 * time.Minute}, {"99999", time.Hour}} {
			q, srv := newQBT(t)
			q.loginMode, q.retryAfter = "429", tt.retry
			r := newRig(t, srv.URL)
			res := r.run(0)
			wantCode(t, res, CodeUpstreamRateLimited)
			r.clk.add(tt.wait - time.Second)
			wantCode(t, r.run(1), CodeUpstreamRateLimited)
			if q.loginCount() != 1 {
				t.Fatalf("Retry-After %q: %d logins before %v", tt.retry, q.loginCount(), tt.wait)
			}
			r.clk.add(time.Second)
			q.set(func() { q.loginMode = "" })
			r.mustOK(2)
			if q.loginCount() != 2 {
				t.Fatalf("Retry-After %q: %d logins after %v", tt.retry, q.loginCount(), tt.wait)
			}
		}
	})
	t.Run("network errors and 5xx are not counted", func(t *testing.T) {
		for _, mode := range []string{"500", "hangup"} {
			q, srv := newQBT(t)
			q.loginMode = mode
			r := newRig(t, srv.URL)
			for i := range 4 {
				res := r.run(i)
				if res.Error == nil || res.Error.Code == CodeUpstreamUnauthorized {
					t.Fatalf("%s: result %+v", mode, res)
				}
				r.clk.add(61 * time.Second)
			}
			if n := q.loginCount(); n != 4 {
				t.Fatalf("%s: %d logins, want one per attempt (no gate)", mode, n)
			}
		}
	})
}

// M14a1 AC5: where the password and the session may go.
func TestSessionStaysOnItsOrigin(t *testing.T) {
	var other seen
	srvB := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other.add(r) }))
	defer srvB.Close()
	nothingAtB := func(t *testing.T) {
		t.Helper()
		defer func() { other.mu.Lock(); other.reqs = nil; other.mu.Unlock() }()
		if reqs := other.get(); len(reqs) != 0 {
			t.Fatalf("the other server got %d requests, first %s %s cookie %q", len(reqs), reqs[0].Method, reqs[0].URL, reqs[0].Header.Get("Cookie"))
		}
	}
	t.Run("login answered with a redirect is not followed", func(t *testing.T) {
		q, srv := newQBT(t)
		q.loginMode, q.redirectTo = "redirect", srvB.URL+"/steal"
		r := newRig(t, srv.URL)
		wantCode(t, r.run(1), CodeInvalidResponse)
		nothingAtB(t)
		if q.dataCount() != 0 {
			t.Fatal("a data request followed a failed login")
		}
	})
	t.Run("a data request redirected elsewhere carries no session", func(t *testing.T) {
		defer func() { other.mu.Lock(); other.reqs = nil; other.mu.Unlock() }()
		q, srv := newQBT(t)
		q.redirectTo = srvB.URL + "/elsewhere"
		r := newRig(t, srv.URL)
		r.mustOK(1) // signs in
		r.path = "/redirect"
		r.mustOK(2)
		reqs := other.get()
		if len(reqs) != 1 {
			t.Fatalf("the other server got %d requests, want the redirect", len(reqs))
		}
		for _, h := range []string{"Cookie", "Authorization", "Origin"} {
			if v := reqs[0].Header.Get(h); v != "" {
				t.Errorf("redirect to another origin carried %s: %q", h, v)
			}
		}
	})
	t.Run("a connection pointed at another server gets nothing", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		moved, err := ResolveConnection(sessionManifest().Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"admin"}`, srvB.URL)), false)
		if err != nil {
			t.Fatal(err)
		}
		moved.SecretRev = "r1"
		c := Card{Type: "demo.card", Options: json.RawMessage(`{}`), Connection: &moved}
		wantCode(t, wait(t, r.fr.Start(c)), CodeMissingSecret)
		nothingAtB(t)
		if q.loginCount() != 0 {
			t.Fatal("a login went to the original server for a moved connection")
		}
		// Skipping certificate checks is another binding too.
		insecure := r.conn
		insecure.InsecureTLS = true
		c = Card{Type: "demo.card", Options: json.RawMessage(`{"i":1}`), Connection: &insecure}
		wantCode(t, wait(t, r.fr.Start(c)), CodeMissingSecret)
		if q.loginCount() != 0 {
			t.Fatal("a login was sent after insecureTls was turned on")
		}
	})
	t.Run("a Set-Cookie on a data answer changes nothing", func(t *testing.T) {
		q, srv := newQBT(t)
		q.dataSetCookie = true
		r := newRig(t, srv.URL)
		r.mustOK(1) // r.fetch fails if a Set-Cookie reaches it
		r.mustOK(2)
		sid := q.sidNow()
		for i, c := range q.cookies() {
			if c != "SID="+sid {
				t.Errorf("request %d sent %q, want the login's session", i, c)
			}
		}
		if q.loginCount() != 1 {
			t.Fatalf("%d logins", q.loginCount())
		}
	})
	t.Run("a malformed session value is invalid_response", func(t *testing.T) {
		q, srv := newQBT(t)
		q.loginMode = "badvalue"
		r := newRig(t, srv.URL)
		wantCode(t, r.run(1), CodeInvalidResponse)
		if q.dataCount() != 0 {
			t.Fatal("a request followed a malformed login answer")
		}
	})
	t.Run("link-local addresses are blocked and nothing is sent", func(t *testing.T) {
		m := sessionManifest()
		conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(`{"url":"http://169.254.169.254:81","user":"admin"}`), false)
		if err != nil {
			t.Fatal(err)
		}
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		r.conn = conn
		r.src["c1"] = Secret{Integration: "demo", Origin: conn.Origin, Value: testPassword, Rev: "r1"}
		wantCode(t, r.run(1), CodeBlockedAddress)
		if q.loginCount() != 0 || q.dataCount() != 0 {
			t.Fatal("the local server saw a request meant for a link-local address")
		}
	})
}

func TestSessionCookieParsing(t *testing.T) {
	names := []string{"SID", "QBT_SID_*"}
	for _, tt := range []struct {
		name          string
		lines         []string
		cn, cv        string
		found, wantOK bool
	}{
		{"exact", []string{"SID=abc123; HttpOnly; path=/"}, "SID", "abc123", true, true},
		{"prefix", []string{"QBT_SID_8080=abc123; HttpOnly"}, "QBT_SID_8080", "abc123", true, true},
		{"the first match wins", []string{"other=1", "SID=first", "SID=second"}, "SID", "first", true, true},
		{"none", []string{"other=1", "XSID=2"}, "", "", false, false},
		{"no lines", nil, "", "", false, false},
		{"empty value", []string{"SID=; Max-Age=0"}, "", "", true, false},
		{"space in the value", []string{"SID=a b"}, "", "", true, false},
		{"comma in the value", []string{"SID=a,b"}, "", "", true, false},
		{"control character", []string{"SID=a\x01b"}, "", "", true, false},
		{"non-ASCII", []string{"SID=aé"}, "", "", true, false},
		{"too long", []string{"SID=" + strings.Repeat("a", 513)}, "", "", true, false},
		{"longest allowed", []string{"SID=" + strings.Repeat("a", 512)}, "SID", strings.Repeat("a", 512), true, true},
		{"prefix with a bad name", []string{"QBT_SID_a b=1"}, "", "", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n, v, found, ok := sessionCookie(tt.lines, names)
			if n != tt.cn || v != tt.cv || found != tt.found || ok != tt.wantOK {
				t.Fatalf("got %q %q %v %v, want %q %q %v %v", n, v, found, ok, tt.cn, tt.cv, tt.found, tt.wantOK)
			}
		})
	}
}

// M14a1 AC5: a server echoing the password or the session is refused, and
// neither value reaches a log, an error or a result.
func TestSessionNeverEchoed(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	q, srv := newQBT(t)
	q.echo = true
	r := newRig(t, srv.URL)
	r.body.Store(true)
	res := r.run(1) // the answer holds the Cookie header and the password
	wantCode(t, res, CodeInvalidValue)
	sid := q.sidNow()
	if res.Value != nil {
		t.Fatal("a value that echoes the secret was served")
	}

	// A refused login and a failed fetch.
	q2, srv2 := newQBT(t)
	q2.pass = "something-else-entirely"
	r2 := newRig(t, srv2.URL)
	res2 := r2.run(1)
	wantCode(t, res2, CodeUpstreamUnauthorized)

	var out strings.Builder
	for _, v := range []any{res, res2, r.fr.peek(r.card(1)), r2.fr.peek(r2.card(1))} {
		b, _ := json.Marshal(v)
		out.Write(b)
		fmt.Fprint(&out, v)
	}
	out.WriteString(logs.String())
	for _, secret := range []string{testPassword, sid, "something-else-entirely"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("%q reached a result or a log: %s", secret, out.String())
		}
	}
}

// Sign-in with a password is for built-ins (ADR 0062 Decision 7): a sourced
// integration, which every plugin is, gets missing_secret and sends nothing.
type sourcedFake struct{ connFake }

func (sourcedFake) Source() string { return "github.com/example/plugin" }

func TestSessionRefusedForPlugins(t *testing.T) {
	source := PluginSecretSource("github.com/example/plugin")
	setup := func(t *testing.T, in, source string) (*qbt, Manifest, Connection, secretMap) {
		q, srv := newQBT(t)
		m := sessionManifest()
		m.Connection.Secret.In = in
		conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"admin"}`, srv.URL)), false)
		if err != nil {
			t.Fatal(err)
		}
		return q, m, conn, secretMap{"c1": {Integration: "demo", Source: source, Origin: conn.Origin, Value: testPassword, Rev: "r1"}}
	}
	t.Run("a sourced integration with a session secret", func(t *testing.T) {
		// The loader refuses such a manifest; if one got past it, the fetcher
		// still binds nothing.
		q, m, conn, src := setup(t, SecretInSession, source)
		r := &rig{t: t, path: versionPath}
		reg, err := NewRegistryWithPlugins(nil, []Integration{sourcedFake{connFake{m: m, fetch: r.fetch}}})
		if err != nil {
			t.Fatal(err)
		}
		fr := NewFetcher(NewCatalog(reg), FetcherOptions{Secrets: src})
		wantCode(t, wait(t, fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{}`), Connection: &conn})), CodeMissingSecret)
		if q.loginCount() != 0 || q.dataCount() != 0 {
			t.Fatal("a plugin's session secret sent something")
		}
	})
	t.Run("basic is not built: nothing is bound", func(t *testing.T) {
		_, m, conn, src := setup(t, SecretInBasic, "")
		fr := &Fetcher{secrets: src, now: time.Now}
		rule := secretRule{spec: m.Connection.Secret, bindable: true}
		if sec, err := fr.bind("demo", rule, &conn); sec != nil || err == nil {
			t.Fatalf("bound %v, %v", sec, err)
		}
	})
}

// M14a1 AC6: the Test button.
func TestSessionTestConnection(t *testing.T) {
	tester := func(r *rig) ConnectionTester {
		return testerFunc(func(ctx context.Context, conn Connection, env Env) error {
			_, err := r.fetch(ctx, Card{Connection: &conn}, env)
			return err
		})
	}
	typed := func(r *rig, pw string) *Secret {
		return &Secret{Integration: "demo", Origin: r.conn.Origin, Value: pw}
	}
	t.Run("a typed secret signs in and leaves no trace", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		// The saved secret is wrong: its gate closes.
		r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: "wrong-saved", Rev: "r1"}
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		if q.loginCount() != 1 {
			t.Fatal("setup")
		}
		info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, testPassword))
		if info != nil {
			t.Fatalf("test with the typed password: %+v", info)
		}
		if q.loginCount() != 2 || q.dataCount() != 1 {
			t.Fatalf("logins %d, data %d", q.loginCount(), q.dataCount())
		}
		if len(r.fr.signIns.sessions) != 0 {
			t.Fatal("a typed secret left a session in the map")
		}
		if g := r.fr.signIns.gates[SessionKey("demo", withRev(r.conn, "r1"))]; g == nil || g.refusals != 1 {
			t.Fatalf("the saved secret's gate was touched: %+v", g)
		}
		// The saved secret's gate is still closed.
		wantCode(t, r.run(2), CodeUpstreamUnauthorized)
		if q.loginCount() != 2 {
			t.Fatal("the card signed in while its gate was closed")
		}
	})
	t.Run("a typed wrong password is reported", func(t *testing.T) {
		_, srv := newQBT(t)
		r := newRig(t, srv.URL)
		info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, "nope-nope-nope"))
		if info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("test: %+v", info)
		}
	})
	t.Run("the saved secret forces one try while its gate is closed", func(t *testing.T) {
		q, srv := newQBT(t)
		q.pass = "the-password-before"
		r := newRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{SessionKey("demo", withRev(r.conn, "r1")): true})
		wantCode(t, r.run(1), CodeUpstreamUnauthorized) // gate closes for 5 minutes
		q.set(func() { q.pass = testPassword })         // the user fixed it on the service
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, &saved); info != nil {
			t.Fatalf("test: %+v", info)
		}
		r.mustOK(2) // the gate is open again, with the session the test made
		if q.loginCount() != 2 {
			t.Fatalf("%d logins, want the forced try only", q.loginCount())
		}
	})
	t.Run("the forced try updates the gate when it fails", func(t *testing.T) {
		q, srv := newQBT(t)
		q.pass = "never-matches"
		r := newRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{SessionKey("demo", withRev(r.conn, "r1")): true})
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, &saved); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("test: %+v", info)
		}
		if g := r.fr.signIns.gates[SessionKey("demo", withRev(r.conn, "r1"))]; g == nil || g.refusals != 2 {
			t.Fatalf("gate after a failed forced try: %+v", g)
		}
		r.clk.add(5*time.Minute + time.Second) // the first schedule step is no longer enough
		wantCode(t, r.run(2), CodeUpstreamUnauthorized)
		if q.loginCount() != 2 {
			t.Fatalf("%d logins: the card signed in at the old schedule", q.loginCount())
		}
	})
	t.Run("one budget for cards and Tests: four refusals, then nothing is sent", func(t *testing.T) {
		q, srv := newQBT(t)
		q.pass = "the-password-before"
		r := newRig(t, srv.URL)
		wantCode(t, r.run(1), CodeUpstreamUnauthorized) // the card: refusal 1
		for i := range 2 {                              // Tests: refusals 2 and 3
			info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, fmt.Sprintf("wrong-guess-%d", i)))
			if info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("try %d: %+v", i, info)
			}
		}
		r.clk.add(10 * time.Minute) // waiting does not give the budget back
		if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, "wrong-guess-3")); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("refusal 4: %+v", info)
		}
		saved := r.src["c1"]
		for name, secret := range map[string]*Secret{"typed": typed(r, testPassword), "saved": &saved} {
			if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, secret); info == nil || info.Code != CodeUpstreamRateLimited {
				t.Fatalf("%s Test with the budget spent: %+v", name, info)
			}
		}
		r.clk.add(time.Hour)
		wantCode(t, r.run(2), CodeUpstreamUnauthorized) // the card keeps its own answer
		if q.loginCount() != 4 {
			t.Fatalf("%d logins, want the 4 of the budget", q.loginCount())
		}
		// Two hours after the oldest refusal the budget is back; a login that
		// works clears it.
		q.set(func() { q.pass = testPassword })
		r.clk.add(time.Hour)
		if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, testPassword)); info != nil {
			t.Fatalf("after the window: %+v", info)
		}
		if q.loginCount() != 5 {
			t.Fatalf("%d logins, want 5", q.loginCount())
		}
		for i := range 4 {
			if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, fmt.Sprintf("again-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("a worked login did not clear the budget: %d: %+v", i, info)
			}
		}
	})
	t.Run("another origin has its own budget", func(t *testing.T) {
		_, srv := newQBT(t)
		r := newRig(t, srv.URL)
		for i := range 4 {
			r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, typed(r, fmt.Sprintf("wrong-guess-%d", i)))
		}
		_, srv2 := newQBT(t)
		r.conn.Origin, r.conn.URL = origin(t, srv2.URL), srv2.URL
		other := &Secret{Integration: "demo", Origin: r.conn.Origin, Value: testPassword}
		if info := r.fr.TestConnection(t.Context(), tester(r), r.conn, &r.spec, other); info != nil {
			t.Fatalf("another origin: %+v", info)
		}
	})
}

func withRev(c Connection, rev string) Connection { c.SecretRev = rev; return c }

// The login URL is the typed address with the sub-path kept, built on the
// bound origin only (ADR 0062 Decision 4).
func TestNewSignInLoginURL(t *testing.T) {
	spec := *sessionManifest().Connection.Secret
	for _, tt := range []struct {
		name, url, origin, want string
		ok                      bool
	}{
		{"plain", "http://nas.lan:8080", "http://nas.lan:8080", "http://nas.lan:8080/api/v2/auth/login", true},
		{"sub-path with a slash", "http://nas.lan/qbt/", "http://nas.lan", "http://nas.lan/qbt/api/v2/auth/login", true},
		{"query and fragment dropped", "http://nas.lan/qbt?x=1#f", "http://nas.lan", "http://nas.lan/qbt/api/v2/auth/login", true},
		{"user info dropped", "http://u:p@nas.lan/", "http://nas.lan", "http://nas.lan/api/v2/auth/login", true},
		{"no URL falls back to the origin", "", "https://nas.lan", "https://nas.lan/api/v2/auth/login", true},
		{"another origin than the secret's", "http://evil.example/", "http://nas.lan", "", false},
		{"not http", "ftp://nas.lan/", "ftp://nas.lan", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			conn := Connection{ID: "c1", Origin: tt.origin, URL: tt.url}
			si, err := newSignIn("demo", spec, conn, Secret{Origin: tt.origin, Value: "p", Rev: "r"}, newSignInStore(), time.Now)
			if (err == nil) != tt.ok {
				t.Fatalf("err %v", err)
			}
			if tt.ok && si.loginURL != tt.want {
				t.Fatalf("login URL %q, want %q", si.loginURL, tt.want)
			}
		})
	}
}
