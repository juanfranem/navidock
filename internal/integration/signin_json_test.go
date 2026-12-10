package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A fake Pi-hole v6: POST /api/auth signs in with {"password": …} and answers
// the session id at session.sid, DELETE /api/auth frees it, every other path
// under /api needs the session in X-FTL-SID (401 without). Everything is
// recorded; nothing leaves the process.

const phPassword = "pihole-app-password"

type phLogin struct {
	contentType string
	body        string
}

type phLogout struct {
	sid, path string
}

type pihole struct {
	mu       sync.Mutex
	pass     string
	n        int
	sid      string // the one valid session
	logins   []phLogin
	logouts  []phLogout
	data     []*http.Request
	sidsSeen []string

	// loginMode: "" signs in when the password fits, else "nosid", "nullsid",
	// "numsid", "longsid", "spacesid", "401", "429", "500", "redirect".
	loginMode  string
	redirectTo string
	// logoutMode: "" answers 204, "302" redirects to redirectTo.
	logoutMode string
	// holdLogout holds every logout until it is closed; heldCh is told of each.
	holdLogout chan struct{}
	heldCh     chan struct{}
	// holdLogin holds every login until it is closed; loginIn is told of each.
	holdLogin chan struct{}
	loginIn   chan struct{}
	// header is the header the session travels in ("" is X-FTL-SID).
	header string
	// refuseSession makes every data request answer 401.
	refuseSession bool
}

func newPihole(t *testing.T) (*pihole, *httptest.Server) {
	t.Helper()
	p := &pihole{pass: phPassword}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return p, srv
}

func (p *pihole) sidHeader() string {
	if p.header != "" {
		return p.header
	}
	return "X-FTL-SID"
}

func (p *pihole) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/auth" && r.Method == http.MethodDelete {
		p.serveLogout(w, r)
		return
	}
	if r.URL.Path == "/api/auth" {
		p.serveLogin(w, r)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data = append(p.data, r.Clone(context.Background()))
	p.sidsSeen = append(p.sidsSeen, r.Header.Get(p.sidHeader()))
	if r.URL.Path == "/redirect" {
		http.Redirect(w, r, p.redirectTo, http.StatusFound)
		return
	}
	if p.refuseSession || p.sid == "" || r.Header.Get(p.sidHeader()) != p.sid {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"key":"unauthorized","message":"Unauthorized","hint":null},"took":0.0}`)
		return
	}
	_, _ = io.WriteString(w, `{"queries":{"total":1}}`)
}

func (p *pihole) serveLogin(w http.ResponseWriter, r *http.Request) {
	if p.holdLogin != nil {
		p.loginIn <- struct{}{}
		<-p.holdLogin
	}
	raw, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.logins = append(p.logins, phLogin{contentType: r.Header.Get("Content-Type"), body: string(raw)})
	sid := func(v string) {
		_, _ = fmt.Fprintf(w, `{"session":{"valid":true,"sid":%s,"validity":1800},"took":0.01}`, v)
	}
	switch p.loginMode {
	case "400", "401", "429", "500":
		code := map[string]int{"400": 400, "401": 401, "429": 429, "500": 500}[p.loginMode]
		w.WriteHeader(code)
		_, _ = io.WriteString(w, `{"error":{"key":"unauthorized","message":"Unauthorized"}}`)
		return
	case "redirect":
		http.Redirect(w, r, p.redirectTo, http.StatusFound)
		return
	case "nosid":
		_, _ = io.WriteString(w, `{"session":{"valid":false,"totp":false},"took":0.01}`)
		return
	case "nullsid":
		sid("null")
		return
	case "numsid":
		sid("12345")
		return
	case "longsid":
		sid(`"` + strings.Repeat("a", 513) + `"`)
		return
	case "spacesid":
		sid(`"has space"`)
		return
	}
	var in map[string]string
	if json.Unmarshal(raw, &in) != nil || in["password"] != p.pass {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"key":"unauthorized","message":"Unauthorized"}}`)
		return
	}
	p.n++
	p.sid = fmt.Sprintf("sid-%d-abcdefghijkl", p.n)
	sid(`"` + p.sid + `"`)
}

