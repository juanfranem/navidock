package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// M14a2 AC8 and AC9: HTTP Basic sign-in of ADR 0062. A fake service that
// answers 401 to a request without the right Authorization header and records
// every request; nothing leaves the process.

const basicPassword = "s3cret-päss"

type basicSrv struct {
	mu         sync.Mutex
	user, pass string
	reqs       []*http.Request
	// mode: "" answers 200 to the right header; "500" and "429" always fail;
	// "echo" puts the header and the password into its body.
	mode       string
	redirectTo string
	block      chan struct{}
	entered    chan struct{}
}

func newBasicSrv(t *testing.T) (*basicSrv, *httptest.Server) {
	t.Helper()
	b := &basicSrv{user: "ana", pass: basicPassword}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	return b, srv
}

func basicHeader(user, pass string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

func (b *basicSrv) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.reqs = append(b.reqs, r.Clone(context.Background()))
	mode, want, block, entered := b.mode, basicHeader(b.user, b.pass), b.block, b.entered
	b.mu.Unlock()
	if block != nil {
		if entered != nil {
			entered <- struct{}{}
		}
		<-block
	}
	if r.URL.Path == "/redirect" {
		http.Redirect(w, r, b.redirectTo, http.StatusFound)
		return
	}
	switch mode {
	case "500":
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	case "429":
		http.Error(w, "slow", http.StatusTooManyRequests)
		return
	}
	if r.Header.Get("Authorization") != want {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	if mode == "echo" {
		_, _ = fmt.Fprintf(w, "auth=%s pass=%s", r.Header.Get("Authorization"), b.pass)
		return
	}
	_, _ = io.WriteString(w, "v4.0.0")
}

func (b *basicSrv) set(f func()) { b.mu.Lock(); defer b.mu.Unlock(); f() }
func (b *basicSrv) count() int   { b.mu.Lock(); defer b.mu.Unlock(); return len(b.reqs) }
func (b *basicSrv) auths() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, r := range b.reqs {
		out = append(out, r.Header.Get("Authorization"))
	}
	return out
}

func basicManifest() Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{LabelKey: "s.label", HelpKey: "s.help", In: SecretInBasic, UserField: "user", Optional: true}
	return m
}

// basicRig is a fetcher for "demo" whose connection signs in with Basic.
type basicRig struct{ *rig }

