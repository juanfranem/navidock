package integration

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// connFake is an integration whose connections take a secret.
type connFake struct {
	m     Manifest
	fetch func(ctx context.Context, card Card, env Env) (Value, error)
}

func (f connFake) Manifest() Manifest { return f.m }
func (f connFake) Fetch(ctx context.Context, card Card, env Env) (Value, error) {
	return f.fetch(ctx, card, env)
}

// secretMap is a SecretSource in memory.
type secretMap map[string]Secret

func (s secretMap) Secret(id string) (Secret, bool) { v, ok := s[id]; return v, ok }

// seen records what reached a test server.
type seen struct {
	mu   sync.Mutex
	reqs []*http.Request
}

func (s *seen) add(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, r.Clone(context.Background()))
}
func (s *seen) get() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.reqs...)
}

func origin(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := Origin(u)
	if !ok {
		t.Fatalf("no origin for %s", raw)
	}
	return o
}

// secretFetcher builds a fetcher for an integration "demo" whose connection
// secret goes where sspec says, and whose Fetch runs fetch.
func secretFetcher(t *testing.T, sspec SecretSpec, src SecretSource, fetch func(context.Context, Card, Env) (Value, error)) *Fetcher {
	t.Helper()
	m := connManifest()
	sspec.LabelKey, sspec.HelpKey = "s.label", "s.help"
	m.Connection.Secret = &sspec
	reg, err := NewRegistry(connFake{m: m, fetch: fetch})
	if err != nil {
		t.Fatal(err)
	}
	return NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
}

func connCard(conn Connection) Card {
	return Card{Type: "demo.card", Options: json.RawMessage(`{}`), Connection: &conn}
}

// get fetches path and reads the body, failing the fetch on any error.
func get(ctx context.Context, env Env, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

func TestSecretGoesOnlyToItsOrigin(t *testing.T) {
	var other seen
	srvB := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other.add(r) }))
	defer srvB.Close()
	var own seen
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		own.add(r)
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/landed", http.StatusFound)
		case "/cross":
			http.Redirect(w, r, srvB.URL+"/elsewhere", http.StatusFound)
		}
	}))
	defer srvA.Close()
	conn := Connection{ID: "c1", Origin: origin(t, srvA.URL)}

	tests := []struct {
		name string
		spec SecretSpec
		// carries reports the secret a request carries, "" for none.
		carries func(r *http.Request) string
		want    string
	}{
		{
			"header with prefix", SecretSpec{In: SecretInHeader, Name: "Authorization", Prefix: "Bearer "},
			func(r *http.Request) string { return r.Header.Get("Authorization") }, "Bearer k-1",
		},
		{
			"header without prefix or suffix", SecretSpec{In: SecretInHeader, Name: "X-Api-Key"},
			func(r *http.Request) string { return r.Header.Get("X-Api-Key") }, "k-1",
		},
		{
			"header with prefix and suffix", SecretSpec{In: SecretInHeader, Name: "Authorization", Prefix: "MediaBrowser Token=\"", Suffix: "\""},
			func(r *http.Request) string { return r.Header.Get("Authorization") }, "MediaBrowser Token=\"k-1\"",
		},
		{
			"query", SecretSpec{In: SecretInQuery, Name: "api_key"},
			func(r *http.Request) string { return r.URL.Query().Get("api_key") }, "k-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own.reqs, other.reqs = nil, nil
			src := secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: "k-1", Rev: "r1"}}
			fr := secretFetcher(t, tt.spec, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
				for _, p := range []string{"/direct?x=1", "/same", "/cross"} {
					req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srvA.URL+p, nil)
					resp, err := env.NewHTTP().Do(req)
					if err != nil {
						return Value{}, err
					}
					_ = resp.Body.Close()
					// Fetch never sees the value: not on its request, nor on
					// the request the response points at.
					if tt.carries(req) != "" || tt.carries(resp.Request) != "" {
						return Value{}, invalidValue("the secret reached Fetch")
					}
				}
				return listValue("ok"), nil
			})
			if res := wait(t, fr.Start(connCard(conn))); res.Error != nil {
				t.Fatalf("result %+v", res)
			}
			got := map[string]string{}
			for _, r := range own.get() {
				got[r.URL.Path] = tt.carries(r)
			}
			for _, path := range []string{"/direct", "/same", "/landed", "/cross"} {
				if got[path] != tt.want {
					t.Errorf("%s carried %q, want %q", path, got[path], tt.want)
				}
			}
			if q := own.get()[0].URL.Query().Get("x"); q != "1" {
				t.Errorf("the request's own query was lost: x=%q", q)
			}
			reqs := other.get()
			if len(reqs) != 1 {
				t.Fatalf("other origin got %d requests, want 1", len(reqs))
			}
			if s := tt.carries(reqs[0]); s != "" {
				t.Errorf("redirect to another origin carried %q", s)
			}
		})
	}
}

