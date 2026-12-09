package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Tests of cards with several connections (ADR 0060, M12c AC3 and AC4): the
// card "merge.card" has two optional connection fields, a (integration
// "demo") and b (integration "peer"); both integrations take an X-Api-Key
// header secret.

// codeOf is the code of an *Error, "" for nil or another error.
func codeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func mergeCard(a, b *Connection) Card {
	conns := map[string]Connection{}
	if a != nil {
		conns["a"] = *a
	}
	if b != nil {
		conns["b"] = *b
	}
	return Card{Type: "merge.card", Options: json.RawMessage(`{}`), Connections: conns}
}

// mergeFetcher registers demo, peer and merge, the last running fetch.
func mergeFetcher(t *testing.T, src SecretSource, fetch func(context.Context, Card, Env) (Value, error)) *Fetcher {
	t.Helper()
	merge := connFake{m: mergeManifest(peerField("a", "demo", false), peerField("b", "peer", false)), fetch: fetch}
	reg, err := NewRegistry(connFake{m: connManifest(), fetch: nil}, connFake{m: peerManifest(), fetch: nil}, merge)
	if err != nil {
		t.Fatal(err)
	}
	return NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
}

// keyServer records the X-Api-Key of every request by path.
type keyServer struct {
	*httptest.Server
	seen
}

func newKeyServer(t *testing.T, h http.HandlerFunc) *keyServer {
	t.Helper()
	ks := &keyServer{}
	ks.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ks.add(r)
		if h != nil {
			h(w, r)
		}
	}))
	t.Cleanup(ks.Close)
	return ks
}

func (k *keyServer) keys() map[string]string {
	out := map[string]string{}
	for _, r := range k.get() {
		out[r.URL.Path] = r.Header.Get("X-Api-Key")
	}
	return out
}

func connAt(t *testing.T, id, integ, rawURL string) *Connection {
	t.Helper()
	return &Connection{ID: id, Integration: integ, Origin: origin(t, rawURL),
		Options: json.RawMessage(`{"url":"` + rawURL + `"}`)}
}

func doGet(ctx context.Context, c *http.Client, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func TestEachConnectionClientSendsItsOwnKeyOnly(t *testing.T) {
	var b *keyServer
	a := newKeyServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/to-b" {
			http.Redirect(w, r, b.URL+"/landed-from-a", http.StatusFound)
		}
	})
	b = newKeyServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/to-a" {
			http.Redirect(w, r, a.URL+"/landed-from-b", http.StatusFound)
		}
	})
	ca, cb := connAt(t, "ca", "demo", a.URL), connAt(t, "cb", "peer", b.URL)
	src := secretMap{
		"ca": {Integration: "demo", Origin: ca.Origin, Value: "key-of-demo", Rev: "r1"},
		"cb": {Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"},
	}
	fr := mergeFetcher(t, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
		clientA, err := env.ClientFor("a")
		if err != nil {
			return Value{}, err
		}
		clientB, err := env.ClientFor("b")
		if err != nil {
			return Value{}, err
		}
		if clientA == clientB {
			return Value{}, invalidValue("one client for two connections")
		}
		for _, step := range []struct {
			c   *http.Client
			url string
		}{
			{clientA, a.URL + "/direct"}, {clientA, a.URL + "/to-b"},
			{clientB, b.URL + "/direct"}, {clientB, b.URL + "/to-a"},
			// The shared client carries no secret at all.
			{env.HTTP, a.URL + "/plain"}, {env.HTTP, b.URL + "/plain"},
			// A client used for the other app's address sends nothing there.
			{clientA, b.URL + "/misdirected"}, {clientB, a.URL + "/misdirected"},
		} {
			if err := doGet(ctx, step.c, step.url); err != nil {
				return Value{}, err
			}
		}
		if _, err := env.ClientFor("c"); codeOf(err) != CodeNotConfigured {
			return Value{}, invalidValue("a key the card does not have gave %v", err)
		}
		return listValue("ok"), nil
	})
	if res := wait(t, fr.Start(mergeCard(ca, cb))); res.Error != nil {
		t.Fatalf("result %+v", res)
	}
	wantA := map[string]string{"/direct": "key-of-demo", "/to-b": "key-of-demo", "/plain": "", "/landed-from-b": "", "/misdirected": ""}
	wantB := map[string]string{"/direct": "key-of-peer", "/to-a": "key-of-peer", "/plain": "", "/landed-from-a": "", "/misdirected": ""}
	for name, tc := range map[string]struct {
		srv  *keyServer
		want map[string]string
	}{"demo server": {a, wantA}, "peer server": {b, wantB}} {
		got := tc.srv.keys()
		for path, key := range tc.want {
			if g, ok := got[path]; !ok || g != key {
				t.Errorf("%s: %s carried %q (seen %v), want %q", name, path, g, ok, key)
			}
		}
		if len(got) != len(tc.want) {
			t.Errorf("%s saw %v", name, got)
		}
	}
}

