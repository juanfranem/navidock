package integration

import (
	"context"
	"crypto/md5" //nolint:gosec // the Subsonic protocol demands md5(password+salt)
	"encoding/hex"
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

// M19a2 (issue #167 = A): the "subsonic" secret mode. A fake Subsonic server
// records every request; nothing leaves the process.

const subsonicPassword = "sup3r-s3cret"

type subsonicSrv struct {
	mu         sync.Mutex
	reqs       []*http.Request
	redirectTo string
}

func (s *subsonicSrv) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.reqs = append(s.reqs, r.Clone(context.Background()))
	to := s.redirectTo
	s.mu.Unlock()
	if r.URL.Path == "/redirect" {
		http.Redirect(w, r, to, http.StatusFound)
		return
	}
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func (s *subsonicSrv) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.reqs...)
}

func subsonicManifest() Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{LabelKey: "s.label", HelpKey: "s.help", In: SecretInSubsonic, UserField: "user"}
	return m
}

func newSubsonicRig(t *testing.T, srvURL string) *rig {
	t.Helper()
	r := &rig{t: t, clk: &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}, path: "/rest/ping"}
	m := subsonicManifest()
	r.spec = *m.Connection.Secret
	conn, err := ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"ana"}`, srvURL)), false)
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	r.src = secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: subsonicPassword, Rev: "r1"}}
	fetch := func(ctx context.Context, card Card, env Env) (Value, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(card.Connection.URL, "/")+r.path+"?f=json", nil)
		if err != nil {
			return Value{}, err
		}
		resp, err := env.HTTP.Do(req)
		if err != nil {
			return Value{}, err
		}
		if strings.Contains(req.URL.RawQuery, "t=") || strings.Contains(resp.Request.URL.RawQuery, "t=") {
			_ = resp.Body.Close()
			return Value{}, invalidValue("the token reached the integration")
		}
		if _, err := ReadBody(resp, 1<<16); err != nil {
			return Value{}, err
		}
		return listValue("ok"), nil
	}
	reg, err := NewRegistry(connFake{m: m, fetch: fetch})
	if err != nil {
		t.Fatal(err)
	}
	r.fr = NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: r.clk.now, Secrets: r.src})
	return r
}

func TestSubsonicSecretRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(subsonicManifest(), both); len(is) != 0 {
		t.Fatalf("a valid subsonic manifest: %v", is)
	}
	sec := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"name set", func(m *Manifest) { sec(m).Name = "p" }, Problem{"connection.secret.name", "invalid_format"}},
		{"prefix set", func(m *Manifest) { sec(m).Prefix = "x" }, Problem{"connection.secret.prefix", "invalid_format"}},
		{"optional", func(m *Manifest) { sec(m).Optional = true }, Problem{"connection.secret.optional", "invalid_format"}},
		{"a session spec", func(m *Manifest) { sec(m).Session = qbtSession() }, Problem{"connection.secret.session", "invalid_format"}},
		{"no userField", func(m *Manifest) { sec(m).UserField = "" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"userField names nothing", func(m *Manifest) { sec(m).UserField = "nope" }, Problem{"connection.secret.userField", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := subsonicManifest()
			tt.change(&m)
			if got := CheckManifest(m, both); !containsProblem(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSubsonicParams(t *testing.T) {
	sub := &subsonicSrv{}
	srv := httptest.NewServer(sub)
	t.Cleanup(srv.Close)
	r := newSubsonicRig(t, srv.URL)
	for i := range 3 {
		r.run(i)
	}
	reqs := sub.requests()
	if len(reqs) != 3 {
		t.Fatalf("%d requests, want 3", len(reqs))
	}
	salts := map[string]bool{}
	for _, req := range reqs {
		q := req.URL.Query()
		if q.Get("u") != "ana" || q.Get("f") != "json" {
			t.Fatalf("query %q", req.URL.RawQuery)
		}
		salt, token := q.Get("s"), q.Get("t")
		if len(salt) < 12 {
			t.Fatalf("salt %q too short", salt)
		}
		sum := md5.Sum([]byte(subsonicPassword + salt)) //nolint:gosec // see import
		if token != hex.EncodeToString(sum[:]) {
			t.Fatalf("token %q does not verify", token)
		}
		if strings.Contains(req.URL.String(), subsonicPassword) || q.Has("p") {
			t.Fatalf("the password is in the URL: %s", req.URL)
		}
		salts[salt] = true
	}
	if len(salts) != 3 {
		t.Fatalf("the salt repeated: %v", salts)
	}
}

func TestSubsonicRedirectAndMissingSecret(t *testing.T) {
	other := &subsonicSrv{}
	otherSrv := httptest.NewServer(other)
	t.Cleanup(otherSrv.Close)
	sub := &subsonicSrv{redirectTo: otherSrv.URL + "/rest/ping?f=json"}
	srv := httptest.NewServer(sub)
	t.Cleanup(srv.Close)

	t.Run("a redirect to another origin carries no u, s or t", func(t *testing.T) {
		r := newSubsonicRig(t, srv.URL)
		r.path = "/redirect"
		r.run(1)
		reqs := other.requests()
		if len(reqs) != 1 {
			t.Fatalf("other server saw %d requests", len(reqs))
		}
		q := reqs[0].URL.Query()
		if q.Has("u") || q.Has("s") || q.Has("t") {
			t.Fatalf("redirect carried credentials: %s", reqs[0].URL.RawQuery)
		}
	})
	t.Run("a secret bound to another origin: missing_secret and no request", func(t *testing.T) {
		before := len(sub.requests())
		r := newSubsonicRig(t, srv.URL)
		r.src["c1"] = Secret{Integration: "demo", Origin: "http://elsewhere.invalid", Value: subsonicPassword, Rev: "r1"}
		res := r.run(1)
		if res.Error == nil || res.Error.Code != CodeMissingSecret {
			t.Fatalf("got %+v", res.Error)
		}
		if len(sub.requests()) != before {
			t.Fatal("a request went out")
		}
	})
}
