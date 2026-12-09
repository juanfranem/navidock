package server

import (
	"net/http"
	"strings"
	"testing"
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
			res := send(t, e.h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: tt.body, cookie: e.cookie})
			_ = res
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
				for _, want := range []string{"connection=o1", "integration=optin", "allowed=false", "reason=login_on"} {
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
