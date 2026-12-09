package integration

import (
	"fmt"
	"testing"
)

// A refused Pi-hole password counts against the shared budget of the origin:
// four wrong tries, then nothing is sent (ADR 0062 Decision 5).
func TestJSONRefusedPasswordsShareTheBudget(t *testing.T) {
	p, srv := newPihole(t)
	r := newPiholeRig(t, srv.URL)
	for i := range refusalBudget {
		info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, &Secret{Integration: "demo", Origin: r.conn.Origin, Value: fmt.Sprintf("wrong-%d", i)})
		if info == nil || info.Code != CodeUpstreamUnauthorized {
			t.Fatalf("wrong guess %d: %+v", i, info)
		}
	}
	info := r.fr.TestConnection(t.Context(), phTester(r), r.conn, &r.spec, &Secret{Integration: "demo", Origin: r.conn.Origin, Value: "wrong-more"})
	if info == nil || info.Code != CodeUpstreamRateLimited || p.loginCount() != refusalBudget {
		t.Fatalf("fifth guess %+v, %d logins", info, p.loginCount())
	}
	// A card on the same origin sends nothing either.
	wantCode(t, r.run(1), CodeUpstreamUnauthorized)
	if p.loginCount() != refusalBudget {
		t.Fatal("a card sent a login with the budget spent")
	}
}
