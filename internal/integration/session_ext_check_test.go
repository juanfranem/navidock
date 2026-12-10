package integration

import (
	"slices"
	"strings"
	"testing"
)

// The two session shapes of ADR 0081, as the DSM and OpenMediaVault integrations
// declare them.

func formExtSession() *SessionSpec {
	return &SessionSpec{
		Login: SessionLogin{
			Path: "/webapi/entry.cgi", Body: "form", User: "account", Password: "passwd",
			Constants: map[string]string{"api": "SYNO.API.Auth", "version": "6", "method": "login", "format": "cookie", "enable_syno_token": "yes"},
			Success:   &SessionMatch{Pointer: "/success", Equals: "true"},
		},
		Value:       SessionValue{From: "cookie", Names: []string{"id"}},
		Send:        SessionSend{In: "cookie"},
		Expired:     []int{401},
		Extra:       &SessionExtra{Pointer: "/data/synotoken", Header: "X-SYNO-TOKEN"},
		ExpiredBody: &SessionExpiredBody{Pointer: "/error/code", Codes: []int{106, 107, 119}},
		Logout:      &SessionLogout{Path: "/webapi/entry.cgi", Method: "POST", Body: "api=SYNO.API.Auth&version=6&method=logout"},
	}
}

func jsonExtSession() *SessionSpec {
	return &SessionSpec{
		Login: SessionLogin{
			Path: "/rpc.php", Body: "json", User: "username", Password: "password", Nest: "params",
			Constants: map[string]string{"service": "session", "method": "login"},
			Success:   &SessionMatch{Pointer: "/response/authenticated", Equals: "true"},
		},
		Value:   SessionValue{From: "cookie", Names: []string{"X-OPENMEDIAVAULT-SESSIONID"}},
		Send:    SessionSend{In: "cookie"},
		Expired: []int{401},
		Logout:  &SessionLogout{Path: "/rpc.php", Method: "POST", Body: `{"service":"session","method":"logout","params":null}`},
	}
}

// delugeExtSession is the password-only JSON-RPC shape of ADR 0082.
func delugeExtSession() *SessionSpec {
	return &SessionSpec{
		Login: SessionLogin{
			Path: "/json", Body: "json", Password: "password", Nest: "params", Array: true,
			Constants: map[string]string{"method": "auth.login", "id": "1"},
			Success:   &SessionMatch{Pointer: "/result", Equals: "true"},
		},
		Value:       SessionValue{From: "cookie", Names: []string{"_session_id"}},
		Send:        SessionSend{In: "cookie"},
		ExpiredBody: &SessionExpiredBody{Pointer: "/error/code", Codes: []int{1}},
	}
}

func extManifest(s *SessionSpec) Manifest {
	m := connManifest()
	m.Connection.Secret = &SecretSpec{
		LabelKey: "s.label", HelpKey: "s.help", In: SecretInSession, UserField: "user", Session: s,
	}
	if s.Login.User == "" {
		m.Connection.Secret.UserField = ""
	}
	return m
}