func TestMissingSecretSendsNothing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	own := origin(t, srv.URL)
	conn := Connection{ID: "c1", Origin: own}
	spec := SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}
	for name, src := range map[string]SecretSource{
		"no store":          nil,
		"none saved":        secretMap{},
		"other integration": secretMap{"c1": {Integration: "other", Origin: own, Value: "k", Rev: "r"}},
		"other origin":      secretMap{"c1": {Integration: "demo", Origin: "http://other.example", Value: "k", Rev: "r"}},
	} {
		t.Run(name, func(t *testing.T) {
			fr := secretFetcher(t, spec, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
				return listValue("x"), get(ctx, env, srv.URL)
			})
			res := wait(t, fr.Start(connCard(conn)))
			if res.Error == nil || res.Error.Code != CodeMissingSecret {
				t.Fatalf("result %+v, want missing_secret", res)
			}
			if n := hits.Load(); n != 0 {
				t.Fatalf("%d requests sent without a secret", n)
			}
		})
	}
}

// An optional secret (ADR 0045): without one bound to the connection the
// fetch and the test run with no secret; a bound one is still injected.
func TestOptionalSecret(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got.add(r) }))
	defer srv.Close()
	own := origin(t, srv.URL)
	conn := Connection{ID: "c1", Origin: own}
	spec := SecretSpec{In: SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true}
	for name, tt := range map[string]struct {
		src  SecretSource
		want string
	}{
		"no store":     {nil, ""},
		"none saved":   {secretMap{}, ""},
		"other origin": {secretMap{"c1": {Integration: "demo", Origin: "http://other.example", Value: "k", Rev: "r"}}, ""},
		"bound":        {secretMap{"c1": {Integration: "demo", Origin: own, Value: "k", Rev: "r"}}, "Bearer k"},
	} {
		t.Run(name, func(t *testing.T) {
			got.mu.Lock()
			got.reqs = nil
			got.mu.Unlock()
			fr := secretFetcher(t, spec, tt.src, func(ctx context.Context, _ Card, env Env) (Value, error) {
				return listValue("x"), get(ctx, env, srv.URL)
			})
			if res := wait(t, fr.Start(connCard(conn))); res.Error != nil {
				t.Fatalf("result %+v", res)
			}
			reqs := got.get()
			if len(reqs) != 1 {
				t.Fatalf("%d requests, want 1", len(reqs))
			}
			if a := reqs[0].Header.Get("Authorization"); a != tt.want {
				t.Fatalf("Authorization %q, want %q", a, tt.want)
			}
		})
	}
	t.Run("test without a secret", func(t *testing.T) {
		got.mu.Lock()
		got.reqs = nil
		got.mu.Unlock()
		fr := secretFetcher(t, spec, nil, nil)
		tester := testerFunc(func(ctx context.Context, _ Connection, env Env) error { return get(ctx, env, srv.URL) })
		if info := fr.TestConnection(t.Context(), tester, conn, &spec, nil); info != nil {
			t.Fatalf("test: %+v", info)
		}
		if reqs := got.get(); len(reqs) != 1 || reqs[0].Header.Get("Authorization") != "" {
			t.Fatalf("requests %v", reqs)
		}
	})
}