func (p *pihole) serveLogout(w http.ResponseWriter, r *http.Request) {
	if p.holdLogout != nil {
		p.heldCh <- struct{}{}
		<-p.holdLogout
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.logouts = append(p.logouts, phLogout{sid: r.Header.Get("X-FTL-SID"), path: r.URL.Path})
	if r.Header.Get("X-FTL-SID") == p.sid {
		p.sid = ""
	}
	if p.logoutMode == "302" {
		http.Redirect(w, r, p.redirectTo, http.StatusFound)
		w.Header().Set("Set-Cookie", "sid=from-logout")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (p *pihole) set(f func()) { p.mu.Lock(); defer p.mu.Unlock(); f() }
func (p *pihole) loginCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.logins)
}
func (p *pihole) logoutList() []phLogout {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]phLogout(nil), p.logouts...)
}
func (p *pihole) sidNow() string { p.mu.Lock(); defer p.mu.Unlock(); return p.sid }
func (p *pihole) sids() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sidsSeen...)
}

// newPiholeRig is a fetcher whose connection signs in like Pi-hole's: JSON
// login without a user name, session in X-FTL-SID, logout. Fetch asks for
// r.path with X-FTL-SID already set by the integration, which the host must
// replace.
func newPiholeRig(t *testing.T, srvURL string) *rig { return newPiholeRigWith(t, srvURL, nil) }

// newPiholeRigWith is newPiholeRig after change edited the manifest.
func newPiholeRigWith(t *testing.T, srvURL string, change func(*Manifest)) *rig {
	t.Helper()
	r := &rig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}, path: "/api/stats/summary"}
	m := jsonSessionManifest()
	if change != nil {
		change(&m)
	}
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, srvURL)), false)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: phPassword, Rev: "r1"}}
	reg, err := NewRegistry(connFake{m: m, fetch: r.phFetch})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return r
}

const ownSID = "integration-own-sid"

func (r *rig) phFetch(ctx context.Context, card Card, env Env) (Value, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(card.Connection.URL, "/")+r.path, nil)
	if err != nil {
		return Value{}, err
	}
	req.Header.Set("X-FTL-SID", ownSID)
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return Value{}, err
	}
	// resp.Request is the integration's own request, or the last redirect hop
	// (which has no session header): never the session.
	if got := resp.Request.Header.Get("X-FTL-SID"); got != ownSID && got != "" {
		_ = resp.Body.Close()
		return Value{}, invalidValue("the session reached the integration: %q", got)
	}
	if _, err := ReadBody(resp, 1<<16); err != nil {
		return Value{}, err
	}
	if err := StatusError(resp.StatusCode); err != nil {
		return Value{}, err
	}
	return listValue("ok"), nil
}

func (r *rig) liveRev(rev string) {
	r.fr.RetainSessions(map[string]bool{SessionKey("demo", withRev(r.conn, rev)): true})
}

// M14b1 AC2: the JSON login and the header.
func TestJSONSessionLoginAndHeader(t *testing.T) {
	p, srv := newPihole(t)
	r := newPiholeRig(t, srv.URL)
	r.mustOK(1)
	r.mustOK(2)
	if n := p.loginCount(); n != 1 {
		t.Fatalf("%d logins, want 1", n)
	}
	l := p.logins[0]
	if l.contentType != "application/json" || l.body != `{"password":"`+phPassword+`"}` {
		t.Fatalf("login %+v", l)
	}
	for i, got := range p.sids() {
		if got != p.sidNow() {
			t.Errorf("request %d carried X-FTL-SID %q, want the session", i, got)
		}
	}
	if len(p.sids()) != 2 {
		t.Fatalf("%d data requests", len(p.sids()))
	}
	for _, req := range p.data {
		if strings.Contains(req.URL.String(), phPassword) || strings.Contains(req.URL.String(), p.sidNow()) {
			t.Errorf("secret in %s", req.URL)
		}
	}
}

