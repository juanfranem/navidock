package integration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Review of M14a2: refusals are remembered per credential. Two services behind
// one origin: three refusals for A, a success for B, then A has exactly one
// attempt left.
func TestLoginBudgetPerCredential(t *testing.T) {
	b := newLoginBudget()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	const origin = "http://nas.lan"
	for range 3 {
		if !b.reserve(origin, "A", now) {
			t.Fatal("setup")
		}
	}
	if !b.reserve(origin, "B", now) {
		t.Fatal("B's slot")
	}
	b.clear(origin, "B") // B's password worked
	if !b.reserve(origin, "A", now) {
		t.Fatal("A has one attempt left")
	}
	if b.reserve(origin, "A", now) {
		t.Fatal("A's refusals were cleared by B's success")
	}
	b.clear(origin, "A")
	if !b.reserve(origin, "A", now) {
		t.Fatal("A's own success clears A")
	}
}

// Only a 2xx proves the password: a 403, 404, 409 or 302 gives its slot back,
// marks nothing verified and clears nobody's refusals.
func TestBasicOnlyA2xxProves(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusFound} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
			}))
			defer srv.Close()
			r := newBasicRig(t, srv.URL)
			r.fr.RetainSessions(map[string]bool{r.key(): true})
			r.fr.budget.reserve(r.conn.Origin, "other", r.clk.now())
			r.run(1)
			r.fr.signIns.mu.Lock()
			verified := len(r.fr.signIns.verified)
			r.fr.signIns.mu.Unlock()
			if verified != 0 {
				t.Fatal("a non-2xx answer verified the password")
			}
			r.fr.budget.mu.Lock()
			left := r.fr.budget.spent[r.conn.Origin]
			r.fr.budget.mu.Unlock()
			if len(left) != 1 || left[0].key != "other" {
				t.Fatalf("budget %+v: the probe's slot was not given back, or another's was cleared", left)
			}
		})
	}
}

// In a Test whose result is not stored, a password accepted and then refused
// is not carried on: with the origin's slots full the next request is not sent.
func TestBasicTestRefusedAfterAcceptedStopsSending(t *testing.T) {
	b, srv := newBasicSrv(t)
	r := newBasicRig(t, srv.URL)
	for range refusalBudget - 1 {
		r.fr.budget.reserve(r.conn.Origin, "other", r.clk.now())
	}
	var errs []error
	tester := testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		_, err := r.fetch(ctx, Card{Connection: &conn}, env) // 2xx: accepted
		errs = append(errs, err)
		b.set(func() { b.pass = "changed-on-the-service" })
		_, err = r.fetch(ctx, Card{Connection: &conn}, env) // 401: refused
		errs = append(errs, err)
		_, err = r.fetch(ctx, Card{Connection: &conn}, env) // must not be sent
		errs = append(errs, err)
		return err
	})
	saved := r.src["c1"]
	if info := r.fr.TestConnection(t.Context(), tester, r.conn, &r.spec, &saved); info == nil {
		t.Fatal("the Test passed")
	}
	if errs[0] != nil || errs[1] == nil || errs[2] == nil {
		t.Fatalf("results %v", errs)
	}
	if b.count() != 2 {
		t.Fatalf("%d requests, want 2: the password was sent after a refusal", b.count())
	}
}

// A Test on a connection no card uses stores nothing, yet its second request
// is not a second probe: with 3 slots already spent it still passes.
func TestBasicTestTwoRequestsOneSlot(t *testing.T) {
	b, srv := newBasicSrv(t)
	r := newBasicRig(t, srv.URL)
	for range refusalBudget - 1 {
		r.fr.budget.reserve(r.conn.Origin, "other", r.clk.now())
	}
	tester := testerFunc(func(ctx context.Context, conn Connection, env Env) error {
		for range 2 {
			if _, err := r.fetch(ctx, Card{Connection: &conn}, env); err != nil {
				return err
			}
		}
		return nil
	})
	saved := r.src["c1"]
	if info := r.fr.TestConnection(t.Context(), tester, r.conn, &r.spec, &saved); info != nil {
		t.Fatalf("test: %+v", info)
	}
	if b.count() != 2 {
		t.Fatalf("%d requests", b.count())
	}
}
