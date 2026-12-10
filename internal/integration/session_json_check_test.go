package integration

import (
	"slices"
	"strings"
	"testing"
)

// piholeSession is the session spec of Pi-hole v6 (ADR 0069).
func piholeSession() *SessionSpec {
	return &SessionSpec{
		Login:   SessionLogin{Path: "/api/auth", Body: "json", Password: "password"},
		Value:   SessionValue{From: "json", Pointer: "/session/sid"},
		Send:    SessionSend{In: "header", Name: "X-FTL-SID"},
		Expired: []int{401},
		Logout:  &SessionLogout{Path: "/api/auth"},
	}
}

// jsonSessionManifest is connManifest with a Pi-hole style secret: no user
// name, JSON login, header session and a logout.
func jsonSessionManifest() Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{
		LabelKey: "s.label", HelpKey: "s.help", In: SecretInSession,
		Optional: true, Session: piholeSession(),
	}
	return m
}

// M14b1 AC1: the manifest check of the JSON login, header session and logout
// (ADR 0069).
func TestJSONSessionSecretRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(jsonSessionManifest(), both); len(is) != 0 {
		t.Fatalf("a valid JSON session manifest: %v", is)
	}
	sec := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	ses := func(m *Manifest) *SessionSpec { return m.Connection.Secret.Session }
	const q = "connection.secret.session."
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"names with from json", func(m *Manifest) { ses(m).Value.Names = []string{"SID"} }, Problem{q + "value.names", "invalid_format"}},
		{"no pointer", func(m *Manifest) { ses(m).Value.Pointer = "" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer without a slash", func(m *Manifest) { ses(m).Value.Pointer = "session/sid" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer that is only a slash", func(m *Manifest) { ses(m).Value.Pointer = "/" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer with a space", func(m *Manifest) { ses(m).Value.Pointer = "/a b" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer with a control character", func(m *Manifest) { ses(m).Value.Pointer = "/a\nb" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer with a bad escape", func(m *Manifest) { ses(m).Value.Pointer = "/a~2" }, Problem{q + "value.pointer", "invalid_format"}},
		{"pointer too long", func(m *Manifest) { ses(m).Value.Pointer = "/" + strings.Repeat("a", 128) }, Problem{q + "value.pointer", "too_long"}},
		{"pointer with from cookie", func(m *Manifest) {
			ses(m).Value = SessionValue{From: "cookie", Names: []string{"SID"}, Pointer: "/session/sid"}
			ses(m).Send = SessionSend{In: "cookie"}
		}, Problem{q + "value.pointer", "invalid_format"}},
		{"header send without a name", func(m *Manifest) { ses(m).Send.Name = "" }, Problem{q + "send.name", "invalid_format"}},
		{"header send named Cookie", func(m *Manifest) { ses(m).Send.Name = "Cookie" }, Problem{q + "send.name", "invalid_format"}},
		{"header send named Authorization", func(m *Manifest) { ses(m).Send.Name = "authorization" }, Problem{q + "send.name", "invalid_format"}},
		{"header send named Host", func(m *Manifest) { ses(m).Send.Name = "Host" }, Problem{q + "send.name", "invalid_format"}},
		{"header send named Content-Length", func(m *Manifest) { ses(m).Send.Name = "Content-Length" }, Problem{q + "send.name", "invalid_format"}},
		{"header send with a bad name", func(m *Manifest) { ses(m).Send.Name = "X FTL" }, Problem{q + "send.name", "invalid_format"}},
		{"cookie send with a name", func(m *Manifest) {
			ses(m).Value = SessionValue{From: "cookie", Names: []string{"SID"}}
			ses(m).Send = SessionSend{In: "cookie", Name: "X-FTL-SID"}
		}, Problem{q + "send.name", "invalid_format"}},
		{"json value sent as a cookie", func(m *Manifest) { ses(m).Send = SessionSend{In: "cookie"} }, Problem{q + "send.in", "invalid_format"}},
		{"cookie value sent in a header", func(m *Manifest) {
			ses(m).Value = SessionValue{From: "cookie", Names: []string{"SID"}}
		}, Problem{q + "send.in", "invalid_format"}},
		{"logout without a path", func(m *Manifest) { ses(m).Logout.Path = "" }, Problem{q + "logout.path", "invalid_format"}},
		{"logout path with ..", func(m *Manifest) { ses(m).Logout.Path = "/a/../b" }, Problem{q + "logout.path", "invalid_format"}},
		{"logout path with a query", func(m *Manifest) { ses(m).Logout.Path = "/api/auth?x=1" }, Problem{q + "logout.path", "invalid_format"}},
		{"logout path that is a URL", func(m *Manifest) { ses(m).Logout.Path = "https://evil.example/x" }, Problem{q + "logout.path", "invalid_format"}},
		{"logout path too long", func(m *Manifest) { ses(m).Logout.Path = "/" + strings.Repeat("a", 128) }, Problem{q + "logout.path", "too_long"}},
		{"logout on a header secret", func(m *Manifest) {
			sec(m).In, sec(m).Name, sec(m).Session = SecretInHeader, "X-Api-Key", &SessionSpec{Logout: &SessionLogout{Path: "/x"}}
		}, Problem{"connection.secret.session", "invalid_format"}},
		{"login user without a userField", func(m *Manifest) { ses(m).Login.User = "username" }, Problem{q + "login.user", "invalid_format"}},
		{"userField without a login user", func(m *Manifest) {
			sec(m).UserField = "user"
		}, Problem{q + "login.user", "invalid_format"}},
		{"json body with a bad password name", func(m *Manifest) { ses(m).Login.Password = "pass word" }, Problem{q + "login.password", "invalid_format"}},
		{"unknown body", func(m *Manifest) { ses(m).Login.Body = "xml" }, Problem{q + "login.body", "invalid_format"}},
		{"unknown value source", func(m *Manifest) { ses(m).Value.From = "body" }, Problem{q + "value.from", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := jsonSessionManifest()
			tt.change(&m)
			got := CheckManifest(m, both)
			if !slices.Contains(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("a JSON login with a user name", func(t *testing.T) {
		m := jsonSessionManifest()
		sec(&m).UserField = "user"
		ses(&m).Login.User = "username"
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
	})
	t.Run("the form body follows the same user rule", func(t *testing.T) {
		m := sessionManifest()
		ses(&m).Login.User = ""
		if got := CheckManifest(m, both); !slices.Contains(got, Problem{q + "login.user", "invalid_format"}) {
			t.Fatalf("problems %v", got)
		}
	})
	t.Run("Authorization needs the opt-in (ADR 0083)", func(t *testing.T) {
		m := jsonSessionManifest()
		ses(&m).Send.Name, ses(&m).AllowAuthorization = "authorization", true
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
		ses(&m).Send.Name = "Host"
		if got := CheckManifest(m, both); !slices.Contains(got, Problem{q + "send.name", "invalid_format"}) {
			t.Fatalf("Host with the opt-in: %v", got)
		}
		m = jsonSessionManifest()
		ses(&m).AllowAuthorization = true
		if got := CheckManifest(m, both); !slices.Contains(got, Problem{q + "allowAuthorization", "invalid_format"}) {
			t.Fatalf("opt-in with another header: %v", got)
		}
	})
	t.Run("login.refused takes 400 only (ADR 0083)", func(t *testing.T) {
		m := jsonSessionManifest()
		ses(&m).Login.Refused = []int{400}
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
		for _, bad := range [][]int{{500}, {401}, {400, 400}, {200}} {
			ses(&m).Login.Refused = bad
			if got := CheckManifest(m, both); !slices.Contains(got, Problem{q + "login.refused", "invalid_format"}) {
				t.Fatalf("refused %v: %v", bad, got)
			}
		}
	})
	t.Run("pointer escapes are valid", func(t *testing.T) {
		m := jsonSessionManifest()
		ses(&m).Value.Pointer = "/a~0b/c~1d/0"
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
	})
}