// Two apps behind one reverse proxy share an origin: each key still travels
// only on its own connection's client, so only on its own sub-path.
func TestConnectionsOnOneOriginKeepTheirKeysApart(t *testing.T) {
	srv := newKeyServer(t, nil)
	ca := &Connection{ID: "ca", Integration: "demo", Origin: origin(t, srv.URL), Options: json.RawMessage(`{"url":"` + srv.URL + `/sonarr"}`)}
	cb := &Connection{ID: "cb", Integration: "peer", Origin: origin(t, srv.URL), Options: json.RawMessage(`{"url":"` + srv.URL + `/radarr"}`)}
	src := secretMap{
		"ca": {Integration: "demo", Origin: ca.Origin, Value: "key-of-demo", Rev: "r1"},
		"cb": {Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"},
	}
	fr := mergeFetcher(t, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
		for key, path := range map[string]string{"a": "/sonarr/api/v3/calendar", "b": "/radarr/api/v3/calendar"} {
			c, err := env.ClientFor(key)
			if err != nil {
				return Value{}, err
			}
			if err := doGet(ctx, c, srv.URL+path); err != nil {
				return Value{}, err
			}
		}
		return listValue("ok"), nil
	})
	if res := wait(t, fr.Start(mergeCard(ca, cb))); res.Error != nil {
		t.Fatalf("result %+v", res)
	}
	got := srv.keys()
	if got["/sonarr/api/v3/calendar"] != "key-of-demo" || got["/radarr/api/v3/calendar"] != "key-of-peer" || len(got) != 2 {
		t.Fatalf("keys by path: %v", got)
	}
}

// A connection whose secret is missing, saved for another integration,
// source or origin, or whose origin changed, fails alone: ClientFor says
// missing_secret, nothing reaches that server, the other still answers.
func TestAConnectionWithoutAUsableSecretFailsAlone(t *testing.T) {
	good := newKeyServer(t, nil)
	var bad atomic.Int32
	badSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { bad.Add(1) }))
	defer badSrv.Close()
	cb := connAt(t, "cb", "peer", good.URL)
	ca := connAt(t, "ca", "demo", badSrv.URL)
	okSecret := Secret{Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"}
	for name, src := range map[string]SecretSource{
		"none saved":            secretMap{"cb": okSecret},
		"no store":              nil,
		"another integration":   secretMap{"cb": okSecret, "ca": {Integration: "peer", Origin: ca.Origin, Value: "key-of-demo", Rev: "r"}},
		"another source":        secretMap{"cb": okSecret, "ca": {Integration: "demo", Source: "plugin:x", Origin: ca.Origin, Value: "key-of-demo", Rev: "r"}},
		"origin changed":        secretMap{"cb": okSecret, "ca": {Integration: "demo", Origin: "http://other.example", Value: "key-of-demo", Rev: "r"}},
		"saved with TLS checks": secretMap{"cb": okSecret, "ca": {Integration: "demo", Origin: ca.Origin, Value: "key-of-demo", Rev: "r"}},
	} {
		t.Run(name, func(t *testing.T) {
			bad.Store(0)
			card := mergeCard(ca, cb)
			if name == "saved with TLS checks" {
				c := *ca
				c.InsecureTLS = true // now skips checks; the saved secret did not
				card = mergeCard(&c, cb)
			}
			fr := mergeFetcher(t, src, func(ctx context.Context, _ Card, env Env) (Value, error) {
				if _, err := env.ClientFor("a"); codeOf(err) != CodeMissingSecret {
					return Value{}, invalidValue("ClientFor(a) = %v, want missing_secret", err)
				}
				c, err := env.ClientFor("b")
				if err != nil {
					return Value{}, err
				}
				return listValue("b answered"), doGet(ctx, c, good.URL+"/ok")
			})
			if name == "no store" {
				// nothing is bound for b either: it fails alone as well
				res := wait(t, fr.Start(card))
				if res.Error == nil {
					t.Fatalf("result %+v", res)
				}
				if bad.Load() != 0 {
					t.Fatalf("%d requests sent without a secret", bad.Load())
				}
				return
			}
			res := wait(t, fr.Start(card))
			if res.Error != nil || res.Value == nil {
				t.Fatalf("result %+v", res)
			}
			if bad.Load() != 0 {
				t.Fatalf("%d requests reached the connection without a usable secret", bad.Load())
			}
		})
	}
	if got := good.keys()["/ok"]; got != "key-of-peer" {
		t.Errorf("the other connection carried %q", got)
	}
}

