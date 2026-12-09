package integration

import (
	"context"
	"testing"
	"time"
)

func typedPassword(r *rig) *Secret {
	return &Secret{Integration: "demo", Origin: r.conn.Origin, Value: phPassword}
}

// waitLogoutCount polls the fake until it has seen n logouts.
func waitLogoutCount(t *testing.T, p *pihole, n int) []phLogout {
	t.Helper()
	for range 500 {
		if got := p.logoutList(); len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%d logouts, want %d", len(p.logoutList()), n)
	return nil
}

// Typed-password Tests have stores of their own but share the process's
// logout queue: no more than 4 logouts are in flight in all.
func TestLogoutCapIsSharedByTypedTests(t *testing.T) {
	p, srv := newPihole(t)
	p.holdLogout, p.heldCh = make(chan struct{}), make(chan struct{}, 16)
	r := newPiholeRig(t, srv.URL)
	for i := range 5 {
		if info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, typedPassword(r)); info != nil {
			t.Fatalf("test %d: %+v", i, info)
		}
		r.clk.add(2 * time.Minute)
	}
	for range 4 {
		select {
		case <-p.heldCh:
		case <-time.After(5 * time.Second):
			t.Fatal("a logout did not arrive")
		}
	}
	time.Sleep(200 * time.Millisecond)
	if len(p.heldCh) != 0 {
		t.Fatal("a fifth logout was in flight")
	}
	close(p.holdLogout)
	r.fr.signIns.waitLogouts()
	if got := p.logoutList(); len(got) != 4 {
		t.Fatalf("%d logouts, want 4", len(got))
	}
}

// A Test whose caller goes away mid-login logs the session out when the
// login ends, though the Test has finished.
func TestLogoutAfterATestEndedMidLogin(t *testing.T) {
	p, srv := newPihole(t)
	p.holdLogin, p.loginIn = make(chan struct{}), make(chan struct{}, 4)
	r := newPiholeRig(t, srv.URL)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan *ErrorInfo, 1)
	go func() { done <- r.fr.TestConnection(ctx, phTester(r), r.conn, &r.spec, typedPassword(r)) }()
	<-p.loginIn
	cancel()
	if info := <-done; info == nil {
		t.Fatal("the cancelled Test passed")
	}
	close(p.holdLogin) // the login now succeeds, with nobody waiting
	got := waitLogoutCount(t, p, 1)
	if got[0].sid == "" || got[0].sid != "" && got[0].path != "/api/auth" {
		t.Fatalf("logouts %+v", got)
	}
}

// A card login that nothing keeps (its connection is no longer live) is
// logged out.
func TestLogoutOfASessionNothingKeeps(t *testing.T) {
	p, srv := newPihole(t)
	r := newPiholeRig(t, srv.URL)
	r.fr.RetainSessions(map[string]bool{}) // a live set without this connection
	_ = r.run(1)
	got := waitLogoutCount(t, p, 1)
	if got[0].sid == "" || len(r.fr.signIns.sessions) != 0 {
		t.Fatalf("logouts %+v, sessions %d", got, len(r.fr.signIns.sessions))
	}
}
