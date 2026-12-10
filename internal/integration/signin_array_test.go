package integration

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// M19b2 AC8: a password-only JSON-RPC login (Deluge-like, ADR 0082). The fake
// follows the public shape of Deluge's Web UI: 200 for everything, a refusal as
// result:false and an expired session as error code 1.
type arrayServer struct {
	mu     sync.Mutex
	pass   string
	sid    string
	n      int
	logins []string
	datas  int
}

func (a *arrayServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	a.mu.Lock()
	defer a.mu.Unlock()
	body := string(raw)
	if r.Method == http.MethodPost && strings.Contains(body, `"auth.login"`) {
		a.logins = append(a.logins, body)
		if !strings.Contains(body, `["`+a.pass+`"]`) {
			_, _ = io.WriteString(w, `{"id":1,"result":false,"error":null}`)
			return
		}
		a.n++
		a.sid = "deluge-sid-" + string(rune('0'+a.n))
		http.SetCookie(w, &http.Cookie{Name: "_session_id", Value: a.sid, Path: "/"})
		_, _ = io.WriteString(w, `{"id":1,"result":true,"error":null}`)
		return
	}
	a.datas++
	if a.sid == "" || r.Header.Get("Cookie") != "_session_id="+a.sid {
		_, _ = io.WriteString(w, `{"id":1,"result":null,"error":{"message":"Not authenticated","code":1}}`)
		return
	}
	_, _ = io.WriteString(w, `{"id":1,"result":{"ok":true},"error":null}`)
}

func newArrayRig(t *testing.T) (*arrayServer, *rig) {
	t.Helper()
	a := &arrayServer{pass: extPassword}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	r, _ := newExtRig(t, delugeExtSession(), srv.URL, "")
	return a, r
}

func TestArrayLoginBody(t *testing.T) {
	a, r := newArrayRig(t)
	r.mustOK(1)
	want := `{"id":"1","method":"auth.login","params":["` + extPassword + `"]}`
	if len(a.logins) != 1 || a.logins[0] != want {
		t.Fatalf("logins %v, want %s", a.logins, want)
	}
}

func TestArrayWrongPasswordIsRefusedOnce(t *testing.T) {
	a, r := newArrayRig(t)
	a.pass = "another-password"
	wantCode(t, r.run(1), CodeUpstreamUnauthorized)
	r.clk.add(10 * time.Minute)
	wantCode(t, r.run(2), CodeUpstreamUnauthorized)
	if len(a.logins) != 1 || a.datas != 0 {
		t.Fatalf("%d logins and %d data calls, want 1 and 0", len(a.logins), a.datas)
	}
}

func TestArrayExpiredSessionSignsInOnce(t *testing.T) {
	a, r := newArrayRig(t)
	r.mustOK(1)
	a.mu.Lock()
	a.sid = ""
	a.mu.Unlock()
	r.clk.add(2 * time.Minute)
	r.mustOK(2)
	if len(a.logins) != 2 {
		t.Fatalf("%d logins, want 2", len(a.logins))
	}
}