func TestJSONLoginBodyHoldsOnlyTheConfiguredMembers(t *testing.T) {
	spec := piholeSession().Login
	body, ct, err := loginBody(spec, "ignored-user", `pa"ss<&>`)
	if err != nil || ct != "application/json" {
		t.Fatal(body, ct, err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got) != 1 || got["password"] != `pa"ss<&>` {
		t.Fatalf("body %q", body)
	}
	spec.User = "username"
	body, _, _ = loginBody(spec, "alice", "pw")
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got) != 2 || got["username"] != "alice" || got["password"] != "pw" {
		t.Fatalf("body %q", body)
	}
}

func TestJSONSessionValue(t *testing.T) {
	long := strings.Repeat("a", 512)
	for _, tt := range []struct {
		name, answer, pointer, want string
		ok                          bool
	}{
		{"a sid", `{"session":{"sid":"abc123"}}`, "/session/sid", "abc123", true},
		{"512 bytes", `{"session":{"sid":"` + long + `"}}`, "/session/sid", long, true},
		{"escaped pointer", `{"a/b":{"c~d":["x","y"]}}`, "/a~1b/c~0d/1", "y", true},
		{"missing", `{"session":{}}`, "/session/sid", "", false},
		{"null", `{"session":{"sid":null}}`, "/session/sid", "", false},
		{"a number", `{"session":{"sid":12}}`, "/session/sid", "", false},
		{"an object", `{"session":{"sid":{}}}`, "/session/sid", "", false},
		{"513 bytes", `{"session":{"sid":"` + long + `a"}}`, "/session/sid", "", false},
		{"a space", `{"session":{"sid":"a b"}}`, "/session/sid", "", false},
		{"a semicolon", `{"session":{"sid":"a;b"}}`, "/session/sid", "", false},
		{"a comma", `{"session":{"sid":"a,b"}}`, "/session/sid", "", false},
		{"empty", `{"session":{"sid":""}}`, "/session/sid", "", false},
		{"non-ASCII", `{"session":{"sid":"sïd"}}`, "/session/sid", "", false},
		{"a control character", `{"session":{"sid":"a\u0000b"}}`, "/session/sid", "", false},
		{"not JSON", `sid=abc`, "/session/sid", "", false},
		{"empty body", ``, "/session/sid", "", false},
		{"an array index with a leading zero", `{"a":["x","y"]}`, "/a/01", "", false},
		{"through a string", `{"a":"x"}`, "/a/b", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := jsonSessionValue([]byte(tt.answer), tt.pointer)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("got %q, %v", got, ok)
			}
		})
	}
}

func TestJSONLoginAnswers(t *testing.T) {
	for _, tt := range []struct {
		mode string
		want string
		// a refusal closes the gate: the next fetch sends no login.
		refusal bool
	}{
		{"nosid", CodeUpstreamUnauthorized, true},
		{"nullsid", CodeUpstreamUnauthorized, true},
		{"numsid", CodeUpstreamUnauthorized, true},
		{"longsid", CodeUpstreamUnauthorized, true},
		{"spacesid", CodeUpstreamUnauthorized, true},
		{"401", CodeUpstreamUnauthorized, true},
		{"429", CodeUpstreamRateLimited, false},
		{"500", CodeUpstreamStatus, false},
		{"redirect", CodeInvalidResponse, false},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			p, srv := newPihole(t)
			other, otherSrv := newPihole(t)
			p.loginMode, p.redirectTo = tt.mode, otherSrv.URL+"/api/auth"
			r := newPiholeRig(t, srv.URL)
			wantCode(t, r.run(1), tt.want)
			r.clk.add(4 * time.Minute) // past the minute between logins, inside a 429's wait
			wantCode(t, r.run(2), tt.want)
			wantLogins := 2
			if tt.refusal || tt.mode == "429" {
				wantLogins = 1 // the gate is closed
			}
			if n := p.loginCount(); n != wantLogins {
				t.Fatalf("%d logins, want %d", n, wantLogins)
			}
			if len(p.sids()) != 0 || other.loginCount() != 0 {
				t.Fatalf("data sent after a failed login, or the login followed a redirect (%d)", other.loginCount())
			}
		})
	}
}