// A transport error on a request carrying a query secret does not reveal it.
func TestSecretNotInErrors(t *testing.T) {
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := "http://" + l.Addr().String()
	_ = l.Close() // nothing listens: the request fails
	conn := Connection{ID: "c1", Origin: origin(t, addr)}
	src := secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: "very-secret-value", Rev: "r"}}
	var fetchErr error
	fr := secretFetcher(t, SecretSpec{In: SecretInQuery, Name: "key"}, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
		fetchErr = get(ctx, env, addr+"/x")
		return Value{}, fetchErr
	})
	res := wait(t, fr.Start(connCard(conn)))
	if res.Error == nil || fetchErr == nil {
		t.Fatalf("result %+v, want an error", res)
	}
	if strings.Contains(fetchErr.Error(), "very-secret-value") {
		t.Fatalf("error reveals the secret: %v", fetchErr)
	}
}

// M8f AC5: a value carrying the bound secret is refused, also when JSON
// escapes some of its characters; values without it pass.
func TestValueCarryingTheSecretIsRefused(t *testing.T) {
	conn := Connection{ID: "c1", Origin: "https://a.example"}
	for _, tt := range []struct {
		name, secret, shown, want string
	}{
		{"plain", "k-123456", "key k-123456!", CodeInvalidValue},
		{"escaped by JSON", `a<b>&"c\d`, `x a<b>&"c\d y`, CodeInvalidValue},
		{"absent", "k-123456", "k-12345 6", ""},
		// Shorter secrets would match ordinary text and JSON keys.
		{"too short to look for", "items", "items", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: tt.secret, Rev: "r"}}
			data, _ := json.Marshal(map[string]any{"items": []any{map[string]string{"title": tt.shown}}})
			fr := secretFetcher(t, SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}, src, func(context.Context, Card, Env) (Value, error) {
				return Value{Data: data}, nil
			})
			res := wait(t, fr.Start(connCard(conn)))
			switch {
			case tt.want == "" && res.Error != nil:
				t.Fatalf("result %+v, want a value", res)
			case tt.want != "" && (res.Error == nil || res.Error.Code != tt.want || res.Value != nil):
				t.Fatalf("result %+v, want %s", res, tt.want)
			}
		})
	}
}

func TestSecretRevisionChangesKey(t *testing.T) {
	a := connCard(Connection{ID: "c1", Origin: "https://a.example", SecretRev: "r1"})
	b := connCard(Connection{ID: "c1", Origin: "https://a.example", SecretRev: "r2"})
	if Key(a, "1") == Key(b, "1") {
		t.Fatal("a new secret revision kept the cache key")
	}
}

func TestTestConnectionInjectsSecret(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got.add(r) }))
	defer srv.Close()
	conn := Connection{ID: "draft", Origin: origin(t, srv.URL)}
	spec := SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}
	fr := secretFetcher(t, spec, nil, nil)
	tester := testerFunc(func(ctx context.Context, _ Connection, env Env) error { return get(ctx, env, srv.URL) })

	if info := fr.TestConnection(t.Context(), tester, conn, &spec, nil); info == nil || info.Code != CodeMissingSecret {
		t.Fatalf("no secret: %+v, want missing_secret", info)
	}
	if n := len(got.get()); n != 0 {
		t.Fatalf("%d requests without a secret", n)
	}
	sec := Secret{Integration: "demo", Origin: conn.Origin, Value: "draft-key"}
	if info := fr.TestConnection(t.Context(), tester, conn, &spec, &sec); info != nil {
		t.Fatalf("test failed: %+v", info)
	}
	if reqs := got.get(); len(reqs) != 1 || reqs[0].Header.Get("X-Api-Key") != "draft-key" {
		t.Fatalf("requests %v", reqs)
	}
	failing := testerFunc(func(context.Context, Connection, Env) error { return &Error{Code: CodeUpstreamStatus, Status: 401} })
	if info := fr.TestConnection(t.Context(), failing, conn, &spec, &sec); info == nil || info.Code != CodeUpstreamStatus || info.Status != 401 {
		t.Fatalf("failing test: %+v", info)
	}
}