func newBasicRig(t *testing.T, srvURL string) basicRig {
	t.Helper()
	r := &rig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}, path: "/rpc"}
	br := basicRig{r}
	m := basicManifest()
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"ana"}`, srvURL)), false)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: basicPassword, Rev: "r1"}}
	reg, err := NewRegistry(connFake{m: m, fetch: br.fetch})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return br
}

// fetch asks for r.path like an integration would, and fails when the header
// reaches it in any way.
func (r basicRig) fetch(ctx context.Context, card Card, env Env) (Value, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(card.Connection.URL, "/")+r.path, nil)
	if err != nil {
		return Value{}, err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return Value{}, err
	}
	if req.Header.Get("Authorization") != "" || resp.Request.Header.Get("Authorization") != "" {
		_ = resp.Body.Close()
		return Value{}, invalidValue("the header reached the integration")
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

func (r basicRig) tester() ConnectionTester {
	return testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		_, err := r.fetch(ctx, Card{Connection: &conn}, env)
		return err
	})
}

func (r basicRig) typed(pw string) *Secret {
	return &Secret{Integration: "demo", Origin: r.conn.Origin, Value: pw}
}

func (r basicRig) key() string { return SessionKey("demo", withRev(r.conn, "r1")) }

// AC8: the manifest check of Basic secrets.
func TestBasicSecretRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(basicManifest(), both); len(is) != 0 {
		t.Fatalf("a valid basic manifest: %v", is)
	}
	sec := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"name set", func(m *Manifest) { sec(m).Name = "X-Api-Key" }, Problem{"connection.secret.name", "invalid_format"}},
		{"prefix set", func(m *Manifest) { sec(m).Prefix = "Bearer " }, Problem{"connection.secret.prefix", "invalid_format"}},
		{"suffix set", func(m *Manifest) { sec(m).Suffix = "x" }, Problem{"connection.secret.suffix", "invalid_format"}},
		{"a session spec", func(m *Manifest) { sec(m).Session = qbtSession() }, Problem{"connection.secret.session", "invalid_format"}},
		{"userField names nothing", func(m *Manifest) { sec(m).UserField = "nope" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"userField names the url field", func(m *Manifest) { sec(m).UserField = "url" }, Problem{"connection.secret.userField", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := basicManifest()
			tt.change(&m)
			if got := CheckManifest(m, both); !containsProblem(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("no userField: an empty user name", func(t *testing.T) {
		m := basicManifest()
		sec(&m).UserField = ""
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
	})
}

func containsProblem(ps []Problem, want Problem) bool {
	for _, p := range ps {
		if p == want {
			return true
		}
	}
	return false
}

// AC8: what a request to the bound origin carries.
func TestBasicHeader(t *testing.T) {
	t.Run("UTF-8 user and password on every request, nothing in the URL", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.user = "ánä"
		r := newBasicRig(t, srv.URL)
		r.conn.Options = json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"ánä"}`, srv.URL))
		r.mustOK(1)
		r.mustOK(2)
		want := basicHeader("ánä", basicPassword)
		if got := b.auths(); len(got) != 2 || got[0] != want || got[1] != want {
			t.Fatalf("Authorization %q, want %q twice", got, want)
		}
		for _, req := range b.reqs {
			if strings.Contains(req.URL.String(), basicPassword) {
				t.Fatalf("password in the URL %s", req.URL)
			}
		}
	})
	t.Run("an empty user name is allowed", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.user = ""
		r := newBasicRig(t, srv.URL)
		r.conn.Options = json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL))
		r.mustOK(1)
		if got := b.auths(); len(got) != 1 || got[0] != basicHeader("", basicPassword) {
			t.Fatalf("Authorization %q", got)
		}
	})
	t.Run("no secret saved: no header, bare request", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		delete(r.src, "c1")
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		if got := b.auths(); len(got) != 1 || got[0] != "" {
			t.Fatalf("Authorization %q", got)
		}
		// Not a refusal of a password: nothing was sent, and the next fetch tries again.
		wantCode(t, r.run(2), CodeUpstreamUnauthorized)
		if b.count() != 2 {
			t.Fatalf("%d requests", b.count())
		}
	})
	t.Run("required: missing_secret before any request", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		delete(r.src, "c1")
		m := basicManifest()
		m.Connection.Secret.Optional = false
		reg, err := NewRegistry(connFake{m: m, fetch: r.fetch})
		if err != nil {
			t.Fatal(err)
		}
		r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{Now: r.clk.now, Secrets: r.src})
		wantCode(t, r.run(1), CodeMissingSecret)
		if b.count() != 0 {
			t.Fatal("a request without a required secret")
		}
	})
}