// ADR 0083: PocketBase answers 400 to a wrong password; with login.refused it
// is a refusal (the gate closes), without it any other status.
func TestJSONLoginRefusedStatuses(t *testing.T) {
	for _, tt := range []struct {
		name    string
		refused []int
		want    string
		logins  int
	}{
		{"declared", []int{400}, CodeUpstreamUnauthorized, 1},
		{"not declared", nil, CodeUpstreamStatus, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, srv := newPihole(t)
			p.loginMode = "400"
			r := newPiholeRigWith(t, srv.URL, func(m *Manifest) { m.Connection.Secret.Session.Login.Refused = tt.refused })
			wantCode(t, r.run(1), tt.want)
			r.clk.add(4 * time.Minute)
			wantCode(t, r.run(2), tt.want)
			if n := p.loginCount(); n != tt.logins {
				t.Fatalf("%d logins, want %d", n, tt.logins)
			}
		})
	}
}

// The session is only sent to the bound origin, a redirect included.
func TestJSONSessionNotSentToAnotherOrigin(t *testing.T) {
	p, srv := newPihole(t)
	other, otherSrv := newPihole(t)
	p.redirectTo = otherSrv.URL + "/api/stats/summary"
	r := newPiholeRig(t, srv.URL)
	r.mustOK(1)
	r.path = "/redirect"
	wantCode(t, r.run(2), CodeUpstreamUnauthorized) // the second server has no session for it
	got := other.sids()
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("second server saw X-FTL-SID %q", got)
	}
	if other.loginCount() != 0 {
		t.Fatal("the password went to the second server")
	}
	if strings.Contains(strings.Join(got, ""), ownSID) {
		t.Fatal("the integration's own header followed the redirect")
	}
}

// ADR 0083: with the manifest's opt-in the session travels as Authorization,
// raw, to the bound origin only.
func TestJSONSessionAsAuthorization(t *testing.T) {
	p, srv := newPihole(t)
	other, otherSrv := newPihole(t)
	p.header, other.header = "Authorization", "Authorization"
	p.redirectTo = otherSrv.URL + "/api/stats/summary"
	r := newPiholeRigWith(t, srv.URL, func(m *Manifest) {
		s := m.Connection.Secret.Session
		s.Send = SessionSend{In: "header", Name: "Authorization"}
		s.AllowAuthorization = true
	})
	r.mustOK(1)
	r.mustOK(2)
	if n := p.loginCount(); n != 1 {
		t.Fatalf("%d logins, want 1", n)
	}
	for i, got := range p.sids() {
		if got != p.sidNow() || got == "" {
			t.Errorf("request %d carried Authorization %q, want the raw session", i, got)
		}
	}
	r.path = "/redirect"
	wantCode(t, r.run(3), CodeUpstreamUnauthorized)
	if got := other.sids(); len(got) != 1 || got[0] != "" {
		t.Fatalf("second server saw Authorization %q", got)
	}
}

func TestJSONSessionWithoutSecret(t *testing.T) {
	p, srv := newPihole(t)
	r := newPiholeRig(t, srv.URL)
	delete(r.src, "c1")
	wantCode(t, r.run(1), CodeUpstreamUnauthorized)
	r.fr.RetainSessions(map[string]bool{})
	if p.loginCount() != 0 || len(p.logoutList()) != 0 {
		t.Fatal("a login or logout without a saved secret")
	}
	if got := p.sids(); len(got) != 1 || got[0] != ownSID {
		// bare: the integration's own header goes out as it set it, the host adds nothing
		t.Fatalf("requests %q", got)
	}
}

// M14b1 AC3: expiry and logout.
func TestJSONSessionExpiryDoesNotLogOut(t *testing.T) {
	p, srv := newPihole(t)
	r := newPiholeRig(t, srv.URL)
	r.liveRev("r1")
	r.mustOK(1)
	old := p.sidNow()
	p.set(func() { p.sid = "" }) // Pi-hole forgot the session
	r.clk.add(2 * time.Minute)
	r.mustOK(2)
	if p.loginCount() != 2 {
		t.Fatalf("%d logins, want 2", p.loginCount())
	}
	got := p.sids() // fetch 1, the refused request, its repeat
	if len(got) != 3 || got[1] != old || got[2] != p.sidNow() || got[2] == got[1] {
		t.Fatalf("sids %q", got)
	}
	r.fr.signIns.waitLogouts()
	if len(p.logoutList()) != 0 {
		t.Fatalf("logout after an expired answer: %+v", p.logoutList())
	}
}

