package integration

import (
	"fmt"
	"testing"
	"time"
)

// N1: only a login this very Test sent, and the service accepted, gives the
// budget back; a Test that reused a stored session proves nothing.
func TestSessionTestOnStoredSessionDoesNotClearBudget(t *testing.T) {
	q, srv := newQBT(t)
	r := newRig(t, srv.URL)
	liveKey(r)
	r.mustOK(1) // the card signs in: a session is stored
	for i := range refusalBudget {
		if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, fmt.Sprintf("wrong-guess-%d", i))); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("wrong guess %d: %+v", i, info)
		}
	}
	saved := r.src["c1"]
	logins := q.loginCount()
	if info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, &saved); info != nil {
		t.Fatalf("saved Test: %+v", info)
	}
	if q.loginCount() != logins {
		t.Fatal("the saved Test signed in instead of reusing the session")
	}
	info := r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, "one-more-wrong"))
	if info == nil || info.Code != CodeUpstreamRateLimited || q.loginCount() != logins {
		t.Fatalf("fifth wrong guess: %+v, logins %d -> %d", info, logins, q.loginCount())
	}
}

// N2: the window slides: a slot is free again two hours after it was taken.
func TestSessionBudgetWindowSlides(t *testing.T) {
	q, srv := newQBT(t)
	r := newRig(t, srv.URL)
	wrong := func(i int) *ErrorInfo {
		return r.fr.TestConnection(t.Context(), rigTester(r), r.conn, &r.spec, typedSecret(r, fmt.Sprintf("wrong-guess-%d", i)))
	}
	for i, d := range []time.Duration{0, time.Hour, 30 * time.Minute, 15 * time.Minute} {
		r.clk.add(d)
		if info := wrong(i); info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("guess %d: %+v", i, info)
		}
	}
	// 1h45 after the first: spent. At 2h01 only the first slot is free again.
	r.clk.add(16 * time.Minute)
	if info := wrong(4); info == nil || info.Code != CodeUpstreamUnauthorized {
		t.Fatalf("guess 4 after the first slot aged: %+v", info)
	}
	if info := wrong(5); info == nil || info.Code != CodeUpstreamRateLimited {
		t.Fatalf("guess 5: %+v", info)
	}
	if q.loginCount() != 5 {
		t.Fatalf("%d logins, want 5", q.loginCount())
	}
}

// N3: origins with nothing in the window are forgotten.
func TestLoginBudgetForgetsOrigins(t *testing.T) {
	b := newLoginBudget()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for i := range 200 {
		b.reserve(fmt.Sprintf("http://host%d.example", i), "k", now)
	}
	b.reserve("http://last.example", "k", now.Add(refusalWindow+time.Second))
	if len(b.spent) != 1 {
		t.Fatalf("%d origins kept", len(b.spent))
	}
}