// AC8: a user name with ':' or a control character is refused when saved and
// nothing is sent for it.
func TestBasicUserName(t *testing.T) {
	spec := basicManifest().Connection
	for name, user := range map[string]string{
		"colon": "a:b", "newline": "a\nb", "tab": "a\tb", "NUL": "a\x00b", "DEL": "a\x7fb", "carriage return": "a\rb",
	} {
		t.Run(name, func(t *testing.T) {
			opts, _ := json.Marshal(map[string]string{"url": "http://nas.lan", "user": user})
			want := Problem{"connections[0].options.user", "invalid_format"}
			if got := CheckConnectionUser(spec, opts, "connections[0].options"); len(got) != 1 || got[0] != want {
				t.Fatalf("problems %v, want %v", got, want)
			}
			// A stored one that got past the check sends nothing.
			b, srv := newBasicSrv(t)
			r := newBasicRig(t, srv.URL)
			r.conn.Options = json.RawMessage(fmt.Sprintf(`{"url":%q,"user":%s}`, srv.URL, mustJSON(user)))
			wantCode(t, r.run(1), CodeNotConfigured)
			if b.count() != 0 {
				t.Fatal("sent a request for an invalid user name")
			}
		})
	}
	t.Run("good names", func(t *testing.T) {
		for _, user := range []string{"", "ana", "ánä ñ", "a b", "a;b@c.d"} {
			opts, _ := json.Marshal(map[string]string{"url": "http://nas.lan", "user": user})
			if got := CheckConnectionUser(spec, opts, "x"); len(got) != 0 {
				t.Fatalf("%q: %v", user, got)
			}
		}
	})
	t.Run("a connection without basic checks nothing", func(t *testing.T) {
		if got := CheckConnectionUser(sessionManifest().Connection, json.RawMessage(`{"user":"a:b"}`), "x"); len(got) != 0 {
			t.Fatalf("%v", got)
		}
	})
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// AC8: the header only reaches the connection's own origin.
func TestBasicLimits(t *testing.T) {
	t.Run("a redirect to another server arrives without the header", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		other, srv2 := newBasicSrv(t)
		b.redirectTo = srv2.URL + "/data"
		r := newBasicRig(t, srv.URL)
		r.path = "/redirect"
		res := r.run(1)
		if res.Error == nil {
			t.Fatalf("result %+v", res)
		}
		if other.count() != 1 || other.auths()[0] != "" {
			t.Fatalf("the second server saw %q", other.auths())
		}
		if b.auths()[0] != basicHeader("ana", basicPassword) {
			t.Fatalf("the first hop carried %q", b.auths()[0])
		}
	})
	t.Run("a connection moved to another server is missing_secret, no request", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		_, srv2 := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		r.mustOK(1)
		moved := r.conn
		moved.Origin, moved.URL = origin(t, srv2.URL), srv2.URL
		moved.SecretRev = "r1"
		res := wait(t, r.fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{"n":2}`), Connection: &moved}))
		wantCode(t, res, CodeMissingSecret)
		if b.count() != 1 {
			t.Fatal("a request went out for the moved connection")
		}
	})
	t.Run("insecureTls turned on is another binding", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		r.conn.InsecureTLS = true
		wantCode(t, r.run(1), CodeMissingSecret)
		if b.count() != 0 {
			t.Fatal("a request went out")
		}
	})
	t.Run("a server echoing the header or the password is invalid_value", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.mode = "echo"
		r := newBasicRig(t, srv.URL)
		r.body.Store(true)
		wantCode(t, r.run(1), CodeInvalidValue)
	})
	t.Run("a link-local address is blocked and nothing is sent", func(t *testing.T) {
		r := newBasicRig(t, "http://169.254.169.254")
		wantCode(t, r.run(1), CodeBlockedAddress)
	})
}

// A server that echoes only the Authorization header's base64.
func TestBasicEchoOfTheHeaderAlone(t *testing.T) {
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.TrimPrefix(r.Header.Get("Authorization"), "Basic "))
	}))
	defer srv.Close()
	srvURL = srv.URL
	r := newBasicRig(t, srvURL)
	r.body.Store(true)
	wantCode(t, r.run(1), CodeInvalidValue)
}

// AC9: the credential gate covers Basic.
func TestBasicGate(t *testing.T) {
	t.Run("a refused password is not sent again, however long it waits", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		r := newBasicRig(t, srv.URL)
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		for i := 2; i <= 21; i++ {
			wantCode(t, r.run(i), CodeUpstreamUnauthorized)
		}
		r.clk.add(30 * time.Hour)
		wantCode(t, r.run(22), CodeUpstreamUnauthorized)
		if b.count() != 1 {
			t.Fatalf("%d requests, want 1", b.count())
		}
	})
	t.Run("a new secret is a new key with an open gate", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		r := newBasicRig(t, srv.URL)
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		b.set(func() { b.pass = basicPassword })
		r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: basicPassword, Rev: "r2"}
		conn := r.conn
		conn.SecretRev = "r2"
		res := wait(t, r.fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{"n":2}`), Connection: &conn}))
		if res.Error != nil {
			t.Fatalf("%+v", res.Error)
		}
	})
	t.Run("ten fetches at once make one request", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		b.block, b.entered = make(chan struct{}), make(chan struct{}, 16)
		r := newBasicRig(t, srv.URL)
		pending := make([]Pending, 10)
		for i := range pending {
			pending[i] = r.fr.Start(r.card(i))
		}
		<-b.entered
		time.Sleep(50 * time.Millisecond)
		close(b.block)
		for i, p := range pending {
			wantCode(t, wait(t, p), CodeUpstreamUnauthorized)
			_ = i
		}
		if b.count() != 1 {
			t.Fatalf("%d requests, want 1", b.count())
		}
	})
	t.Run("a 401 after the password worked closes the gate", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		r.mustOK(1)
		r.mustOK(2)
		b.set(func() { b.pass = "changed-on-the-service" })
		wantCode(t, r.run(3), CodeUpstreamUnauthorized)
		n := b.count()
		wantCode(t, r.run(4), CodeUpstreamUnauthorized)
		if b.count() != n {
			t.Fatal("the closed gate let a request through")
		}
	})
	t.Run("network errors and 5xx are not refusals", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.mode = "500"
		r := newBasicRig(t, srv.URL)
		for i := 1; i <= 6; i++ {
			wantCode(t, r.run(i), CodeUpstreamStatus)
		}
		if b.count() != 6 {
			t.Fatalf("%d requests", b.count())
		}
		b.set(func() { b.mode = "" })
		r.mustOK(7)
	})
	t.Run("a 429 is not a refusal either", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.mode = "429"
		r := newBasicRig(t, srv.URL)
		wantCode(t, r.run(1), CodeUpstreamRateLimited)
		wantCode(t, r.run(2), CodeUpstreamRateLimited)
		if b.count() != 2 {
			t.Fatalf("%d requests", b.count())
		}
	})
	t.Run("a gate of a connection no card uses is forgotten", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		r := newBasicRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{r.key(): true})
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		r.fr.RetainSessions(map[string]bool{})
		r.fr.signIns.mu.Lock()
		defer r.fr.signIns.mu.Unlock()
		if len(r.fr.signIns.gates) != 0 || len(r.fr.signIns.verified) != 0 {
			t.Fatal("state of a removed connection kept")
		}
	})
}