func TestJSONSessionLogouts(t *testing.T) {
	t.Run("secret replaced: one DELETE with the old session", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		r.mustOK(1)
		old := p.sidNow()
		r.liveRev("r2") // the server reports the new revision's key
		r.fr.signIns.waitLogouts()
		got := p.logoutList()
		if len(got) != 1 || got[0].sid != old || got[0].path != "/api/auth" {
			t.Fatalf("logouts %+v, want one for %q", got, old)
		}
		r.liveRev("r2")
		r.fr.signIns.waitLogouts()
		if len(p.logoutList()) != 1 {
			t.Fatal("a second logout for the same session")
		}
	})
	t.Run("connection removed", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		r.mustOK(1)
		old := p.sidNow()
		r.fr.RetainSessions(map[string]bool{})
		r.fr.signIns.waitLogouts()
		if got := p.logoutList(); len(got) != 1 || got[0].sid != old {
			t.Fatalf("logouts %+v", got)
		}
	})
	t.Run("address edited: the old origin only", func(t *testing.T) {
		p, srv := newPihole(t)
		second, secondSrv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		r.mustOK(1)
		old := p.sidNow()
		moved, err := ResolveConnection(jsonSessionManifest().Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, secondSrv.URL)), false)
		if err != nil {
			t.Fatal(err)
		}
		r.fr.RetainSessions(map[string]bool{SessionKey("demo", withRev(moved, "r1")): true})
		r.fr.signIns.waitLogouts()
		if got := p.logoutList(); len(got) != 1 || got[0].sid != old {
			t.Fatalf("old server logouts %+v", got)
		}
		if len(second.logoutList()) != 0 || second.loginCount() != 0 || len(second.sids()) != 0 {
			t.Fatal("the new server saw the old session")
		}
	})
	t.Run("one hour idle", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		r.mustOK(1)
		old := p.sidNow()
		r.clk.add(sessionIdle + time.Minute)
		r.mustOK(2)
		r.fr.signIns.waitLogouts()
		if got := p.logoutList(); len(got) != 1 || got[0].sid != old {
			t.Fatalf("logouts %+v", got)
		}
		if p.loginCount() != 2 {
			t.Fatalf("%d logins", p.loginCount())
		}
	})
	t.Run("a Test with a typed password logs its session out", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		if info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, &Secret{Integration: "demo", Origin: r.conn.Origin, Value: phPassword}); info != nil {
			t.Fatalf("test: %+v", info)
		}
		// The Test's store is its own: wait for its logout to arrive.
		var got []phLogout
		for range 500 {
			if got = p.logoutList(); len(got) > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if p.loginCount() != 1 || len(got) != 1 || !strings.HasPrefix(got[0].sid, "sid-1-") {
			t.Fatalf("logins %d, logouts %+v", p.loginCount(), got)
		}
		if len(r.fr.signIns.sessions) != 0 {
			t.Fatal("the typed session was kept")
		}
	})
	t.Run("a Test on the saved password keeps the session", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, &saved); info != nil {
			t.Fatalf("test: %+v", info)
		}
		r.fr.signIns.waitLogouts()
		if len(p.logoutList()) != 0 {
			t.Fatal("a saved Test logged its session out")
		}
		r.mustOK(1)
		if p.loginCount() != 1 {
			t.Fatalf("%d logins: the card did not reuse the Test's session", p.loginCount())
		}
	})
	t.Run("a refused Test logs nothing out", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		if info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, &Secret{Integration: "demo", Origin: r.conn.Origin, Value: "wrong"}); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("test: %+v", info)
		}
		time.Sleep(100 * time.Millisecond) // the Test's store is its own: give a stray logout time
		if len(p.logoutList()) != 0 {
			t.Fatal("a logout for a login that never worked")
		}
	})
	t.Run("a logout answered 302 is not followed", func(t *testing.T) {
		p, srv := newPihole(t)
		other, otherSrv := newPihole(t)
		p.logoutMode, p.redirectTo = "302", otherSrv.URL+"/api/auth"
		r := newPiholeRig(t, srv.URL)
		r.liveRev("r1")
		r.mustOK(1)
		r.fr.RetainSessions(map[string]bool{})
		r.fr.signIns.waitLogouts()
		if len(p.logoutList()) != 1 {
			t.Fatalf("logouts %+v", p.logoutList())
		}
		if len(other.logoutList()) != 0 || other.loginCount() != 0 || len(other.sids()) != 0 {
			t.Fatal("the logout was followed")
		}
	})
	t.Run("without a logout in the spec nothing is sent", func(t *testing.T) {
		p, srv := newPihole(t)
		r := newPiholeRig(t, srv.URL)
		m := jsonSessionManifest()
		m.Connection.Secret.Session.Logout = nil
		reg, err := NewRegistry(connFake{m: m, fetch: r.phFetch})
		if err != nil {
			t.Fatal(err)
		}
		r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{Now: r.clk.now, Secrets: r.src})
		r.liveRev("r1")
		r.mustOK(1)
		r.fr.RetainSessions(map[string]bool{})
		r.fr.signIns.waitLogouts()
		if len(p.logoutList()) != 0 {
			t.Fatal("logout sent without a logout in the spec")
		}
	})
}

