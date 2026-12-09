package integration

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Review fixes of M14a1: the refusal budget under parallel Tests, what a Test
// counts, the built-ins-only rule on the Test path, the store's housekeeping
// and the errors a card shows after a failed login.

func rigTester(r *rig) ConnectionTester {
	return testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		_, err := r.fetch(ctx, Card{Connection: &conn}, env)
		return err
	})
}

func typedSecret(r *rig, pw string) *Secret {
	return &Secret{Integration: "demo", Origin: r.conn.Origin, Value: pw}
}

func liveKey(r *rig) {
	r.fr.RetainSessions(map[string]bool{SessionKey("demo", withRev(r.conn, "r1")): true})
}

// S1: the slot is taken before the login is sent, so Tests in parallel cannot
// pass the budget, each with a store of its own.
func TestSessionParallelTestsKeepToTheBudget(t *testing.T) {
	q, srv := newQBT(t)
	r := newRig(t, srv.URL)
	infos := make([]*ErrorInfo, 8)
	var wg sync.WaitGroup
	for i := range infos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			infos[i] = r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, fmt.Sprintf("wrong-guess-%d", i)))
		}()
	}
	wg.Wait()
	var refused, limited int
	for _, info := range infos {
		switch {
		case info != nil && info.Code == CodeUpstreamUnauthorized:
			refused++
		case info != nil && info.Code == CodeUpstreamRateLimited:
			limited++
		default:
			t.Fatalf("unexpected result %+v", info)
		}
	}
	if q.loginCount() != refusalBudget || refused != refusalBudget || limited != 8-refusalBudget {
		t.Fatalf("%d logins, %d refused, %d limited; want %d, %d, %d", q.loginCount(), refused, limited,
			refusalBudget, refusalBudget, 8-refusalBudget)
	}
}

// S3: a Test whose login does not end in a working sign-in stays counted, and
// a forced Test opens a refusal gate only.
func TestSessionTestAttemptsAreCounted(t *testing.T) {
	for name, set := range map[string]func(q *qbt){
		"a 5xx":                        func(q *qbt) { q.loginMode = "500" },
		"a 429":                        func(q *qbt) { q.loginMode = "429" },
		"a login whose session fails":  func(q *qbt) { q.refuseSession = true },
		"a network error on the login": func(q *qbt) { q.loginMode = "hangup" },
	} {
		t.Run(name, func(t *testing.T) {
			q, srv := newQBT(t)
			set(q)
			r := newRig(t, srv.URL)
			for i := range refusalBudget {
				if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, testPassword)); info == nil {
					t.Fatalf("test %d passed", i)
				}
			}
			n := q.loginCount()
			info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, testPassword))
			if info == nil || info.Code != CodeUpstreamRateLimited || q.loginCount() != n {
				t.Fatalf("test after the budget: %+v, logins %d -> %d", info, n, q.loginCount())
			}
		})
	}
	t.Run("a forced Test does not open a 429 gate", func(t *testing.T) {
		q, srv := newQBT(t)
		q.loginMode = "429"
		r := newRig(t, srv.URL)
		liveKey(r)
		wantCode(t, r.run(1), CodeUpstreamRateLimited)
		q.set(func() { q.loginMode = "" })
		saved := r.src["c1"]
		info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved)
		if info == nil || info.Code != CodeUpstreamRateLimited || q.loginCount() != 1 {
			t.Fatalf("forced Test: %+v, %d logins", info, q.loginCount())
		}
	})
	t.Run("a forced Test waits a minute after a login that worked", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		liveKey(r)
		saved := r.src["c1"]
		if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved); info != nil {
			t.Fatalf("first: %+v", info)
		}
		key := SessionKey("demo", withRev(r.conn, "r1"))
		r.fr.signIns.mu.Lock()
		delete(r.fr.signIns.sessions, key) // the session was lost
		r.fr.signIns.mu.Unlock()
		if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved); info == nil || q.loginCount() != 1 {
			t.Fatalf("second inside the minute: %+v, %d logins", info, q.loginCount())
		}
		r.clk.add(time.Minute + time.Second)
		if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved); info != nil || q.loginCount() != 2 {
			t.Fatalf("third after the minute: %+v, %d logins", info, q.loginCount())
		}
	})
}