// AC9: the Test button follows the rules of AC6.
func TestBasicTestConnection(t *testing.T) {
	t.Run("a typed secret works and leaves no trace", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: "wrong-saved", Rev: "r1"}
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(basicPassword)); info != nil {
			t.Fatalf("test with the typed password: %+v", info)
		}
		if b.count() != 2 {
			t.Fatalf("%d requests", b.count())
		}
		r.fr.signIns.mu.Lock()
		verified, g := len(r.fr.signIns.verified), r.fr.signIns.gates[r.key()]
		r.fr.signIns.mu.Unlock()
		if verified != 0 || g == nil || !g.refused {
			t.Fatalf("a typed secret touched the saved one's state: %d verified, gate %+v", verified, g)
		}
		wantCode(t, r.run(2), CodeUpstreamUnauthorized)
		if b.count() != 2 {
			t.Fatal("the card sent while its gate was closed")
		}
	})
	t.Run("a typed wrong password is reported", func(t *testing.T) {
		_, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed("nope-nope-nope")); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("test: %+v", info)
		}
	})
	t.Run("the saved secret forces one try while its gate is closed", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		r := newBasicRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{r.key(): true})
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		b.set(func() { b.pass = basicPassword }) // the user fixed it on the service
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, &saved); info != nil {
			t.Fatalf("test: %+v", info)
		}
		r.mustOK(2) // the gate is open again
		if b.count() != 3 {
			t.Fatalf("%d requests, want 3", b.count())
		}
	})
	t.Run("the forced try keeps the gate closed when it fails", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "never-matches"
		r := newBasicRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{r.key(): true})
		wantCode(t, r.run(1), CodeUpstreamUnauthorized)
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, &saved); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("test: %+v", info)
		}
		r.clk.add(10 * time.Hour)
		wantCode(t, r.run(2), CodeUpstreamUnauthorized)
		if b.count() != 2 {
			t.Fatalf("%d requests", b.count())
		}
	})
	t.Run("one budget with the session logins: four refusals, then nothing is sent", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		b.pass = "the-password-before"
		r := newBasicRig(t, srv.URL)
		wantCode(t, r.run(1), CodeUpstreamUnauthorized) // the card: refusal 1
		for i := range 3 {                              // Tests: refusals 2 to 4
			info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(fmt.Sprintf("wrong-guess-%d", i)))
			if info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("try %d: %+v", i, info)
			}
		}
		r.clk.add(10 * time.Minute) // waiting does not give the budget back
		saved := r.src["c1"]
		for name, secret := range map[string]*Secret{"typed": r.typed(basicPassword), "saved": &saved} {
			if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, secret); info == nil || info.Code != CodeUpstreamRateLimited {
				t.Fatalf("%s Test with the budget spent: %+v", name, info)
			}
		}
		if b.count() != 4 {
			t.Fatalf("%d requests, want the 4 of the budget", b.count())
		}
		// Two hours later the budget is back, and a request that works clears it.
		b.set(func() { b.pass = basicPassword })
		r.clk.add(2 * time.Hour)
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(basicPassword)); info != nil {
			t.Fatalf("after the window: %+v", info)
		}
		for i := range 4 {
			if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(fmt.Sprintf("again-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("a Test that worked did not clear the budget: %d: %+v", i, info)
			}
		}
	})
	t.Run("Tests in parallel keep to the budget", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		infos := make([]*ErrorInfo, 8)
		var wg sync.WaitGroup
		for i := range infos {
			wg.Add(1)
			go func() {
				defer wg.Done()
				infos[i] = r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(fmt.Sprintf("wrong-guess-%d", i)))
			}()
		}
		wg.Wait()
		if b.count() != refusalBudget {
			t.Fatalf("%d requests, want %d", b.count(), refusalBudget)
		}
	})
	t.Run("a Test on a stored good state clears nothing", func(t *testing.T) {
		b, srv := newBasicSrv(t)
		r := newBasicRig(t, srv.URL)
		r.fr.RetainSessions(map[string]bool{r.key(): true})
		r.mustOK(1) // verified
		for i := range refusalBudget - 1 {
			r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(fmt.Sprintf("wrong-%d", i)))
		}
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, &saved); info != nil {
			t.Fatalf("saved Test: %+v", info)
		}
		_ = b
		if r.fr.budget.reserve(r.conn.Origin, r.clk.now()) != true {
			t.Fatal("the budget has no slot left for the next probe")
		}
	})
}