func phTester(r *rig) ConnectionTester {
	return testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		_, err := r.phFetch(ctx, Card{Connection: &conn}, env)
		return err
	})
}

// The fifth logout in flight is skipped.
func TestLogoutQueueSkipsTheFifth(t *testing.T) {
	var mu sync.Mutex
	var got []string
	held, release := make(chan struct{}, 8), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		held <- struct{}{}
		<-release
		mu.Lock()
		got = append(got, r.Header.Get("X-FTL-SID"))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	st := newSignInStore()
	origin := origin(t, srv.URL)
	for i := range 5 {
		st.sessions[fmt.Sprintf("k%d", i)] = &session{name: "X-FTL-SID", value: fmt.Sprintf("sid-%d", i), out: &logoutTarget{
			url: srv.URL + "/api/auth", origin: origin, name: "X-FTL-SID", value: fmt.Sprintf("sid-%d", i), base: http.DefaultTransport,
		}}
	}
	st.retain(map[string]bool{})
	for range 4 {
		select {
		case <-held:
		case <-time.After(5 * time.Second):
			t.Fatal("a logout did not arrive")
		}
	}
	close(release)
	st.waitLogouts()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 4 {
		t.Fatalf("%d logouts, want 4 (the fifth skipped): %q", len(got), got)
	}
}

// A logout never goes to an origin other than the one that issued the session.
func TestLogoutOnlyToTheIssuingOrigin(t *testing.T) {
	p, srv := newPihole(t)
	sendLogout(&logoutTarget{url: srv.URL + "/api/auth", origin: "http://other.example", name: "X-FTL-SID", value: "sid", base: http.DefaultTransport}, "X-FTL-SID", "sid")
	if len(p.logoutList()) != 0 {
		t.Fatal("a logout went to another origin")
	}
}

// The login address is built on the bound origin: the logout address too, and
// a sub-path is kept.
func TestNewSignInLogoutURL(t *testing.T) {
	spec := *jsonSessionManifest().Connection.Secret
	conn := Connection{ID: "c1", URL: "http://pi.lan/pihole/?x=1", Origin: "http://pi.lan", Options: json.RawMessage(`{}`)}
	si, err := newSignIn("demo", spec, conn, Secret{Origin: "http://pi.lan", Value: "pw"}, newSignInStore(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if si.loginURL != "http://pi.lan/pihole/api/auth" || si.logoutURL != "http://pi.lan/pihole/api/auth" {
		t.Fatalf("login %q logout %q", si.loginURL, si.logoutURL)
	}
}
