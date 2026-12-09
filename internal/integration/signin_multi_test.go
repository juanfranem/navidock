package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// M14a1 with ADR 0060: a card with several connections, one of them to an
// integration that signs in with a session. The session belongs to that
// connection alone and reaches no other connection's origin.
func TestSessionPerNamedConnection(t *testing.T) {
	q, qsrv := newQBT(t)
	q.set(func() { q.redirectTo = "" })
	peer := newKeyServer(t, nil)

	m := sessionManifest()
	sess, err := ResolveConnection(m.Connection, "ca", json.RawMessage(fmt.Sprintf(`{"url":%q,"user":"admin"}`, qsrv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	sess.Integration, sess.SecretRev = "demo", "r1"
	cb := connAt(t, "cb", "peer", peer.URL)
	cb.SecretRev = "r1"
	src := secretMap{
		"ca": {Integration: "demo", Origin: sess.Origin, Value: testPassword, Rev: "r1"},
		"cb": {Integration: "peer", Origin: cb.Origin, Value: "key-of-peer", Rev: "r1"},
	}
	clk := &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	merge := connFake{m: mergeManifest(peerField("a", "demo", false), peerField("b", "peer", false)),
		fetch: func(ctx context.Context, _ Card, env Env) (Value, error) {
			clientA, err := env.ClientFor("a")
			if err != nil {
				return Value{}, err
			}
			clientB, err := env.ClientFor("b")
			if err != nil {
				return Value{}, err
			}
			for _, step := range []struct {
				c   *http.Client
				url string
			}{
				{clientA, qsrv.URL + versionPath},
				{clientA, peer.URL + "/from-a"},
				{clientB, peer.URL + "/from-b"},
				{clientB, qsrv.URL + versionPath},
			} {
				if err := doGet(ctx, step.c, step.url); err != nil {
					return Value{}, err
				}
			}
			return listValue("ok"), nil
		}}
	reg, err := NewRegistry(connFake{m: m}, connFake{m: peerManifest()}, merge)
	if err != nil {
		t.Fatal(err)
	}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: clk.now, Secrets: src})

	if res := wait(t, fr.Start(mergeCard(&sess, cb))); res.Error != nil {
		t.Fatalf("fetch: %+v", res.Error)
	}
	if q.loginCount() != 1 {
		t.Fatalf("%d logins, want 1", q.loginCount())
	}
	sid := q.sidNow()
	// The qBittorrent fake saw the session on A's request only; B's request to
	// it carried neither a cookie nor the peer's key.
	cookies := q.cookies()
	if len(cookies) != 2 || !strings.Contains(cookies[0], sid) || cookies[1] != "" {
		t.Fatalf("cookies sent to the session server: %q", cookies)
	}
	if got := q.data[1].Header.Get("X-Api-Key"); got != "" {
		t.Fatalf("peer key reached the session server: %q", got)
	}
	// The peer saw its own key on B's request and nothing of A's session or
	// password on either.
	for _, r := range peer.get() {
		if r.Header.Get("Cookie") != "" {
			t.Fatalf("a cookie reached the peer: %q", r.Header.Get("Cookie"))
		}
		want := ""
		if r.URL.Path == "/from-b" {
			want = "key-of-peer"
		}
		if got := r.Header.Get("X-Api-Key"); got != want {
			t.Fatalf("%s carried key %q, want %q", r.URL.Path, got, want)
		}
	}

	// The session is kept under the connection's own key, and only a card still
	// using that connection through a named field retains it.
	key := SessionKey("demo", sess)
	if len(fr.signIns.sessions) != 1 || fr.signIns.sessions[key] == nil {
		t.Fatalf("sessions %v, want one under %s", fr.signIns.sessions, key)
	}
	fr.RetainSessions(map[string]bool{key: true})
	if len(fr.signIns.sessions) != 1 {
		t.Fatalf("a live session was dropped")
	}
	fr.RetainSessions(map[string]bool{})
	if len(fr.signIns.sessions) != 0 {
		t.Fatalf("a session of no card was kept")
	}
}
