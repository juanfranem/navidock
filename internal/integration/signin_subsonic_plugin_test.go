package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubsonicTestConnectionAndPlugins(t *testing.T) {
	sub := &subsonicSrv{}
	srv := httptest.NewServer(sub)
	t.Cleanup(srv.Close)
	r := newSubsonicRig(t, srv.URL)
	tester := testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.URL+"/rest/ping?f=json", nil)
		if err != nil {
			return err
		}
		resp, err := env.HTTP.Do(req)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	})
	spec := r.spec
	typed := &Secret{Integration: "demo", Origin: r.conn.Origin, Value: subsonicPassword}
	if info := r.fr.TestConnection(t.Context(), tester, r.conn, &spec, typed); info != nil {
		t.Fatalf("test: %+v", info)
	}
	reqs := sub.requests()
	if len(reqs) != 1 || reqs[0].URL.Query().Get("t") == "" || reqs[0].URL.Query().Has("p") {
		t.Fatalf("test request: %v", reqs)
	}

	// A plugin (an integration with a source) never gets the mode.
	source := PluginSecretSource("github.com/example/plugin")
	m := subsonicManifest()
	src := secretMap{"c1": {Integration: "demo", Source: source, Origin: r.conn.Origin, Value: subsonicPassword, Rev: "r1"}}
	noop := func(context.Context, Card, Env) (Value, error) { return listValue("x"), nil }
	reg, err := NewRegistryWithPlugins(nil, []Integration{sourcedFake{connFake{m: m, fetch: noop}}})
	if err != nil {
		t.Fatal(err)
	}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{Secrets: src})
	conn := r.conn
	wantCode(t, wait(t, fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{}`), Connection: &conn})), CodeMissingSecret)
	if n := len(sub.requests()); n != 1 {
		t.Fatalf("a plugin's subsonic secret sent something (%d requests)", n)
	}
}