type testerFunc func(ctx context.Context, conn Connection, env Env) error

func (f testerFunc) TestConnection(ctx context.Context, conn Connection, env Env) error {
	return f(ctx, conn, env)
}

// roundTripFunc is an http.RoundTripper made of a func.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Same host, other scheme: another origin, so no secret.
func TestSecretNotSentOverPlainHTTP(t *testing.T) {
	var got []string
	tr := secretTransport{
		base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			got = append(got, r.URL.Scheme+" "+r.Header.Get("X-Api-Key"))
			return &http.Response{StatusCode: 200, Body: http.NoBody, Request: r}, nil
		}),
		secret: boundSecret{spec: SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}, secret: Secret{Origin: "https://nas.lan", Value: "k"}},
	}
	for _, u := range []string{"https://nas.lan/a", "http://nas.lan/a"} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.Request != req {
			t.Fatal("the response points at the request carrying the secret")
		}
	}
	if strings.Join(got, ",") != "https k,http " {
		t.Fatalf("sent %q", got)
	}
}

func TestQuerySecretKeepsTheQuery(t *testing.T) {
	for raw, want := range map[string]string{
		"":                              "api_key=k%26v",
		"b=2&flag&a=x%20y":              "b=2&flag&a=x%20y&api_key=k%26v",
		"api_key=old&b=2&api%5Fkey=old": "b=2&api_key=k%26v",
	} {
		if got := withQueryParam(raw, "api_key", "k&v"); got != want {
			t.Errorf("withQueryParam(%q) = %q, want %q", raw, got, want)
		}
	}
}

// A secret saved while certificate checks were on is not sent once the
// connection skips them.
func TestSecretNotSentWithoutTLSChecks(t *testing.T) {
	src := secretMap{"c1": {Integration: "demo", Origin: "https://nas.lan", Value: "k", Rev: "r"}}
	fr := secretFetcher(t, SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}, src, func(context.Context, Card, Env) (Value, error) {
		return listValue("x"), nil
	})
	res := wait(t, fr.Start(connCard(Connection{ID: "c1", Origin: "https://nas.lan", InsecureTLS: true})))
	if res.Error == nil || res.Error.Code != CodeMissingSecret {
		t.Fatalf("result %+v, want missing_secret", res)
	}
}

// TestConnection waits for a fetch slot and runs under the fetch deadline.
func TestTestConnectionSharesSlotsAndDeadline(t *testing.T) {
	fr := secretFetcher(t, SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}, nil, nil)
	conn := Connection{ID: "c1", Origin: "https://nas.lan"}
	var ran atomic.Bool
	quick := testerFunc(func(context.Context, Connection, Env) error { ran.Store(true); return nil })
	for range cap(fr.sem) {
		fr.sem <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if info := fr.TestConnection(ctx, quick, conn, nil, nil); info == nil || ran.Load() {
		t.Fatalf("ran with every slot taken: %+v", info)
	}
	<-fr.sem
	if info := fr.TestConnection(t.Context(), quick, conn, nil, nil); info != nil || !ran.Load() {
		t.Fatalf("with a free slot: %+v", info)
	}

	fr.deadline = 50 * time.Millisecond
	slow := testerFunc(func(ctx context.Context, _ Connection, _ Env) error { <-ctx.Done(); return ctx.Err() })
	if info := fr.TestConnection(t.Context(), slow, conn, nil, nil); info == nil || info.Code != CodeUpstreamTimeout {
		t.Fatalf("slow tester: %+v", info)
	}
}
