package integration

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/outbound"
)

// Tests of secret addresses (ADR 0063, M11e1): the connection's secret is the
// whole address and the host fetches it with Env.ReadAddress.

// transportOwn are headers Go's transport adds itself.
var transportOwn = map[string]bool{"Accept-Encoding": true, "Connection": true}

const addrToken = "private-TOKENTOKEN1234567890"

// addrManifest is connManifest with id and a connection whose secret is an
// address: no urlField, no origin, no fields.
func addrManifest(id string) Manifest {
	m := connManifest()
	m.ID = id
	m.Cards[0].Type = id + ".card"
	m.Connection = &ConnectionSpec{
		LabelKey: "conn",
		Secret:   &SecretSpec{LabelKey: "s.label", HelpKey: "s.help", In: SecretInAddress},
	}
	return m
}

func addrConn(id string) Connection {
	return Connection{ID: id, Integration: "demo", Options: json.RawMessage(`{}`), SecretRev: "r1"}
}

func addrSecret(value string) Secret {
	return Secret{Integration: "demo", In: SecretInAddress, Value: value, Rev: "r1"}
}

// addrFetcher registers one address integration "demo" running fetch.
func addrFetcher(t *testing.T, src SecretSource, fetch func(context.Context, Card, Env) (Value, error)) *Fetcher {
	t.Helper()
	reg, err := NewRegistry(connFake{m: addrManifest("demo"), fetch: fetch})
	if err != nil {
		t.Fatal(err)
	}
	return NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
}

// reader is a fetch func that calls ReadAddress once and keeps what came back.
type reader struct {
	req  AddressRequest
	id   string // connection id asked for; "" means the card's own
	body []byte
	err  error
}

func (r *reader) fetch(ctx context.Context, card Card, env Env) (Value, error) {
	id := r.id
	if id == "" {
		id = card.Connection.ID
	}
	r.body, r.err = env.ReadAddress(ctx, id, r.req)
	if r.err != nil {
		return Value{}, r.err
	}
	return Value{Data: json.RawMessage(`{"items":[{"title":"ok"}]}`)}, nil
}

func fetchNow(t *testing.T, fr *Fetcher, card Card) Result {
	t.Helper()
	res, ok := fr.Start(card).Wait(context.Background())
	if !ok {
		t.Fatal("no result")
	}
	return res
}

func errCode(res Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

// codeOnlyError fails unless err is an *Error with a nil cause (so no Go error
// text, which names the URL, can reach a log).
func codeOnlyError(t *testing.T, err error) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Err != nil {
		t.Fatalf("error %#v is not a code-only *Error", err)
	}
	return e
}

func TestAddressSpecRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if ps := CheckManifest(addrManifest("demo"), both); len(ps) != 0 {
		t.Fatalf("a valid address spec has problems: %v", ps)
	}
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"with urlField", func(m *Manifest) {
			m.Connection.Fields = []Field{{Key: "url", Type: FieldURL, LabelKey: "f.label", Required: true}}
			m.Connection.URLField = "url"
		}, Problem{"connection.urlField", "invalid_format"}},
		{"with origin", func(m *Manifest) { m.Connection.Origin = "https://a.example" }, Problem{"connection.origin", "invalid_format"}},
		{"with a name", func(m *Manifest) { m.Connection.Secret.Name = "X-Key" }, Problem{"connection.secret.name", "invalid_format"}},
		{"with a prefix", func(m *Manifest) { m.Connection.Secret.Prefix = "Bearer " }, Problem{"connection.secret.prefix", "invalid_format"}},
		{"with a suffix", func(m *Manifest) { m.Connection.Secret.Suffix = "x" }, Problem{"connection.secret.suffix", "invalid_format"}},
		{"optional", func(m *Manifest) { m.Connection.Secret.Optional = true }, Problem{"connection.secret.optional", "invalid_format"}},
		{"insecureTls", func(m *Manifest) { m.Connection.InsecureTLS = true }, Problem{"connection.insecureTls", "invalid_format"}},
		{"with a userField", func(m *Manifest) { m.Connection.Secret.UserField = "user" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"no secret, no urlField, no origin", func(m *Manifest) { m.Connection.Secret = nil }, Problem{"connection", "required"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := addrManifest("demo")
			tt.change(&m)
			if ps := CheckManifest(m, both); !slices.Contains(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
		})
	}
}

