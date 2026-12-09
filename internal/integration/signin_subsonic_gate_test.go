package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type subsonicStub struct{ seen []*http.Request }

func (s *subsonicStub) RoundTrip(r *http.Request) (*http.Response, error) {
	s.seen = append(s.seen, r)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"subsonic-response":{"status":"ok"}}`)), Request: r}, nil
}

// A redirect from https to http on the same host is another origin: no u, s, t.
func TestSubsonicDowngradeToHTTP(t *testing.T) {
	stub := &subsonicStub{}
	a := &subsonicAuth{
		origin: "https://nas.lan", user: "ana", password: subsonicPassword,
		gate: &basicAuth{store: newSignInStore(), key: "k", origin: "https://nas.lan", now: time.Now, budget: newLoginBudget()},
	}
	tr := subsonicTransport{base: stub, a: a}
	for url, want := range map[string]bool{"https://nas.lan/rest/ping?f=json": true, "http://nas.lan/rest/ping?f=json": false} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		got := stub.seen[len(stub.seen)-1].URL.Query()
		if has := got.Has("u") || got.Has("s") || got.Has("t"); has != want {
			t.Fatalf("%s: credentials sent = %v, want %v", url, has, want)
		}
	}
}

// ADR 0062 addendum: Subsonic error 40 is a refusal, with the gate and the
// budget of Basic and session sign-in.
func TestSubsonicGateAndBudget(t *testing.T) {
	newRig := func(t *testing.T) (*subsonicSrv, subsonicRig) {
		sub := &subsonicSrv{pass: "the-password-before"}
		srv := httptest.NewServer(sub)
		t.Cleanup(srv.Close)
		return sub, newSubsonicRig(t, srv.URL)
	}
	t.Run("a refusal closes the gate until the secret changes", func(t *testing.T) {
		sub, r := newRig(t)
		for i := 1; i <= 10; i++ {
			wantCode(t, r.run(i), CodeUpstreamUnauthorized)
		}
		r.clk.add(30 * time.Hour)
		wantCode(t, r.run(11), CodeUpstreamUnauthorized)
		if n := len(sub.requests()); n != 1 {
			t.Fatalf("%d requests, want 1", n)
		}
		sub.setPass(subsonicPassword)
		r.src["c1"] = Secret{Integration: "demo", Origin: r.conn.Origin, Value: subsonicPassword, Rev: "r2"}
		conn := r.conn
		conn.SecretRev = "r2"
		if res := wait(t, r.fr.Start(Card{Type: "demo.card", Options: json.RawMessage(`{"n":2}`), Connection: &conn})); res.Error != nil {
			t.Fatalf("new secret: %+v", res.Error)
		}
	})
	t.Run("the budget is spent by cards and Tests alike", func(t *testing.T) {
		sub, r := newRig(t)
		wantCode(t, r.run(1), CodeUpstreamUnauthorized) // refusal 1
		for i := range 3 {                              // Tests: refusals 2 to 4
			if info := r.test(r.typed(fmt.Sprintf("wrong-guess-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("try %d: %+v", i, info)
			}
		}
		r.clk.add(10 * time.Minute)
		if info := r.test(r.typed(subsonicPassword)); info == nil || info.Code != CodeUpstreamRateLimited {
			t.Fatalf("Test with the budget spent: %+v", info)
		}
		if n := len(sub.requests()); n != refusalBudget {
			t.Fatalf("%d requests, want %d", n, refusalBudget)
		}
	})
	t.Run("a typed-secret Test is limited and a good one clears the budget", func(t *testing.T) {
		sub, r := newRig(t)
		sub.setPass(subsonicPassword)
		for i := range 3 {
			if info := r.test(r.typed(fmt.Sprintf("guess-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("try %d: %+v", i, info)
			}
		}
		if info := r.test(r.typed(subsonicPassword)); info != nil {
			t.Fatalf("the right password: %+v", info)
		}
		for i := range refusalBudget {
			if info := r.test(r.typed(fmt.Sprintf("again-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
				t.Fatalf("budget not cleared by the Test that worked: %d: %+v", i, info)
			}
		}
		if info := r.test(r.typed("one-too-many")); info == nil || info.Code != CodeUpstreamRateLimited {
			t.Fatalf("fifth wrong guess: %+v", info)
		}
	})
}
