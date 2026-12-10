package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

// Issue #165, decision A: turning login on switches every "Allow actions"
// off, because anyone could have set them while login was off.
func TestLoginOnClearsActionSwitches(t *testing.T) {
	tests := []struct {
		name      string
		startOn   bool   // login on before the request
		body      string // PUT /api/auth/settings
		wantOn    bool   // switch of o1 afterwards
		wantLines int    // "connection actions" lines
	}{
		{"off to on clears", false, enableBody, false, 1},
		{"on to on keeps", true, `{"enabled":true,"guestView":true}`, true, 0},
		{"off to off keeps", false, `{"enabled":false,"guestView":false}`, true, 0},
		{"on to off keeps", true, `{"enabled":false,"guestView":false}`, true, 0},
		{"failed enable keeps", false, `{"enabled":true,"guestView":false,"admin":{"username":"a","password":"x"}}`, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLog(t)
			login := ""
			if tt.startOn {
				login = "on"
			}
			e := newOptInEnv(t, login, Options{}, true)
			if tt.startOn {
				// Login on: the switch was turned on by a signed-in admin.
				e.put(t, e.doc(t, true), e.cookie)
			}
			before := len(logLines(logs, "connection actions"))
			_ = send(t, e.h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: tt.body, cookie: e.cookie})
			body, _ := e.store.Get()
			got := strings.Contains(string(body), `"allowActions": true`)
			if got != tt.wantOn {
				t.Errorf("allowActions on = %v, want %v", got, tt.wantOn)
			}
			lines := logLines(logs, "connection actions")[before:]
			if len(lines) != tt.wantLines {
				t.Fatalf("lines %v, want %d", lines, tt.wantLines)
			}
			if tt.wantLines == 1 {
				for _, want := range []string{"connection=o1", "integration=optin", "allowed=false", "reason=login_on", "user=admin", "via=session"} {
					if !strings.Contains(lines[0], want) {
						t.Errorf("line lacks %s: %s", want, lines[0])
					}
				}
				if strings.Contains(lines[0], e.url) {
					t.Errorf("line has the connection URL: %s", lines[0])
				}
			}
		})
	}
}

// A write whose gate passed while login was off, but that reaches the lock
// after login is on, is refused and saves nothing.
func TestWritesRecheckedUnderLock(t *testing.T) {
	e := newOptInEnv(t, "", Options{}, false)
	refuse := func(*http.Request) bool { return false }
	sec := secrets.NewMemory()

	t.Run("config", func(t *testing.T) {
		_, etag := e.store.Get()
		body, _ := json.Marshal(e.doc(t, true))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", etag)
		rec := httptest.NewRecorder()
		who := func(*http.Request) (string, string, string) { return "-", "none", "" }
		configHandler(e.store, nil, e.cat, sec, &sync.Mutex{}, refuse, who)(rec, req)
		wantStatus(t, rec, http.StatusUnauthorized, "")
		if got, _ := e.store.Get(); strings.Contains(string(got), `"allowActions": true`) {
			t.Error("the refused write saved allowActions: true")
		}
	})
	t.Run("secret", func(t *testing.T) {
		h := connectionHandlers{config: e.store, cat: e.cat, secrets: sec, writes: &sync.Mutex{}, canWrite: refuse}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/connections/o1/secret", strings.NewReader(`{"value":"abc"}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", "o1")
		rec := httptest.NewRecorder()
		h.secret(rec, req)
		wantStatus(t, rec, http.StatusUnauthorized, "")
		if _, ok := sec.Info("o1"); ok {
			t.Error("the refused write saved a secret")
		}
	})
}

// If the switches cannot be cleared, login stays off, the request fails and
// the document is unchanged.
func TestEnableLoginFailsWhenSwitchesCannotBeCleared(t *testing.T) {
	e := newOptInEnv(t, "", Options{}, true)
	empty, err := integration.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e.cat.Swap(empty) // the stored connection is now invalid: Replace refuses it
	before, _ := e.store.Get()
	res := send(t, e.h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: enableBody})
	wantStatus(t, res, http.StatusInternalServerError, "")
	after, _ := e.store.Get()
	if string(before) != string(after) {
		t.Error("the document changed")
	}
	st := send(t, e.h, authReq{method: http.MethodGet, path: "/api/auth/settings"})
	if !strings.Contains(st.Body.String(), `"enabled":false`) {
		t.Errorf("login is on: %s", st.Body.String())
	}
}

// Enable can fail after it saved "login on" (the session write fails): the
// switches must then stay off, not be restored with login on.
func TestEnableFailingAfterCommitKeepsSwitchesOff(t *testing.T) {
	logs := captureLog(t)
	dir := t.TempDir()
	svc, err := auth.Load(dir, auth.Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	// A directory where the sessions file goes makes the session write fail.
	_ = os.Remove(filepath.Join(dir, "sessions.json"))
	if err := os.Mkdir(filepath.Join(dir, "sessions.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := newOptInEnv(t, "", Options{Auth: svc}, true)
	res := send(t, e.h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: enableBody})
	if res.Code == http.StatusOK {
		t.Fatal("the enable should fail")
	}
	if !svc.Settings().Enabled {
		t.Fatal("test setup: login should be on after the failed session write")
	}
	if body, _ := e.store.Get(); strings.Contains(string(body), `"allowActions": true`) {
		t.Error("switches were restored with login on")
	}
	if n := len(logLines(logs, "connection actions")); n != 1 {
		t.Errorf("want 1 audit line for the cleared switch, got %d", n)
	}
}