func TestResolveConnectionOfAnAddressSpec(t *testing.T) {
	conn, err := ResolveConnection(addrManifest("demo").Connection, "c1", json.RawMessage(`{}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if conn.Origin != "" || conn.URL != "" || conn.InsecureTLS {
		t.Fatalf("connection %+v: an address connection has no origin, URL or TLS opt-in", conn)
	}
}

func TestResolveConnectionRefusesAnEmptyOriginExceptForAddresses(t *testing.T) {
	spec := addrManifest("demo").Connection
	spec.Secret = &SecretSpec{LabelKey: "s.label", In: SecretInHeader, Name: "X-Key"}
	if _, err := ResolveConnection(spec, "c1", json.RawMessage(`{}`), false); err == nil {
		t.Fatal("a spec with neither urlField, origin nor address secret resolved")
	}
	spec.Secret = nil
	if _, err := ResolveConnection(spec, "c1", json.RawMessage(`{}`), false); err == nil {
		t.Fatal("a spec without a secret and an origin resolved")
	}
}

func TestReadAddressSendsOneGet(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.add(r)
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\n"))
	}))
	defer srv.Close()
	r := &reader{req: AddressRequest{Accept: "text/calendar, */*;q=0.1", MaxBytes: 1000}}
	var cardText string
	fr := addrFetcher(t, secretMap{"c1": addrSecret(srv.URL + "/cal/" + addrToken + "/basic.ics?x=1")}, func(ctx context.Context, card Card, env Env) (Value, error) {
		cardText = strings.Join([]string{card.Type, string(card.Options), card.Connection.ID, card.Connection.Origin, card.Connection.URL, string(card.Connection.Options), env.UserAgent}, "|")
		if env.HTTP == nil || env.ClientFor != nil {
			t.Error("Env.HTTP must exist and ClientFor must not")
		}
		return r.fetch(ctx, card, env)
	})
	if res := fetchNow(t, fr, connCard(addrConn("c1"))); res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if string(r.body) != "BEGIN:VCALENDAR\n" {
		t.Fatalf("body %q", r.body)
	}
	reqs := got.get()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	q := reqs[0]
	if q.Method != http.MethodGet || q.URL.Path != "/cal/"+addrToken+"/basic.ics" || q.URL.RawQuery != "x=1" {
		t.Fatalf("request %s %s", q.Method, q.URL)
	}
	if q.Header.Get("User-Agent") != "NaviDock/test" || q.Header.Get("Accept") != "text/calendar, */*;q=0.1" {
		t.Fatalf("headers %v", q.Header)
	}
	for name := range q.Header {
		if !addressHeaders[name] && !transportOwn[name] {
			t.Errorf("header %q sent", name)
		}
	}
	if strings.Contains(cardText, addrToken) || strings.Contains(cardText, srv.URL) {
		t.Fatalf("the integration's Card or Env holds the address: %s", cardText)
	}
}

func TestEnvHTTPOfAnAddressCardCarriesNoSecret(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got.add(r) }))
	defer srv.Close()
	fr := addrFetcher(t, secretMap{"c1": addrSecret(srv.URL + "/cal/" + addrToken)}, func(ctx context.Context, _ Card, env Env) (Value, error) {
		if err := get(ctx, env, srv.URL+"/plain"); err != nil {
			return Value{}, err
		}
		return Value{Data: json.RawMessage(`{"items":[]}`)}, nil
	})
	if res := fetchNow(t, fr, connCard(addrConn("c1"))); res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	for _, q := range got.get() {
		if q.URL.RawQuery != "" || strings.Contains(q.URL.Path, addrToken) || len(q.Header.Values("Authorization")) > 0 {
			t.Fatalf("request %s %v carries the secret", q.URL, q.Header)
		}
	}
}

func TestReadAddressErrorsAreCodesOnly(t *testing.T) {
	big := strings.Repeat("x", MaxAddressBody+1)
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	tests := []struct {
		name   string
		h      http.HandlerFunc
		req    AddressRequest
		id     string
		useURL string
		want   string
		status int
	}{
		{"over MaxBytes", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("0123456789A")) }, AddressRequest{MaxBytes: 10}, "", "", CodeInvalidResponse, 0},
		{"exactly MaxBytes", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("0123456789")) }, AddressRequest{MaxBytes: 10}, "", "", "", 0},
		{"over 2 MiB", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) }, AddressRequest{}, "", "", CodeInvalidResponse, 0},
		{"over 2 MiB with a larger ask", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) }, AddressRequest{MaxBytes: 10 << 20}, "", "", CodeInvalidResponse, 0},
		{"404", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }, AddressRequest{}, "", "", CodeUpstreamStatus, 404},
		{"500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, AddressRequest{}, "", "", CodeUpstreamStatus, 500},
		{"401", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }, AddressRequest{}, "", "", CodeUpstreamUnauthorized, 401},
		{"429", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }, AddressRequest{}, "", "", CodeUpstreamRateLimited, 429},
		{"another connection id", nil, AddressRequest{}, "other", "", CodeNotConfigured, 0},
		{"unprintable Accept", nil, AddressRequest{Accept: "text/\x01"}, "", "", CodeNotConfigured, 0},
		{"long Accept", nil, AddressRequest{Accept: strings.Repeat("a", 201)}, "", "", CodeNotConfigured, 0},
		{"unreachable", nil, AddressRequest{}, "", closedURL, CodeUpstreamUnreachable, 0},
		{"link-local", nil, AddressRequest{}, "", "http://169.254.169.254", CodeBlockedAddress, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := tt.useURL
			if tt.h != nil {
				srv := httptest.NewServer(tt.h)
				defer srv.Close()
				base = srv.URL
			}
			r := &reader{req: tt.req, id: tt.id}
			fr := addrFetcher(t, secretMap{"c1": addrSecret(base + "/cal/" + addrToken)}, r.fetch)
			res := fetchNow(t, fr, connCard(addrConn("c1")))
			if errCode(res) != tt.want {
				t.Fatalf("code %q, want %q", errCode(res), tt.want)
			}
			if tt.want == "" {
				return
			}
			e := codeOnlyError(t, r.err)
			if e.Status != tt.status {
				t.Errorf("status %d, want %d", e.Status, tt.status)
			}
			if strings.Contains(e.Error(), addrToken) {
				t.Errorf("error text %q holds the token", e.Error())
			}
		})
	}
}

func TestAddressWithoutAUsableSecretSendsNothing(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n.Add(1) }))
	defer srv.Close()
	addr := srv.URL + "/cal/" + addrToken
	other := addrSecret(addr)
	other.Integration = "peer"
	ambiguous := addrSecret(addr)
	ambiguous.In = SecretInAmbiguous
	asKey := addrSecret(addr)
	asKey.In = ""
	asKey.Origin = origin(t, srv.URL)
	tests := []struct {
		name string
		src  SecretSource
	}{
		{"none saved", secretMap{}},
		{"no source at all", nil},
		{"saved as a key", secretMap{"c1": asKey}},
		{"placement ambiguous", secretMap{"c1": ambiguous}},
		{"saved for another integration", secretMap{"c1": other}},
		{"saved for another connection", secretMap{"c2": addrSecret(addr)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &reader{}
			fr := addrFetcher(t, tt.src, r.fetch)
			if res := fetchNow(t, fr, connCard(addrConn("c1"))); errCode(res) != CodeMissingSecret {
				t.Fatalf("code %q, want missing_secret", errCode(res))
			}
			if n.Load() != 0 {
				t.Fatalf("%d requests were sent", n.Load())
			}
		})
	}
}

// A secret saved as an address is never sent as a header or a query
// parameter, and one saved as a key is never read as an address, whatever the
// integration's spec says now.
func TestPlacementDecidesWhatASecretIsUsedFor(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got.add(r) }))
	defer srv.Close()
	for _, spec := range []SecretSpec{
		{In: SecretInHeader, Name: "X-Api-Key"},
		{In: SecretInQuery, Name: "key"},
	} {
		sec := addrSecret(srv.URL + "/cal/" + addrToken)
		sec.Origin = origin(t, srv.URL)
		fr := secretFetcher(t, spec, secretMap{"c1": sec}, func(ctx context.Context, _ Card, env Env) (Value, error) {
			return Value{}, get(ctx, env, srv.URL+"/x")
		})
		conn := Connection{ID: "c1", Integration: "demo", Origin: sec.Origin, Options: json.RawMessage(`{"url":"` + srv.URL + `"}`), SecretRev: "r1"}
		if res := fetchNow(t, fr, connCard(conn)); errCode(res) != CodeMissingSecret {
			t.Fatalf("%s: code %q, want missing_secret", spec.In, errCode(res))
		}
	}
	if n := len(got.get()); n != 0 {
		t.Fatalf("%d requests were sent", n)
	}
}

func redirectServers(t *testing.T) (a, b *httptest.Server, seenA, seenB *seen) {
	t.Helper()
	seenA, seenB = &seen{}, &seen{}
	b = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenB.add(r)
		_, _ = w.Write([]byte("landed"))
	}))
	t.Cleanup(b.Close)
	a = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenA.add(r)
		switch r.URL.Path {
		case "/cross":
			http.Redirect(w, r, b.URL+"/landed", http.StatusFound)
		case "/same":
			http.Redirect(w, r, "/landed", http.StatusFound)
		case "/r1":
			http.Redirect(w, r, "/r2", http.StatusFound)
		case "/r2":
			http.Redirect(w, r, "/r3", http.StatusFound)
		case "/r3":
			http.Redirect(w, r, "/landed", http.StatusFound)
		case "/r0":
			http.Redirect(w, r, "/r1", http.StatusFound)
		case "/local":
			http.Redirect(w, r, b.URL+"/landed", http.StatusFound)
		case "/linklocal":
			http.Redirect(w, r, "http://169.254.169.254/latest", http.StatusFound)
		default:
			_, _ = w.Write([]byte("landed"))
		}
	}))
	t.Cleanup(a.Close)
	return a, b, seenA, seenB
}

func TestAddressRedirectsKeepNothingButTheSafeHeaders(t *testing.T) {
	a, _, seenA, seenB := redirectServers(t)
	for _, path := range []string{"/cross", "/same", "/r1"} {
		r := &reader{req: AddressRequest{Accept: "text/calendar"}}
		fr := addrFetcher(t, secretMap{"c1": addrSecret(a.URL + path)}, r.fetch)
		if res := fetchNow(t, fr, connCard(addrConn("c1"))); res.Error != nil || string(r.body) != "landed" {
			t.Fatalf("%s: %+v body %q", path, res.Error, r.body)
		}
	}
	for _, q := range append(seenA.get(), seenB.get()...) {
		if q.Header.Get("Referer") != "" {
			t.Errorf("%s carried Referer %q", q.URL, q.Header.Get("Referer"))
		}
		for name := range q.Header {
			if !addressHeaders[name] && !transportOwn[name] {
				t.Errorf("%s carried header %q", q.URL, name)
			}
		}
	}
	if len(seenB.get()) != 1 {
		t.Fatalf("the other host saw %d requests, want 1", len(seenB.get()))
	}
}

func TestAddressFollowsThreeRedirectsAndNotAFourth(t *testing.T) {
	a, _, _, _ := redirectServers(t)
	r := &reader{}
	fr := addrFetcher(t, secretMap{"c1": addrSecret(a.URL + "/r1")}, r.fetch)
	if res := fetchNow(t, fr, connCard(addrConn("c1"))); res.Error != nil {
		t.Fatalf("three redirects: %+v", res.Error)
	}
	r = &reader{}
	fr = addrFetcher(t, secretMap{"c1": addrSecret(a.URL + "/r0")}, r.fetch)
	res := fetchNow(t, fr, connCard(addrConn("c1")))
	if errCode(res) != CodeUpstreamStatus {
		t.Fatalf("a fourth redirect: code %q, want upstream_status", errCode(res))
	}
	_ = codeOnlyError(t, r.err)
}

func TestAddressNeverGoesFromHTTPSDownToHTTP(t *testing.T) {
	var plain seen
	h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { plain.add(r) }))
	defer h.Close()
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/down" {
			http.Redirect(w, r, h.URL+"/plain", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("secure"))
	}))
	defer tlsSrv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(tlsSrv.Certificate())
	defer outbound.SetRootsForTest(pool)()

	r := &reader{}
	fr := addrFetcher(t, secretMap{"c1": addrSecret(tlsSrv.URL + "/ok")}, r.fetch)
	if res := fetchNow(t, fr, connCard(addrConn("c1"))); res.Error != nil || string(r.body) != "secure" {
		t.Fatalf("https address: %+v body %q", res.Error, r.body)
	}
	r = &reader{}
	fr = addrFetcher(t, secretMap{"c1": addrSecret(tlsSrv.URL + "/down")}, r.fetch)
	if res := fetchNow(t, fr, connCard(addrConn("c1"))); errCode(res) != CodeBlockedAddress {
		t.Fatalf("https to http: code %q, want blocked_address", errCode(res))
	}
	_ = codeOnlyError(t, r.err)
	if n := len(plain.get()); n != 0 {
		t.Fatalf("the http server saw %d requests", n)
	}
}

func TestAddressRedirectsIntoTheLocalNetworkAndMetadataAreBlocked(t *testing.T) {
	a, _, _, seenB := redirectServers(t)
	defer outbound.SetPublicForTest(a.Listener.Addr().String())()
	for _, path := range []string{"/local", "/linklocal"} {
		r := &reader{}
		fr := addrFetcher(t, secretMap{"c1": addrSecret(a.URL + path)}, r.fetch)
		if res := fetchNow(t, fr, connCard(addrConn("c1"))); errCode(res) != CodeBlockedAddress {
			t.Fatalf("%s: code %q, want blocked_address", path, errCode(res))
		}
		_ = codeOnlyError(t, r.err)
	}
	if n := len(seenB.get()); n != 0 {
		t.Fatalf("the local server saw %d requests", n)
	}
}

// Two calls of one fetch use clients of their own: a public address read first
// does not stop a local one read second (ADR 0019 Q3 = B per address).
func TestEachAddressReadHasItsOwnClient(t *testing.T) {
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("pub")) }))
	defer public.Close()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("lan")) }))
	defer local.Close()
	defer outbound.SetPublicForTest(public.Listener.Addr().String())()

	var first, second []byte
	var err1, err2 error
	merge := connFake{m: mergeManifest(peerField("a", "demo", false), peerField("b", "peer", false)), fetch: func(ctx context.Context, _ Card, env Env) (Value, error) {
		first, err1 = env.ReadAddress(ctx, "ca", AddressRequest{})
		second, err2 = env.ReadAddress(ctx, "cb", AddressRequest{})
		return Value{Data: json.RawMessage(`{"items":[]}`)}, nil
	}}
	reg, err := NewRegistry(connFake{m: addrManifest("demo")}, connFake{m: addrManifest("peer")}, merge)
	if err != nil {
		t.Fatal(err)
	}
	src := secretMap{
		"ca": addrSecret(public.URL + "/a"),
		"cb": {Integration: "peer", In: SecretInAddress, Value: local.URL + "/b", Rev: "r1"},
	}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ca := Connection{ID: "ca", Integration: "demo", Options: json.RawMessage(`{}`), SecretRev: "r1"}
	cb := Connection{ID: "cb", Integration: "peer", Options: json.RawMessage(`{}`), SecretRev: "r1"}
	if res := fetchNow(t, fr, mergeCard(&ca, &cb)); res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if err1 != nil || err2 != nil || string(first) != "pub" || string(second) != "lan" {
		t.Fatalf("first %q %v, second %q %v", first, err1, second, err2)
	}
}

func TestAnAddressConnectionWithoutASecretFailsAlone(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { n.Add(1); _, _ = w.Write([]byte("ok")) }))
	defer srv.Close()
	var err1, err2 error
	merge := connFake{m: mergeManifest(peerField("a", "demo", false), peerField("b", "peer", false)), fetch: func(ctx context.Context, _ Card, env Env) (Value, error) {
		_, err1 = env.ReadAddress(ctx, "ca", AddressRequest{})
		_, err2 = env.ReadAddress(ctx, "cb", AddressRequest{})
		return Value{Data: json.RawMessage(`{"items":[]}`)}, nil
	}}
	reg, err := NewRegistry(connFake{m: addrManifest("demo")}, connFake{m: addrManifest("peer")}, merge)
	if err != nil {
		t.Fatal(err)
	}
	src := secretMap{"ca": addrSecret(srv.URL + "/a")}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ca := Connection{ID: "ca", Integration: "demo", Options: json.RawMessage(`{}`), SecretRev: "r1"}
	cb := Connection{ID: "cb", Integration: "peer", Options: json.RawMessage(`{}`)}
	if res := fetchNow(t, fr, mergeCard(&ca, &cb)); res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if err1 != nil || codeOf(err2) != CodeMissingSecret || n.Load() != 1 {
		t.Fatalf("err1 %v, err2 %v, requests %d", err1, err2, n.Load())
	}
}

func TestValueThatEchoesAnAddressIsRefused(t *testing.T) {
	addr := "https://cal.example/dav/" + addrToken + "/basic.ics?u=1"
	pq := "dav/" + addrToken + "/basic.ics?u=1"
	tests := []struct {
		title string
		bad   bool
	}{
		{"fine title", false},
		{"see " + addr, true},
		{"see " + url.QueryEscape(addr), true},
		{"see " + url.PathEscape(addr), true},
		{"see " + pq, true},
		{"see " + url.PathEscape(pq), true},
		{"see " + lowerHex(url.QueryEscape(pq)), true},
		{"see dav/short", false},
		{"see " + addrToken, true},
		{"see u=" + addrToken, true},
		{"see user@gmail.com", false}, // the account alone is too short to look for
		{"see dav/" + addrToken + "/", true},
		{"see " + url.QueryEscape(addrToken), true},
		{"see cal.example", false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			fr := addrFetcher(t, secretMap{"c1": addrSecret(addr)}, func(context.Context, Card, Env) (Value, error) {
				b, _ := json.Marshal(map[string]any{"items": []map[string]string{{"title": tt.title}}})
				return Value{Data: b}, nil
			})
			res := fetchNow(t, fr, connCard(addrConn("c1")))
			if got := errCode(res) == CodeInvalidValue; got != tt.bad {
				t.Fatalf("code %q, refused = %v, want %v", errCode(res), got, tt.bad)
			}
		})
	}
}

func TestValueThatEchoesADecodedPartOfAnAddressIsRefused(t *testing.T) {
	addr := "https://cal.example/ical/user%40gmail.com/" + addrToken + "/basic.ics?key=abcdefghijklmnop1&x=short"
	tests := []struct {
		title string
		bad   bool
	}{
		{"see ical/user@gmail.com/" + addrToken + "/basic.ics", true}, // decoded path
		{"see " + addrToken, true},                                    // one segment
		{"see abcdefghijklmnop1", true},                               // one query value
		{"see user@gmail.com", false},                                 // shorter than 16 bytes
		{"see user%40gmail.com", true},                                // the escaped segment is exactly 16 bytes
		{"see short", false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			fr := addrFetcher(t, secretMap{"c1": addrSecret(addr)}, func(context.Context, Card, Env) (Value, error) {
				b, _ := json.Marshal(map[string]any{"items": []map[string]string{{"title": tt.title}}})
				return Value{Data: b}, nil
			})
			res := fetchNow(t, fr, connCard(addrConn("c1")))
			if got := errCode(res) == CodeInvalidValue; got != tt.bad {
				t.Fatalf("code %q, refused = %v, want %v", errCode(res), got, tt.bad)
			}
		})
	}
}

// addrTester makes the fake integration testable: the body must look like a
// calendar.
type addrTester struct{ Integration }

func (addrTester) TestConnection(ctx context.Context, conn Connection, env Env) error {
	body, err := env.ReadAddress(ctx, conn.ID, AddressRequest{Accept: "text/calendar"})
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(body), "BEGIN:VCALENDAR") {
		return &Error{Code: CodeInvalidResponse}
	}
	return nil
}

func TestTestConnectionReadsATypedAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"))
		case "/page":
			_, _ = w.Write([]byte("<html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	m := addrManifest("demo")
	fr := addrFetcher(t, secretMap{}, nil)
	tester := addrTester{connFake{m: m}}
	conn := Connection{ID: "c1", Integration: "demo", Options: json.RawMessage(`{}`)}
	tests := []struct {
		name   string
		secret *Secret
		want   string
		status int
	}{
		{"typed, works", &Secret{Integration: "demo", In: SecretInAddress, Value: srv.URL + "/ok"}, "", 0},
		{"typed, 404", &Secret{Integration: "demo", In: SecretInAddress, Value: srv.URL + "/gone/" + addrToken}, CodeUpstreamStatus, 404},
		{"typed, not a calendar", &Secret{Integration: "demo", In: SecretInAddress, Value: srv.URL + "/page"}, CodeInvalidResponse, 0},
		{"typed, link-local", &Secret{Integration: "demo", In: SecretInAddress, Value: "http://169.254.169.254/x"}, CodeBlockedAddress, 0},
		{"nothing saved or typed", nil, CodeMissingSecret, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := fr.TestConnection(context.Background(), tester, conn, m.Connection.Secret, tt.secret)
			got := ""
			if info != nil {
				got = info.Code
				if info.Status != tt.status {
					t.Errorf("status %d, want %d", info.Status, tt.status)
				}
			}
			if got != tt.want {
				t.Fatalf("code %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBoundToSpec(t *testing.T) {
	addrSpec := &SecretSpec{In: SecretInAddress}
	keySpec := &SecretSpec{In: SecretInHeader, Name: "X-Api-Key"}
	conn := Connection{ID: "c", Origin: "https://a.example"}
	noOrigin := Connection{ID: "c"}
	tests := []struct {
		name string
		s    Secret
		conn Connection
		spec *SecretSpec
		want bool
	}{
		{"address as address", Secret{Integration: "demo", In: SecretInAddress}, noOrigin, addrSpec, true},
		{"address, connection with an origin", Secret{Integration: "demo", In: SecretInAddress}, conn, addrSpec, false},
		{"address, other integration", Secret{Integration: "x", In: SecretInAddress}, noOrigin, addrSpec, false},
		{"address, other source", Secret{Integration: "demo", Source: "github.com/a/b", In: SecretInAddress}, noOrigin, addrSpec, false},
		{"key as address", Secret{Integration: "demo"}, noOrigin, addrSpec, false},
		{"ambiguous as address", Secret{Integration: "demo", In: SecretInAmbiguous}, noOrigin, addrSpec, false},
		{"key as key", Secret{Integration: "demo", Origin: "https://a.example"}, conn, keySpec, true},
		{"address as key", Secret{Integration: "demo", Origin: "https://a.example", In: SecretInAddress}, conn, keySpec, false},
		{"ambiguous as key", Secret{Integration: "demo", Origin: "https://a.example", In: SecretInAmbiguous}, conn, keySpec, false},
	}
	for _, tt := range tests {
		if got := tt.s.BoundToSpec("demo", "", tt.conn, tt.spec); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Key does not change for cards without an address connection: the digests were
// computed before ADR 0063 and pinned.
func TestKeyIsUnchangedByAddressSecrets(t *testing.T) {
	plain := Card{Type: "demo.card", Options: json.RawMessage(`{"a": 1}`)}
	withConn := Card{Type: "demo.card", Options: json.RawMessage(`{"a": 1}`), Connection: &Connection{
		ID: "c1", Options: json.RawMessage(`{"url": "https://a.example"}`), InsecureTLS: true, SecretRev: "r1"}}
	for name, tt := range map[string]struct {
		card Card
		want string
	}{
		"without a connection": {plain, pinnedKeyPlain},
		"with a classic one":   {withConn, pinnedKeyConn},
	} {
		if got := Key(tt.card, "1.0.0"); got != tt.want {
			t.Errorf("%s: key %s, want %s", name, got, tt.want)
		}
	}
}

const (
	pinnedKeyPlain = "695b8c3636c1867dd06a5876009dea54fe21b3d96e8388714b10954222d72201"
	pinnedKeyConn  = "d2bebaee514abf73e422d165a6dbb9f276130a16828e97adaaf1782c0ed892b0"
)