// A value that contains any of the bound secrets is invalid_value.
func TestValueCarryingAnyBoundSecretIsRefused(t *testing.T) {
	a, b := newKeyServer(t, nil), newKeyServer(t, nil)
	ca, cb := connAt(t, "ca", "demo", a.URL), connAt(t, "cb", "peer", b.URL)
	src := secretMap{
		"ca": {Integration: "demo", Origin: ca.Origin, Value: "key-of-demo", Rev: "r1"},
		"cb": {Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"},
	}
	for _, leaked := range []string{"key-of-demo", "key-of-peer", "prefix key-of-peer suffix"} {
		t.Run(leaked, func(t *testing.T) {
			fr := mergeFetcher(t, src, func(context.Context, Card, Env) (Value, error) {
				return listValue(leaked), nil
			})
			res := wait(t, fr.Start(mergeCard(ca, cb)))
			if res.Error == nil || res.Error.Code != CodeInvalidValue {
				t.Fatalf("result %+v, want invalid_value", res)
			}
		})
	}
	fr := mergeFetcher(t, src, func(context.Context, Card, Env) (Value, error) { return listValue("fine"), nil })
	if res := wait(t, fr.Start(mergeCard(ca, cb))); res.Error != nil {
		t.Fatalf("result %+v", res)
	}
}

// The field → integration link is compiled in: a connection of another
// integration under a field is refused at fetch time, with no request.
func TestConnectionOfTheWrongIntegrationIsRefusedAtFetch(t *testing.T) {
	a := newKeyServer(t, nil)
	wrong := connAt(t, "ca", "peer", a.URL) // field a wants "demo"
	src := secretMap{"ca": {Integration: "peer", Origin: wrong.Origin, Value: "key-of-peer", Rev: "r1"}}
	var ran atomic.Bool
	fr := mergeFetcher(t, src, func(context.Context, Card, Env) (Value, error) { ran.Store(true); return listValue("x"), nil })
	res := wait(t, fr.Start(mergeCard(wrong, nil)))
	if res.Error == nil || res.Error.Code != CodeInvalidOptions || ran.Load() {
		t.Fatalf("result %+v, fetch ran %v", res, ran.Load())
	}
	// A connection under a key that is not a connection field at all.
	card := mergeCard(nil, nil)
	card.Connections = map[string]Connection{"zz": *connAt(t, "ca", "demo", a.URL)}
	if res := wait(t, fr.Start(card)); res.Error == nil || res.Error.Code != CodeInvalidOptions || ran.Load() {
		t.Fatalf("result %+v", res)
	}
	if n := len(a.get()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

func TestKeyOfACardWithConnections(t *testing.T) {
	a := func() Card {
		return mergeCard(
			&Connection{ID: "ca", Integration: "demo", Options: json.RawMessage(`{"url":"https://a.lan"}`), Origin: "https://a.lan"},
			&Connection{ID: "cb", Integration: "peer", Options: json.RawMessage(`{"url":"https://b.lan"}`), Origin: "https://b.lan"})
	}
	k := Key(a(), "1")
	if Key(a(), "1") != k {
		t.Fatal("identical cards, different keys")
	}
	changes := map[string]func(c *Card){
		"id of a": func(c *Card) { x := c.Connections["a"]; x.ID = "cz"; c.Connections["a"] = x },
		"options of b": func(c *Card) {
			x := c.Connections["b"]
			x.Options = json.RawMessage(`{"url":"https://z.lan"}`)
			c.Connections["b"] = x
		},
		"insecureTls":     func(c *Card) { x := c.Connections["b"]; x.InsecureTLS = true; c.Connections["b"] = x },
		"secret rev of a": func(c *Card) { x := c.Connections["a"]; x.SecretRev = "4f9c1e7a20b3d865"; c.Connections["a"] = x },
		"secret rev of b": func(c *Card) { x := c.Connections["b"]; x.SecretRev = "4f9c1e7a20b3d865"; c.Connections["b"] = x },
		"b emptied":       func(c *Card) { delete(c.Connections, "b") },
		"a emptied":       func(c *Card) { delete(c.Connections, "a") },
		"swapped fields": func(c *Card) {
			c.Connections["a"], c.Connections["b"] = c.Connections["b"], c.Connections["a"]
		},
	}
	for name, change := range changes {
		c := a()
		change(&c)
		if Key(c, "1") == k {
			t.Errorf("%s: same key", name)
		}
	}
	c := a()
	x := c.Connections["a"]
	x.Options = json.RawMessage("{\n  \"url\": \"https://a.lan\"\n}")
	c.Connections["a"] = x
	if Key(c, "1") != k {
		t.Error("layout changed the key")
	}
	// The name of a single (classic) connection is not part of the key.
	one := Card{Type: "demo.card", Connection: &Connection{ID: "c1"}}
	named := Card{Type: "demo.card", Connection: &Connection{ID: "c1", Name: "Home"}}
	if Key(one, "1") != Key(named, "1") {
		t.Error("the name of the single connection changed the key")
	}
	// Filling a field the other way round is not the same card either.
	onlyA := mergeCard(&Connection{ID: "c1", Integration: "demo"}, nil)
	onlyB := mergeCard(nil, &Connection{ID: "c1", Integration: "peer"})
	if Key(onlyA, "1") == Key(onlyB, "1") {
		t.Error("one connection in field a or in field b: same key")
	}
}

// Saving a secret for one of the connections changes its revision, so the
// card is fetched again; Retain drops the entry of a removed card.
func TestSecretRevisionOfAnyConnectionRefetches(t *testing.T) {
	var calls atomic.Int32
	fr := mergeFetcher(t, nil, func(context.Context, Card, Env) (Value, error) {
		calls.Add(1)
		return listValue("x"), nil
	})
	ca := &Connection{ID: "ca", Integration: "demo", Origin: "https://a.lan", Options: json.RawMessage(`{"url":"https://a.lan"}`)}
	cb := &Connection{ID: "cb", Integration: "peer", Origin: "https://b.lan", Options: json.RawMessage(`{"url":"https://b.lan"}`)}
	// no secret needed: make the secrets optional by dropping the spec? Use
	// bound secrets instead.
	src := secretMap{
		"ca": {Integration: "demo", Origin: ca.Origin, Value: "key-of-demo", Rev: "r1"},
		"cb": {Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"},
	}
	fr.secrets = src
	ca.SecretRev, cb.SecretRev = "r1", "r1"
	card := mergeCard(ca, cb)
	wait(t, fr.Start(card))
	wait(t, fr.Start(card))
	if calls.Load() != 1 {
		t.Fatalf("%d fetches for the same card", calls.Load())
	}
	cb.SecretRev = "r2"
	card = mergeCard(ca, cb)
	wait(t, fr.Start(card))
	if calls.Load() != 2 {
		t.Fatalf("%d fetches after the secret of b changed", calls.Load())
	}
	reg := fr.cat.Current()
	if !fr.Cached(Key(card, reg.Version(card.Type))) {
		t.Fatal("not cached")
	}
	fr.Retain(map[string]bool{})
	if fr.Cached(Key(card, reg.Version(card.Type))) {
		t.Fatal("entry kept after the card was removed")
	}
}
