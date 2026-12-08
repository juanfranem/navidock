package integration

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// qbtSession is the session spec of qBittorrent (M14a1).
func qbtSession() *SessionSpec {
	return &SessionSpec{
		Login:   SessionLogin{Path: "/api/v2/auth/login", Body: "form", User: "username", Password: "password"},
		Value:   SessionValue{From: "cookie", Names: []string{"SID", "QBT_SID_*"}},
		Send:    SessionSend{In: "cookie"},
		Expired: []int{403},
		Referer: true,
	}
}

// sessionManifest is connManifest with a session secret whose user name is
// the connection's "user" field.
func sessionManifest() Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{
		LabelKey: "s.label", HelpKey: "s.help", In: SecretInSession,
		UserField: "user", Optional: true, Session: qbtSession(),
	}
	return m
}

// M14a1 AC1: the manifest check of session secrets (ADR 0062 Decision 1).
func TestSessionSecretRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(sessionManifest(), both); len(is) != 0 {
		t.Fatalf("a valid session manifest: %v", is)
	}
	sec := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	ses := func(m *Manifest) *SessionSpec { return m.Connection.Secret.Session }
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"no session", func(m *Manifest) { sec(m).Session = nil }, Problem{"connection.secret.session", "required"}},
		{"name set", func(m *Manifest) { sec(m).Name = "X-Api-Key" }, Problem{"connection.secret.name", "invalid_format"}},
		{"prefix set", func(m *Manifest) { sec(m).Prefix = "Bearer " }, Problem{"connection.secret.prefix", "invalid_format"}},
		{"suffix set", func(m *Manifest) { sec(m).Suffix = "x" }, Problem{"connection.secret.suffix", "invalid_format"}},
		{"userField names nothing", func(m *Manifest) { sec(m).UserField = "nope" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"userField names the url field", func(m *Manifest) { sec(m).UserField = "url" }, Problem{"connection.secret.userField", "invalid_format"}},
		{"path without a slash", func(m *Manifest) { ses(m).Login.Path = "api/login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"empty path", func(m *Manifest) { ses(m).Login.Path = "" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with ..", func(m *Manifest) { ses(m).Login.Path = "/api/../login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with .", func(m *Manifest) { ses(m).Login.Path = "/./login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with an empty segment", func(m *Manifest) { ses(m).Login.Path = "//evil.example/login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with a query", func(m *Manifest) { ses(m).Login.Path = "/login?next=/" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with a fragment", func(m *Manifest) { ses(m).Login.Path = "/login#x" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path that is a URL", func(m *Manifest) { ses(m).Login.Path = "https://evil.example/login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with an escape", func(m *Manifest) { ses(m).Login.Path = "/%2e%2e/login" }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path with a backslash", func(m *Manifest) { ses(m).Login.Path = `/a\b` }, Problem{"connection.secret.session.login.path", "invalid_format"}},
		{"path too long", func(m *Manifest) { ses(m).Login.Path = "/" + strings.Repeat("a", 128) }, Problem{"connection.secret.session.login.path", "too_long"}},
		{"json body is for M14b", func(m *Manifest) { ses(m).Login.Body = "json" }, Problem{"connection.secret.session.login.body", "invalid_format"}},
		{"no body", func(m *Manifest) { ses(m).Login.Body = "" }, Problem{"connection.secret.session.login.body", "invalid_format"}},
		{"user parameter not a name", func(m *Manifest) { ses(m).Login.User = "user name" }, Problem{"connection.secret.session.login.user", "invalid_format"}},
		{"password parameter missing", func(m *Manifest) { ses(m).Login.Password = "" }, Problem{"connection.secret.session.login.password", "invalid_format"}},
		{"same parameter twice", func(m *Manifest) { ses(m).Login.Password = "username" }, Problem{"connection.secret.session.login.password", "duplicate"}},
		{"json value is for M14b", func(m *Manifest) { ses(m).Value.From = "json" }, Problem{"connection.secret.session.value.from", "invalid_format"}},
		{"no cookie names", func(m *Manifest) { ses(m).Value.Names = nil }, Problem{"connection.secret.session.value.names", "required"}},
		{"too many cookie names", func(m *Manifest) {
			ses(m).Value.Names = []string{"a", "b", "c", "d", "e"}
		}, Problem{"connection.secret.session.value.names", "too_many"}},
		{"cookie name with a space", func(m *Manifest) { ses(m).Value.Names = []string{"S ID"} }, Problem{"connection.secret.session.value.names[0]", "invalid_format"}},
		{"cookie name with * inside", func(m *Manifest) { ses(m).Value.Names = []string{"SID*x"} }, Problem{"connection.secret.session.value.names[0]", "invalid_format"}},
		{"cookie name that is only *", func(m *Manifest) { ses(m).Value.Names = []string{"*"} }, Problem{"connection.secret.session.value.names[0]", "invalid_format"}},
		{"header send is for M14b", func(m *Manifest) { ses(m).Send.In = "header" }, Problem{"connection.secret.session.send.in", "invalid_format"}},
		{"no expired status", func(m *Manifest) { ses(m).Expired = nil }, Problem{"connection.secret.session.expired", "required"}},
		{"expired status 500", func(m *Manifest) { ses(m).Expired = []int{500} }, Problem{"connection.secret.session.expired[0]", "out_of_range"}},
		{"expired status twice", func(m *Manifest) { ses(m).Expired = []int{403, 403} }, Problem{"connection.secret.session.expired[1]", "duplicate"}},
		{"session on a header secret", func(m *Manifest) {
			sec(m).In, sec(m).Name, sec(m).UserField = SecretInHeader, "X-Api-Key", ""
		}, Problem{"connection.secret.session", "invalid_format"}},
		{"userField on a header secret", func(m *Manifest) {
			sec(m).In, sec(m).Name, sec(m).Session = SecretInHeader, "X-Api-Key", nil
		}, Problem{"connection.secret.userField", "invalid_format"}},
		{"basic is built in M14a2", func(m *Manifest) {
			sec(m).In, sec(m).Session = SecretInBasic, nil
		}, Problem{"connection.secret.in", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := sessionManifest()
			tt.change(&m)
			got := CheckManifest(m, both)
			if !slices.Contains(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("an empty userField is allowed", func(t *testing.T) {
		m := sessionManifest()
		sec(&m).UserField = ""
		if is := CheckManifest(m, both); len(is) != 0 {
			t.Fatalf("problems %v", is)
		}
	})
	t.Run("NewRegistry refuses a bad session", func(t *testing.T) {
		m := sessionManifest()
		ses(&m).Login.Path = "/a/../b"
		if _, err := NewRegistry(connFake{m: m}); err == nil {
			t.Fatal("registry accepted a bad session path")
		}
	})
}

// The shared cases the browser's manifest reader must keep a connection for
// (web/src/lib/api/integrations.spec.ts reads the same file).
func TestSessionSecretCasesAreValid(t *testing.T) {
	data, err := os.ReadFile("testdata/secret-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string          `json:"name"`
		Secret json.RawMessage `json:"secret"`
		Valid  bool            `json:"valid"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 3 {
		t.Fatalf("only %d cases", len(cases))
	}
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var spec SecretSpec
			if err := json.Unmarshal(c.Secret, &spec); err != nil {
				t.Fatal(err)
			}
			spec.LabelKey, spec.HelpKey = "s.label", "s.help"
			m := connManifest()
			m.Connection.Secret = &spec
			if c.Valid != (len(CheckManifest(m, both)) == 0) {
				t.Fatalf("valid = %v, problems %v", c.Valid, CheckManifest(m, both))
			}
		})
	}
}
