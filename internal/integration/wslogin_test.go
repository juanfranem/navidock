package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// M19d1 part B (ADR 0077, decision #187 Q1 = A): the "wslogin" secret mode. A
// fake TrueNAS answers JSON-RPC on a WebSocket served by httptest over TLS;
// nothing leaves the process.

const wsKey = "1-Wk3yTheApiKeyOfTheTestUser0123456789"

type wsLoginReq struct{ User, Key, Mechanism string }

type wsFake struct {
	mu     sync.Mutex
	logins []wsLoginReq
	paths  []string
	exts   []string
	hits   atomic.Int32
	// accept is the key that signs in; others get AUTH_ERR.
	accept string
	// loginType overrides the response_type of a good login.
	loginType string
	// result answers a method: nil means {"version":"TrueNAS-25.04"}.
	result func(method string) (any, map[string]any)
	// big makes the answer to system.info larger than the read limit.
	big bool
}

func (f *wsFake) loginList() []wsLoginReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]wsLoginReq(nil), f.logins...)
}

func (f *wsFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.hits.Add(1)
	f.mu.Lock()
	f.paths = append(f.paths, r.URL.Path)
	f.exts = append(f.exts, r.Header.Get("Sec-WebSocket-Extensions"))
	f.mu.Unlock()
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(1 << 20)
	signedIn := false
	for {
		_, data, err := c.Read(r.Context())
		if err != nil {
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params []json.RawMessage
		}
		_ = json.Unmarshal(data, &req)
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch {
		case req.Method == "auth.login_ex":
			var p wsLoginReq
			var raw struct {
				Mechanism string `json:"mechanism"`
				Username  string `json:"username"`
				APIKey    string `json:"api_key"`
			}
			if len(req.Params) > 0 {
				_ = json.Unmarshal(req.Params[0], &raw)
			}
			p = wsLoginReq{User: raw.Username, Key: raw.APIKey, Mechanism: raw.Mechanism}
			f.mu.Lock()
			f.logins = append(f.logins, p)
			f.mu.Unlock()
			rt := "AUTH_ERR"
			if raw.Mechanism == "API_KEY_PLAIN" && (f.accept == "" || raw.APIKey == f.accept) {
				rt = "SUCCESS"
				if f.loginType != "" {
					rt = f.loginType
				}
			}
			signedIn = rt == "SUCCESS"
			reply["result"] = map[string]any{"response_type": rt}
		case !signedIn:
			reply["error"] = map[string]any{"code": -32000, "message": "Not authenticated", "data": map[string]any{"errname": "ENOTAUTHENTICATED"}}
		case f.big:
			reply["result"] = strings.Repeat("x", 5<<20)
		case f.result != nil:
			res, e := f.result(req.Method)
			if e != nil {
				reply["error"] = e
			} else {
				reply["result"] = res
			}
		default:
			reply["result"] = map[string]any{"version": "TrueNAS-25.04"}
		}
		out, _ := json.Marshal(reply)
		wctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		err = c.Write(wctx, websocket.MessageText, out)
		cancel()
		if err != nil {
			return
		}
	}
}

func wsManifest() Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{LabelKey: "s.label", HelpKey: "s.help", In: SecretInWSLogin, UserField: "user"}
	return m
}

type wsRig struct {
	t     *testing.T
	clk   *clock
	conn  Connection
	src   secretMap
	fr    *Fetcher
	spec  SecretSpec
	fetch func(ctx context.Context, card Card, env Env) (Value, error)
	// got is what the last Call returned.
	got  atomic.Value
	call func(ctx context.Context, env Env) error
}

