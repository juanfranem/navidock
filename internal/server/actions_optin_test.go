package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

// optInFake is a built-in whose connection has the "Allow actions" switch
// (ActOptIn, ADR 0073). Its Act asks the connection's upstream, so a test
// counts what would reach the service.
type optInFake struct{}

func (optInFake) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Card", "multi": "Multi", "conn": "Conn", "connection": "Connection", "url": "URL", "src": "Src"}
	return integration.Manifest{
		ID: "optin", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{
			{Type: "optin.status", LabelKey: "card", View: "list", TTL: 10 * time.Minute, W: 1, H: 1,
				Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true}}},
			{Type: "optin.multi", LabelKey: "multi", View: "list", TTL: 10 * time.Minute, W: 1, H: 1,
				Fields: []integration.Field{{Key: "src", Type: integration.FieldConnection, Integration: "optin", LabelKey: "src", Required: true}}},
		},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{LabelKey: "conn", URLField: "url",
			Fields: []integration.Field{{Key: "url", Type: integration.FieldURL, LabelKey: "url", Required: true}}},
	}
}

func (optInFake) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{Data: json.RawMessage(`{"items":[]}`)}, nil
}

func (optInFake) ActionPolicy() integration.ActionPolicy { return integration.ActOptIn }
func (optInFake) Actions(integration.Card, *integration.Value) []integration.ActionTarget {
	return []integration.ActionTarget{{ID: "x", Actions: []string{integration.ActionStart}}}
}