// AC8: built-ins only (ADR 0062 Decision 7): a sourced integration gets
// missing_secret and sends nothing.
func TestBasicRefusedForPlugins(t *testing.T) {
	b, srv := newBasicSrv(t)
	m := basicManifest()
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"ana"}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	source := PluginSecretSource("github.com/example/plugin")
	src := secretMap{"c1": {Integration: "demo", Source: source, Origin: conn.Origin, Value: basicPassword, Rev: "r1"}}
	r := basicRig{&rig{t: t, path: "/rpc"}}
	reg, err := NewRegistryWithPlugins(nil, []Integration{sourcedFake{connFake{m: m, fetch: r.fetch}}})
	if err != nil {
		t.Fatal(err)
	}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{Secrets: src})
	wantCode(t, wait(t, fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{}`), Connection: &conn})), CodeMissingSecret)
	if b.count() != 0 {
		t.Fatal("a plugin's basic secret sent something")
	}
	// The Test path too.
	spec := *m.Connection.Secret
	secret := Secret{Integration: "demo", Source: source, Origin: conn.Origin, Value: basicPassword}
	info := fr.TestConnection(t.Context(), r.tester(), conn, &spec, &secret)
	if info == nil || info.Code != CodeMissingSecret || b.count() != 0 {
		t.Fatalf("test: %+v, %d requests", info, b.count())
	}
}

// Neither the password nor the header reaches a result, a log or an error.
func TestBasicNothingLeaks(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(old)

	b, srv := newBasicSrv(t)
	r := newBasicRig(t, srv.URL)
	r.mustOK(1)
	b.set(func() { b.pass = "changed-on-the-service" })
	res := r.run(2)
	wantCode(t, res, CodeUpstreamUnauthorized)
	info := r.fr.TestConnection(t.Context(), r.tester(), r.conn, &r.spec, r.typed(basicPassword))
	var out strings.Builder
	for _, v := range []any{res, info, r.fr.peek(r.card(2))} {
		out.WriteString(fmt.Sprint(v))
		raw, _ := json.Marshal(v)
		out.Write(raw)
	}
	out.WriteString(logs.String())
	for _, secret := range []string{basicPassword, base64.StdEncoding.EncodeToString([]byte("ana:" + basicPassword))} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("%q reached a result or a log: %s", secret, out.String())
		}
	}
}