// S4: sign-in with a password is for built-ins on the Test path too.
func TestSessionTestRefusedForPlugins(t *testing.T) {
	q, srv := newQBT(t)
	r := newRig(t, srv.URL)
	secret := typedSecret(r, testPassword)
	secret.Source = "github.com/example/plugin"
	if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, secret); info == nil || info.Code != CodeMissingSecret {
		t.Fatalf("test of a sourced secret: %+v", info)
	}
	if q.loginCount() != 0 || q.dataCount() != 0 {
		t.Fatal("a plugin's Test sent something")
	}
}

// S5: housekeeping of the store.
func TestSignInStoreHousekeeping(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	t.Run("sweep drops old gates and login times", func(t *testing.T) {
		st := newSignInStore()
		st.gates["old"] = &gate{until: now.Add(-gateForget - time.Second)}
		st.gates["recent"] = &gate{until: now.Add(-time.Hour)}
		st.gates["closed"] = &gate{until: now.Add(time.Hour)}
		st.lastLogin["old"] = lastLogin{at: now.Add(-minLoginInterval)}
		st.lastLogin["new"] = lastLogin{at: now.Add(-time.Second)}
		st.lastLogin["flying"] = lastLogin{at: now.Add(-time.Hour)}
		st.flights["flying"] = &loginCall{}
		st.sweep(now)
		if len(st.gates) != 2 || st.gates["old"] != nil {
			t.Fatalf("gates %v", st.gates)
		}
		if len(st.lastLogin) != 2 || st.lastLogin["old"].at != (time.Time{}) {
			t.Fatalf("login times %v", st.lastLogin)
		}
	})
	t.Run("a forced Test of a key no card uses stores nothing", func(t *testing.T) {
		q, srv := newQBT(t)
		r := newRig(t, srv.URL)
		saved := r.src["c1"]
		for _, live := range []map[string]bool{nil, {}} {
			r.fr.RetainSessions(live)
			if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved); info != nil {
				t.Fatalf("test: %+v", info)
			}
			if len(r.fr.signIns.sessions) != 0 {
				t.Fatalf("live %v: a draft's session was stored", live)
			}
			r.clk.add(time.Minute + time.Second)
		}
		if q.loginCount() != 2 {
			t.Fatalf("%d logins", q.loginCount())
		}
	})
	t.Run("a login finishing after retain does not bring its key back", func(t *testing.T) {
		q, srv := newQBT(t)
		q.block, q.entered = make(chan struct{}), make(chan struct{}, 4)
		r := newRig(t, srv.URL)
		p := r.fr.Start(r.card(1))
		<-q.entered
		r.fr.RetainSessions(map[string]bool{}) // the connection was removed meanwhile
		close(q.block)
		wait(t, p)
		if n := len(r.fr.signIns.sessions) + len(r.fr.signIns.gates); n != 0 {
			t.Fatalf("%d entries of a removed connection", n)
		}
	})
}

// C1: a card whose login failed from a network error or a 5xx shows that
// error, not a wrong password, while the minute between logins runs.
func TestSessionFailedLoginErrorIsKept(t *testing.T) {
	for _, mode := range []string{"500", "hangup"} {
		q, srv := newQBT(t)
		q.loginMode = mode
		r := newRig(t, srv.URL)
		first := r.run(1)
		if first.Error == nil || first.Error.Code == CodeUpstreamUnauthorized {
			t.Fatalf("%s: first %+v", mode, first)
		}
		r.clk.add(10 * time.Second)
		second := r.run(2) // another card on the same connection
		if second.Error == nil || second.Error.Code != first.Error.Code || q.loginCount() != 1 {
			t.Fatalf("%s: second %+v (first %+v), %d logins", mode, second.Error, first.Error, q.loginCount())
		}
	}
}

// C2: an expired answer to a request that cannot be sent again still drops
// the session, so the next request signs in.
func TestSessionDroppedWhenNotReplayable(t *testing.T) {
	q, srv := newQBT(t)
	r := newRig(t, srv.URL)
	r.mustOK(1)
	first := q.sidNow()
	q.set(func() { q.sid = "rotated-on-the-server" }) // the server forgot the session
	r.noReplay = true
	wantCode(t, r.run(2), CodeUpstreamUnauthorized)
	if q.loginCount() != 1 {
		t.Fatalf("%d logins: the request was repeated", q.loginCount())
	}
	r.noReplay = false
	r.clk.add(time.Minute + time.Second)
	r.mustOK(3)
	if q.loginCount() != 2 || q.sidNow() == first {
		t.Fatalf("%d logins, the next request did not sign in again", q.loginCount())
	}
}