// M19b2 AC8: the manifest check of a login whose password goes in a list (ADR 0082).
func TestSessionArrayLoginRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	if is := CheckManifest(extManifest(delugeExtSession()), both); len(is) != 0 {
		t.Fatalf("valid shape: %v", is)
	}
	const q = "connection.secret.session."
	tests := []struct {
		name   string
		change func(s *SessionSpec)
		want   Problem
	}{
		{"array on a form body", func(s *SessionSpec) { s.Login.Body = "form" }, Problem{q + "login.array", "invalid_format"}},
		{"array without nest", func(s *SessionSpec) { s.Login.Nest = "" }, Problem{q + "login.array", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := delugeExtSession()
			tt.change(s)
			if got := CheckManifest(extManifest(s), both); !slices.Contains(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("array with a user", func(t *testing.T) {
		s := jsonExtSession()
		s.Login.Array = true
		if got := CheckManifest(extManifest(s), both); !slices.Contains(got, Problem{q + "login.array", "invalid_format"}) {
			t.Fatalf("problems %v", got)
		}
	})
}

// M19d2 AC1: the manifest check of constants, success, extra value, expired
// body codes and a POST logout (ADR 0081).
func TestSessionExtensionRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	for name, s := range map[string]*SessionSpec{"form": formExtSession(), "json": jsonExtSession()} {
		if is := CheckManifest(extManifest(s), both); len(is) != 0 {
			t.Fatalf("valid %s shape: %v", name, is)
		}
	}
	const q = "connection.secret.session."
	tests := []struct {
		name   string
		base   func() *SessionSpec
		change func(s *SessionSpec)
		want   Problem
	}{
		{"constant named like the password", formExtSession, func(s *SessionSpec) { s.Login.Constants["passwd"] = "x" }, Problem{q + "login.constants", "duplicate"}},
		{"constant named like the user", formExtSession, func(s *SessionSpec) { s.Login.Constants["account"] = "x" }, Problem{q + "login.constants", "duplicate"}},
		{"constant named like the nest", jsonExtSession, func(s *SessionSpec) { s.Login.Constants["params"] = "x" }, Problem{q + "login.constants", "duplicate"}},
		{"constant with a bad name", formExtSession, func(s *SessionSpec) { s.Login.Constants["a b"] = "x" }, Problem{q + "login.constants", "invalid_format"}},
		{"constant with a control character", formExtSession, func(s *SessionSpec) { s.Login.Constants["a"] = "x\ny" }, Problem{q + "login.constants", "invalid_format"}},
		{"too many constants", formExtSession, func(s *SessionSpec) {
			for _, k := range []string{"a", "b", "c", "d"} {
				s.Login.Constants[k] = "1"
			}
		}, Problem{q + "login.constants", "too_many"}},
		{"nest with a form body", formExtSession, func(s *SessionSpec) { s.Login.Nest = "params" }, Problem{q + "login.nest", "invalid_format"}},
		{"nest equal to the password", jsonExtSession, func(s *SessionSpec) { s.Login.Nest = "password" }, Problem{q + "login.nest", "duplicate"}},
		{"success pointer outside the rules", formExtSession, func(s *SessionSpec) { s.Login.Success.Pointer = "success" }, Problem{q + "login.success.pointer", "invalid_format"}},
		{"success without a value", formExtSession, func(s *SessionSpec) { s.Login.Success.Equals = "" }, Problem{q + "login.success.equals", "required"}},
		{"extra pointer outside the rules", formExtSession, func(s *SessionSpec) { s.Extra.Pointer = "/a b" }, Problem{q + "extra.pointer", "invalid_format"}},
		{"extra header Cookie", formExtSession, func(s *SessionSpec) { s.Extra.Header = "Cookie" }, Problem{q + "extra.header", "invalid_format"}},
		{"extra header Authorization", formExtSession, func(s *SessionSpec) { s.Extra.Header = "authorization" }, Problem{q + "extra.header", "invalid_format"}},
		{"extra header Host", formExtSession, func(s *SessionSpec) { s.Extra.Header = "Host" }, Problem{q + "extra.header", "invalid_format"}},
		{"extra header equal to the session header", func() *SessionSpec {
			s := formExtSession()
			s.Value = SessionValue{From: "json", Pointer: "/data/sid"}
			s.Send = SessionSend{In: "header", Name: "X-Syno-Token"}
			return s
		}, func(*SessionSpec) {}, Problem{q + "extra.header", "duplicate"}},
		{"expired body without codes", formExtSession, func(s *SessionSpec) { s.ExpiredBody.Codes = nil }, Problem{q + "expiredBody.codes", "required"}},
		{"expired body code out of range", formExtSession, func(s *SessionSpec) { s.ExpiredBody.Codes = []int{0} }, Problem{q + "expiredBody.codes[0]", "out_of_range"}},
		{"expired body duplicate code", formExtSession, func(s *SessionSpec) { s.ExpiredBody.Codes = []int{5, 5} }, Problem{q + "expiredBody.codes[1]", "duplicate"}},
		{"expired body pointer", formExtSession, func(s *SessionSpec) { s.ExpiredBody.Pointer = "error" }, Problem{q + "expiredBody.pointer", "invalid_format"}},
		{"no expired status and no body codes", formExtSession, func(s *SessionSpec) { s.Expired, s.ExpiredBody = nil, nil }, Problem{q + "expired", "required"}},
		{"logout method GET", formExtSession, func(s *SessionSpec) { s.Logout.Method = "GET" }, Problem{q + "logout.method", "invalid_format"}},
		{"logout body without POST", formExtSession, func(s *SessionSpec) { s.Logout.Method = "" }, Problem{q + "logout.body", "invalid_format"}},
		{"POST logout without a body", formExtSession, func(s *SessionSpec) { s.Logout.Body = "" }, Problem{q + "logout.body", "required"}},
		{"JSON logout body that is not JSON", jsonExtSession, func(s *SessionSpec) { s.Logout.Body = "service=session" }, Problem{q + "logout.body", "invalid_format"}},
		{"logout body too long", formExtSession, func(s *SessionSpec) { s.Logout.Body = strings.Repeat("a", 513) }, Problem{q + "logout.body", "too_long"}},
		{"logout body with a control character", formExtSession, func(s *SessionSpec) { s.Logout.Body = "a=1\r\nb=2" }, Problem{q + "logout.body", "invalid_format"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.base()
			tt.change(s)
			got := CheckManifest(extManifest(s), both)
			if !slices.Contains(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}