func newWSRig(t *testing.T, url string) *wsRig {
	t.Helper()
	r := &wsRig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}}
	m := wsManifest()
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"navidock"}`, url)), true)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: wsKey, Rev: "r1", InsecureTLS: true}}
	r.call = func(ctx context.Context, env Env) error {
		var out struct {
			Version string `json:"version"`
		}
		if err := env.Call(ctx, "system.info", nil, &out); err != nil {
			return err
		}
		r.got.Store(out.Version)
		return nil
	}
	r.fetch = func(ctx context.Context, _ Card, env Env) (Value, error) {
		if err := r.call(ctx, env); err != nil {
			return Value{}, err
		}
		return listValue("ok"), nil
	}
	reg, err := NewRegistry(connFake{m: m, fetch: func(ctx context.Context, c Card, env Env) (Value, error) { return r.fetch(ctx, c, env) }})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return r
}

// run fetches a card; n makes the options (so the cache key) new.
func (r *wsRig) run(n int) Result {
	r.t.Helper()
	conn := r.conn
	conn.SecretRev = r.src["c1"].Rev
	return wait(r.t, r.fr.Start(Card{Type: "demo.card", Options: json.RawMessage(fmt.Sprintf(`{"n":%d}`, n)), Connection: &conn}))
}

func (r *wsRig) test(secret *Secret) *ErrorInfo {
	tester := testerFunc(func(ctx context.Context, _ Connection, env Env) error { return r.call(ctx, env) })
	return r.fr.TestConnection(r.t.Context(), tester, r.conn, &r.spec, secret)
}

func (r *wsRig) typed(key string) *Secret {
	return &Secret{Integration: "demo", Origin: r.conn.Origin, Value: key, InsecureTLS: true}
}

func wsCode(res Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

func newWSServer(t *testing.T, f *wsFake) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	return srv
}

func TestWSLoginSignsInAndCalls(t *testing.T) {
	f := &wsFake{}
	srv := newWSServer(t, f)
	r := newWSRig(t, srv.URL+"/nas/")
	if res := r.run(1); res.Error != nil {
		t.Fatalf("fetch: %+v", res.Error)
	}
	if got, _ := r.got.Load().(string); got != "TrueNAS-25.04" {
		t.Fatalf("version %q", got)
	}
	logins := f.loginList()
	if len(logins) != 1 || logins[0] != (wsLoginReq{User: "navidock", Key: wsKey, Mechanism: "API_KEY_PLAIN"}) {
		t.Fatalf("logins %+v", logins)
	}
	if len(f.paths) != 1 || f.paths[0] != "/nas/api/current" {
		t.Fatalf("paths %v", f.paths)
	}
	// AC7: compression is off, so the handshake offers no extension.
	if len(f.exts) != 1 || f.exts[0] != "" {
		t.Fatalf("extensions offered %q", f.exts)
	}
}

func TestWSLoginRefusesPlainHTTP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	r := newWSRig(t, srv.URL)
	r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: wsKey, Rev: "r1", InsecureTLS: true}
	if code := wsCode(r.run(1)); code != CodeNotConfigured {
		t.Fatalf("fetch: %q", code)
	}
	if info := r.test(r.typed(wsKey)); info == nil || info.Code != CodeNotConfigured {
		t.Fatalf("test: %+v", info)
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests to a plain http address", hits.Load())
	}
}

func TestWSLoginRefusalsCloseTheGate(t *testing.T) {
	for _, rt := range []string{"AUTH_ERR", "EXPIRED", "OTP_REQUIRED"} {
		t.Run(rt, func(t *testing.T) {
			f := &wsFake{loginType: rt, accept: wsKey}
			if rt == "AUTH_ERR" {
				f.accept = "another-key"
			}
			srv := newWSServer(t, f)
			r := newWSRig(t, srv.URL)
			for i := 1; i <= 5; i++ {
				if code := wsCode(r.run(i)); code != CodeUpstreamUnauthorized {
					t.Fatalf("fetch %d: %q", i, code)
				}
			}
			if n := len(f.loginList()); n != 1 {
				t.Fatalf("%d logins, want 1", n)
			}
			// A new secret revision tries again.
			f.mu.Lock()
			f.loginType, f.accept = "", ""
			f.mu.Unlock()
			r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: wsKey, Rev: "r2", InsecureTLS: true}
			if res := r.run(9); res.Error != nil {
				t.Fatalf("new secret: %+v", res.Error)
			}
		})
	}
}

func TestWSLoginBudgetLimitsParallelTests(t *testing.T) {
	f := &wsFake{accept: wsKey}
	srv := newWSServer(t, f)
	r := newWSRig(t, srv.URL)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.test(r.typed(fmt.Sprintf("wrong-key-guess-%d", i)))
		}()
	}
	wg.Wait()
	if n := len(f.loginList()); n > refusalBudget {
		t.Fatalf("%d logins, want at most %d", n, refusalBudget)
	}
}

func TestWSLoginKeyStaysOut(t *testing.T) {
	f := &wsFake{result: func(string) (any, map[string]any) { return map[string]any{"version": "echo " + wsKey}, nil }}
	srv := newWSServer(t, f)
	r := newWSRig(t, srv.URL)
	r.fetch = func(ctx context.Context, _ Card, env Env) (Value, error) {
		var out struct {
			Version string `json:"version"`
		}
		if err := env.Call(ctx, "system.info", nil, &out); err != nil {
			return Value{}, err
		}
		return listValue(out.Version), nil
	}
	var logs strings.Builder
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	res := r.run(1)
	if wsCode(res) != CodeInvalidValue {
		t.Fatalf("an echoed key: %+v", res)
	}
	if strings.Contains(fmt.Sprintf("%+v %v %s", res.Error, res.Value, logs.String()), wsKey) {
		t.Fatal("the key is in the result or the log")
	}
}

func TestWSLoginErrors(t *testing.T) {
	tests := []struct {
		name     string
		errname  string
		wantCode string
		wantPerm string
	}{
		{"no access", "EACCES", CodeMissingPermission, "READONLY_ADMIN"},
		{"not authenticated", "ENOTAUTHENTICATED", CodeMissingPermission, "READONLY_ADMIN"},
		{"no such method", "ENOMETHOD", CodeInvalidResponse, ""},
		{"other", "EFAULT", CodeUpstreamStatus, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &wsFake{result: func(string) (any, map[string]any) {
				return nil, map[string]any{"code": -32001, "message": "secret text " + wsKey, "data": map[string]any{"errname": tt.errname}}
			}}
			srv := newWSServer(t, f)
			r := newWSRig(t, srv.URL)
			res := r.run(1)
			if wsCode(res) != tt.wantCode || res.Error.Permission != tt.wantPerm {
				t.Fatalf("got %+v, want %s %s", res.Error, tt.wantCode, tt.wantPerm)
			}
		})
	}
}

func TestWSLoginHandshake(t *testing.T) {
	t.Run("a redirect is not followed", func(t *testing.T) {
		var target atomic.Int32
		other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { target.Add(1) }))
		t.Cleanup(other.Close)
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/api/current", http.StatusFound)
		}))
		t.Cleanup(srv.Close)
		r := newWSRig(t, srv.URL)
		if code := wsCode(r.run(1)); code != CodeInvalidResponse {
			t.Fatalf("code %q", code)
		}
		if target.Load() != 0 {
			t.Fatal("the redirect was followed")
		}
	})
	t.Run("a status maps like http", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
		t.Cleanup(srv.Close)
		r := newWSRig(t, srv.URL)
		if res := r.run(1); res.Error == nil || res.Error.Code != CodeUpstreamStatus || res.Error.Status != http.StatusNotFound {
			t.Fatalf("want upstream_status 404: %+v", res)
		}
	})
	t.Run("a message over 4 MiB", func(t *testing.T) {
		srv := newWSServer(t, &wsFake{big: true})
		r := newWSRig(t, srv.URL)
		if code := wsCode(r.run(1)); code != CodeInvalidResponse {
			t.Fatalf("code %q", code)
		}
	})
	t.Run("a link-local address is blocked", func(t *testing.T) {
		r := newWSRig(t, "https://169.254.169.254")
		if code := wsCode(r.run(1)); code != CodeBlockedAddress {
			t.Fatalf("code %q", code)
		}
	})
}

func TestWSLoginSpecRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(wsManifest(), both); len(is) != 0 {
		t.Fatalf("a valid wslogin manifest: %v", is)
	}
	sec := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"name set", func(m *Manifest) { sec(m).Name = "p" }, Problem{"connection.secret.name", "invalid_format"}},
		{"optional", func(m *Manifest) { sec(m).Optional = true }, Problem{"connection.secret.optional", "invalid_format"}},
		{"no userField", func(m *Manifest) { sec(m).UserField = "" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"a session spec", func(m *Manifest) { sec(m).Session = qbtSession() }, Problem{"connection.secret.session", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := wsManifest()
			tt.change(&m)
			if got := CheckManifest(m, both); !containsProblem(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("an http address is refused when saved", func(t *testing.T) {
		m := wsManifest()
		opts := json.RawMessage(`{"url":"http://nas.lan","user":"a"}`)
		got := CheckConnectionUser(m.Connection, opts, "connections[0].options")
		if len(got) != 1 || got[0].Path != "connections[0].options.url" || got[0].Code != "invalid_format" {
			t.Fatalf("problems %v", got)
		}
		if got := CheckConnectionUser(m.Connection, json.RawMessage(`{"url":"https://nas.lan","user":"a"}`), "p"); len(got) != 0 {
			t.Fatalf("https: %v", got)
		}
	})
}