func (optInFake) Act(ctx context.Context, card integration.Card, _, _ string, env integration.Env) error {
	origin := ""
	if card.Connection != nil {
		origin = card.Connection.Origin
	} else {
		for _, c := range card.Connections {
			origin = c.Origin
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/act", nil)
	if err != nil {
		return err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

type optInEnv struct {
	*actionEnv
	store    *config.Store
	cat      *integration.Catalog
	upstream *atomic.Int32
	url      string
}

const optInBody = `{"target":"x","action":"start"}`

// optInDoc is the document with the switch of connection o1 set to sw.
func (e *optInEnv) doc(t *testing.T, sw bool) config.Document {
	t.Helper()
	d, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"o1","integration":"optin","name":"O","allowActions":%t,"options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"oc","type":"optin.status","w":1,"h":1,"options":{"connection":"o1"}},`+
		`{"id":"om","type":"optin.multi","w":1,"h":1,"options":{"src":"o1"}}]}]}]}`,
		config.CurrentVersion, sw, e.url)))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (e *optInEnv) setSwitch(t *testing.T, sw bool) {
	t.Helper()
	_, etag := e.store.Get()
	if _, _, err := e.store.Replace(etag, e.doc(t, sw)); err != nil {
		t.Fatal(err)
	}
}

// newOptInEnv is login "" (off), "on" or "guest".
func newOptInEnv(t *testing.T, login string, opts Options, sw bool) *optInEnv {
	t.Helper()
	e := &optInEnv{upstream: &atomic.Int32{}}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		e.upstream.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(up.Close)
	e.url = up.URL
	reg, err := integration.NewRegistry(optInFake{})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	e.cat = cat
	e.store, err = config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	e.setSwitch(t, sw)
	sec := secrets.NewMemory()
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	opts.Version, opts.Static, opts.Config, opts.Integrations, opts.Secrets, opts.Now = "t", builtUI, e.store, cat, sec, clk.now
	opts.Values = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	if opts.Auth == nil {
		opts.Auth = testAuth(t)
	}
	e.actionEnv = &actionEnv{clk: clk}
	e.h = New(opts)
	switch login {
	case "on":
		e.cookie = enable(t, e.h, enableBody)
	case "guest":
		e.cookie = enable(t, e.h, strings.Replace(enableBody, `"guestView":false`, `"guestView":true`, 1))
	}
	if login != "" {
		e.setSwitch(t, sw) // turning login on cleared it (issue #165)
	}
	return e
}

func TestOptInActionAccess(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	proxyOpts := Options{AuthHeader: "Remote-User", TrustedProxies: trusted}
	tests := []struct {
		name, login string
		sw          bool
		opts        Options
		useCookie   bool
		headers     map[string]string
		status      int
		code        string
		upstream    int32
	}{
		{name: "login off, switch on", sw: true, status: 403, code: "login_required"},
		{name: "login off, switch off", status: 403, code: "login_required"},
		{name: "guest, no session, switch on", login: "guest", sw: true, status: 401},
		{name: "guest, no session, switch off", login: "guest", status: 401},
		{name: "login on, no session, switch on", login: "on", sw: true, status: 401},
		{name: "login on, no session, switch off", login: "on", status: 401},
		{name: "session, switch on", login: "on", sw: true, useCookie: true, status: 200, upstream: 1},
		{name: "proxy user, switch on", login: "on", sw: true, opts: proxyOpts, headers: map[string]string{"Remote-User": "Ana"}, status: 200, upstream: 1},
		{name: "session, switch off", login: "on", useCookie: true, status: 403, code: "actions_disabled"},
		{name: "proxy user, switch off", login: "on", opts: proxyOpts, headers: map[string]string{"Remote-User": "Ana"}, status: 403, code: "actions_disabled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newOptInEnv(t, tt.login, tt.opts, tt.sw)
			r := actReq{card: "oc", body: optInBody, headers: tt.headers}
			if tt.useCookie {
				r.cookie = e.cookie
			}
			wantStatus(t, e.act(t, r), tt.status, tt.code)
			if n := e.upstream.Load(); n != tt.upstream {
				t.Fatalf("%d upstream requests, want %d", n, tt.upstream)
			}
		})
	}
}

func TestOptInSwitchIsChecked(t *testing.T) {
	t.Run("a refusal does not use the card's budget", func(t *testing.T) {
		e := newOptInEnv(t, "on", Options{}, false)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		e.setSwitch(t, true)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 200, "")
		if n := e.upstream.Load(); n != 1 {
			t.Fatalf("%d upstream requests", n)
		}
	})
	t.Run("turning the switch off acts on the next request", func(t *testing.T) {
		e := newOptInEnv(t, "on", Options{}, true)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 200, "")
		e.clk.add(2 * time.Second)
		e.setSwitch(t, false)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		if n := e.upstream.Load(); n != 1 {
			t.Fatalf("%d upstream requests", n)
		}
	})
	t.Run("a card without a single connection cannot act", func(t *testing.T) {
		e := newOptInEnv(t, "on", Options{}, true)
		wantStatus(t, e.act(t, actReq{card: "om", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		if n := e.upstream.Load(); n != 0 {
			t.Fatalf("%d upstream requests", n)
		}
		if v := e.values(t, e.cookie, "om"); strings.Contains(string(v["om"]), `"actions"`) {
			t.Fatalf("multi-connection card lists actions: %s", v["om"])
		}
	})
}

func TestOptInActionsInValues(t *testing.T) {
	tests := []struct {
		name, login string
		sw, cookie  bool
		want        bool
	}{
		{name: "login off", sw: true},
		{name: "guest", login: "guest", sw: true},
		{name: "login on, switch off", login: "on", cookie: true},
		{name: "login on, switch on, session", login: "on", sw: true, cookie: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newOptInEnv(t, tt.login, Options{}, tt.sw)
			var cookie *http.Cookie
			if tt.cookie {
				cookie = e.cookie
			}
			got := strings.Contains(string(e.values(t, cookie, "oc")["oc"]), `"actions"`)
			if got != tt.want {
				t.Fatalf("actions listed = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("the result of an action follows the same rule", func(t *testing.T) {
		e := newOptInEnv(t, "on", Options{}, true)
		r := decodeAct(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}))
		if !r.OK || r.Result == nil || len(r.Result.Actions["x"]) != 1 {
			t.Fatalf("result %+v", r)
		}
	})
}

func TestGuestConfigDropsAllowActions(t *testing.T) {
	e := newOptInEnv(t, "guest", Options{}, true)
	res := send(t, e.h, authReq{method: http.MethodGet, path: "/api/config"})
	wantStatus(t, res, http.StatusOK, "")
	if strings.Contains(res.Body.String(), "allowActions") {
		t.Fatalf("guest config: %s", res.Body)
	}
	res = send(t, e.h, authReq{method: http.MethodGet, path: "/api/config", cookie: e.cookie})
	if !strings.Contains(res.Body.String(), `"allowActions": true`) {
		t.Fatalf("signed-in config lost the switch: %s", res.Body)
	}
}

// TestPoliciesIgnoreTheSwitch: Home Assistant (ActWrite) and Unraid
// (ActSignedIn) never read allowActions (AC6).
func TestPoliciesIgnoreTheSwitch(t *testing.T) {
	for _, policy := range []integration.ActionPolicy{integration.ActWrite, integration.ActSignedIn} {
		for _, allow := range []bool{false, true} {
			for _, conn := range []bool{false, true} {
				c := indexedCard{allowActions: allow}
				if conn {
					c.card.Connection = &integration.Connection{ID: "k"}
				}
				if !actionsEnabled(policy, c) {
					t.Errorf("policy %d, allowActions %v, connection %v: disabled", policy, allow, conn)
				}
			}
		}
	}
	for _, tt := range []struct {
		allow, conn, want bool
	}{{false, true, false}, {true, false, false}, {false, false, false}, {true, true, true}} {
		c := indexedCard{allowActions: tt.allow}
		if tt.conn {
			c.card.Connection = &integration.Connection{ID: "k"}
		}
		if got := actionsEnabled(integration.ActOptIn, c); got != tt.want {
			t.Errorf("ActOptIn allow=%v connection=%v: %v, want %v", tt.allow, tt.conn, got, tt.want)
		}
	}
}

func TestActionAuditLines(t *testing.T) {
	t.Run("card action carries the connection", func(t *testing.T) {
		logs := captureLog(t)
		e := newOptInEnv(t, "on", Options{}, true)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 200, "")
		lines := logLines(logs, "card action")
		if len(lines) != 1 || !strings.Contains(lines[0], "connection=o1") || !strings.Contains(lines[0], "result=ok") {
			t.Fatalf("lines %v", lines)
		}
	})
	t.Run("a card without a connection logs a dash", func(t *testing.T) {
		logs := captureLog(t)
		e := newOptInEnv(t, "on", Options{}, true)
		wantStatus(t, e.act(t, actReq{card: "om", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		lines := logLines(logs, "card action")
		if len(lines) != 1 || !strings.Contains(lines[0], "connection=-") || !strings.Contains(lines[0], "result=actions_disabled") {
			t.Fatalf("lines %v", lines)
		}
	})
	t.Run("actions_disabled is logged once per card per second", func(t *testing.T) {
		logs := captureLog(t)
		e := newOptInEnv(t, "on", Options{}, false)
		for range 3 {
			wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		}
		lines := logLines(logs, "card action")
		if len(lines) != 1 || !strings.Contains(lines[0], "result=actions_disabled") || !strings.Contains(lines[0], "connection=o1") {
			t.Fatalf("lines %v", lines)
		}
		e.clk.add(2 * time.Second)
		wantStatus(t, e.act(t, actReq{card: "oc", body: optInBody, cookie: e.cookie}), 403, "actions_disabled")
		if n := len(logLines(logs, "card action")); n != 2 {
			t.Fatalf("%d lines after a second", n)
		}
	})
}

// put saves doc through PUT /api/config.
func (e *optInEnv) put(t *testing.T, doc config.Document, cookie *http.Cookie) {
	t.Helper()
	_, etag := e.store.Get()
	body, _ := json.Marshal(doc)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", strings.NewReader(string(body)))
	req.Host = "localhost"
	req.RemoteAddr = "10.0.0.2:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", etag)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusOK, "")
}

func TestConnectionActionsAuditLine(t *testing.T) {
	logs := captureLog(t)
	e := newOptInEnv(t, "on", Options{}, false)
	lines := func() []string { return logLines(logs, "connection actions") }

	e.put(t, e.doc(t, false), e.cookie) // unchanged
	if len(lines()) != 0 {
		t.Fatalf("a save without a change logged %v", lines())
	}
	e.put(t, e.doc(t, true), e.cookie) // turned on
	e.put(t, e.doc(t, false), e.cookie)
	got := lines()
	if len(got) != 2 {
		t.Fatalf("lines %v", got)
	}
	for i, allowed := range []string{"true", "false"} {
		for _, want := range []string{"connection=o1", "integration=optin", "allowed=" + allowed, "user=admin", "via=session", "ip="} {
			if !strings.Contains(got[i], want) {
				t.Errorf("line %d lacks %s: %s", i, want, got[i])
			}
		}
		if strings.Contains(got[i], e.url) {
			t.Errorf("line %d has the connection URL: %s", i, got[i])
		}
	}

	// A removed connection that had it on, and one added with it on.
	e.put(t, e.doc(t, true), e.cookie)
	empty := config.Document{Version: config.CurrentVersion, Boards: e.doc(t, true).Boards[:0]}
	e.put(t, empty, e.cookie)
	e.put(t, e.doc(t, true), e.cookie)
	got = lines()
	// off->on (3rd), on->removed (4th: allowed=false), added with it on (5th).
	if len(got) != 5 || !strings.Contains(got[3], "allowed=false") || !strings.Contains(got[4], "allowed=true") {
		t.Fatalf("lines %v", got)
	}

	// Re-pointed while on: logged again, still without the URL.
	moved := e.doc(t, true)
	moved.Connections[0].Options = json.RawMessage(`{"url":"https://other.lan"}`)
	e.put(t, moved, e.cookie)
	got = lines()
	if len(got) != 6 || !strings.Contains(got[5], "allowed=true") || strings.Contains(got[5], "other.lan") {
		t.Fatalf("lines %v", got)
	}
}

func TestActionsEnabledNeedsOneConnection(t *testing.T) {
	one := indexedCard{allowActions: true, card: integration.Card{Connection: &integration.Connection{ID: "o1"}}}
	if !actionsEnabled(integration.ActOptIn, one) {
		t.Fatal("single connection with the switch on is refused")
	}
	more := one
	more.card.Connections = map[string]integration.Connection{"src2": {ID: "o2"}}
	if actionsEnabled(integration.ActOptIn, more) {
		t.Fatal("a card with other connections can act through one switch")
	}
	if actionsEnabled(integration.ActOptIn, indexedCard{allowActions: true}) {
		t.Fatal("a card without a connection can act")
	}
}
