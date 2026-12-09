package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// connManifest is goodManifest with a valid connection (user URL, TLS
// opt-in, header secret) and a card field using it (cards[0].fields[4]).
func connManifest() Manifest {
	m := goodManifest()
	for _, loc := range []string{"en", "es"} {
		texts := map[string]string{}
		for k, v := range m.I18n[loc] {
			texts[k] = v
		}
		texts["conn"], texts["s.label"], texts["s.help"] = "Server", "API key", "Where to find it"
		m.I18n[loc] = texts
	}
	m.Connection = &ConnectionSpec{
		LabelKey: "conn",
		Fields: []Field{
			{Key: "url", Type: FieldURL, LabelKey: "f.label", Required: true},
			{Key: "user", Type: FieldText, LabelKey: "f.label"},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret:      &SecretSpec{LabelKey: "s.label", HelpKey: "s.help", In: SecretInHeader, Name: "X-Api-Key"},
	}
	m.Cards[0].Fields = append(m.Cards[0].Fields, Field{Key: "connection", Type: FieldConnection, LabelKey: "f.label", Required: true})
	return m
}

// fixed turns the connection into one with a fixed upstream origin.
func fixed(m *Manifest, origin string) {
	m.Connection.URLField, m.Connection.InsecureTLS, m.Connection.Origin = "", false, origin
}

func TestConnectionSpecRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	secret := func(m *Manifest) *SecretSpec { return m.Connection.Secret }
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"neither urlField nor origin", func(m *Manifest) { m.Connection.URLField = "" }, Problem{"connection", "required"}},
		{"both urlField and origin", func(m *Manifest) { m.Connection.Origin = "https://a.example" }, Problem{"connection.origin", "invalid_format"}},
		{"urlField names a missing field", func(m *Manifest) { m.Connection.URLField = "nope" }, Problem{"connection.urlField", "invalid_format"}},
		{"urlField names a non-url field", func(m *Manifest) { m.Connection.URLField = "user" }, Problem{"connection.urlField", "invalid_format"}},
		{"urlField names an optional field", func(m *Manifest) { m.Connection.Fields[0].Required = false }, Problem{"connection.urlField", "invalid_format"}},
		{"origin with a path", func(m *Manifest) { fixed(m, "https://a.example/api") }, Problem{"connection.origin", "invalid_url"}},
		{"origin with a slash", func(m *Manifest) { fixed(m, "https://a.example/") }, Problem{"connection.origin", "invalid_url"}},
		{"origin with a query", func(m *Manifest) { fixed(m, "https://a.example?x=1") }, Problem{"connection.origin", "invalid_url"}},
		{"origin with a fragment", func(m *Manifest) { fixed(m, "https://a.example#x") }, Problem{"connection.origin", "invalid_url"}},
		{"origin with user info", func(m *Manifest) { fixed(m, "https://u@a.example") }, Problem{"connection.origin", "invalid_url"}},
		{"origin over http", func(m *Manifest) { fixed(m, "http://a.example") }, Problem{"connection.origin", "invalid_url"}},
		{"origin over http to a private address", func(m *Manifest) { fixed(m, "http://192.168.1.2") }, Problem{"connection.origin", "invalid_url"}},
		{"origin with another scheme", func(m *Manifest) { fixed(m, "ftp://a.example") }, Problem{"connection.origin", "invalid_url"}},
		{"origin not in canonical form", func(m *Manifest) { fixed(m, "https://A.example:443") }, Problem{"connection.origin", "invalid_url"}},
		{"insecureTls with origin", func(m *Manifest) {
			fixed(m, "https://a.example")
			m.Connection.InsecureTLS = true
		}, Problem{"connection.insecureTls", "invalid_format"}},
		{"secret in a cookie", func(m *Manifest) { secret(m).In = "cookie" }, Problem{"connection.secret.in", "invalid_format"}},
		{"header name not a token", func(m *Manifest) { secret(m).Name = "X Api" }, Problem{"connection.secret.name", "invalid_format"}},
		{"empty header name", func(m *Manifest) { secret(m).Name = "" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Host", func(m *Manifest) { secret(m).Name = "host" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Cookie", func(m *Manifest) { secret(m).Name = "Cookie" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Content-Length", func(m *Manifest) { secret(m).Name = "Content-Length" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Transfer-Encoding", func(m *Manifest) { secret(m).Name = "Transfer-Encoding" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Connection", func(m *Manifest) { secret(m).Name = "Connection" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Upgrade", func(m *Manifest) { secret(m).Name = "Upgrade" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header TE", func(m *Manifest) { secret(m).Name = "te" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Trailer", func(m *Manifest) { secret(m).Name = "Trailer" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Keep-Alive", func(m *Manifest) { secret(m).Name = "Keep-Alive" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header User-Agent", func(m *Manifest) { secret(m).Name = "User-Agent" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Proxy-*", func(m *Manifest) { secret(m).Name = "proxy-authorization" }, Problem{"connection.secret.name", "invalid_format"}},
		{"header Sec-*", func(m *Manifest) { secret(m).Name = "Sec-Fetch-Site" }, Problem{"connection.secret.name", "invalid_format"}},
		{"query name with a space", func(m *Manifest) { secret(m).In, secret(m).Name = SecretInQuery, "api key" }, Problem{"connection.secret.name", "invalid_format"}},
		{"query name too long", func(m *Manifest) {
			secret(m).In, secret(m).Name = SecretInQuery, strings.Repeat("k", 65)
		}, Problem{"connection.secret.name", "invalid_format"}},
		{"prefix on a query secret", func(m *Manifest) {
			secret(m).In, secret(m).Name, secret(m).Prefix = SecretInQuery, "key", "x"
		}, Problem{"connection.secret.prefix", "invalid_format"}},
		{"prefix too long", func(m *Manifest) { secret(m).Prefix = strings.Repeat("p", 33) }, Problem{"connection.secret.prefix", "too_long"}},
		{"prefix with a control character", func(m *Manifest) { secret(m).Prefix = "Bearer\r\n" }, Problem{"connection.secret.prefix", "invalid_format"}},
		{"suffix on a query secret", func(m *Manifest) {
			secret(m).In, secret(m).Name, secret(m).Suffix = SecretInQuery, "key", "x"
		}, Problem{"connection.secret.suffix", "invalid_format"}},
		{"suffix too long", func(m *Manifest) { secret(m).Suffix = strings.Repeat("s", 33) }, Problem{"connection.secret.suffix", "too_long"}},
		{"suffix with a control character", func(m *Manifest) { secret(m).Suffix = "\"\n" }, Problem{"connection.secret.suffix", "invalid_format"}},
		{"suffix with a non-ASCII character", func(m *Manifest) { secret(m).Suffix = "»" }, Problem{"connection.secret.suffix", "invalid_format"}},
		{"missing connection label", func(m *Manifest) { m.Connection.LabelKey = "nope" }, Problem{"connection.labelKey", "missing_label"}},
		{"missing secret label", func(m *Manifest) { delete(m.I18n["es"], "s.label") }, Problem{"connection.secret.labelKey", "missing_label"}},
		{"missing secret help", func(m *Manifest) { delete(m.I18n["es"], "s.help") }, Problem{"connection.secret.helpKey", "missing_label"}},
		{"missing connection field label", func(m *Manifest) { m.Connection.Fields[1].LabelKey = "nope" }, Problem{"connection.fields[1].labelKey", "missing_label"}},
		{"bad connection field", func(m *Manifest) { m.Connection.Fields[1].Type = "secret" }, Problem{"connection.fields[1].type", "unknown_type"}},
		{"duplicate connection field key", func(m *Manifest) { m.Connection.Fields[1].Key = "url" }, Problem{"connection.fields[1].key", "duplicate"}},
		{"too many connection fields", func(m *Manifest) {
			for i := range 9 {
				m.Connection.Fields = append(m.Connection.Fields, Field{Key: fmt.Sprintf("f%d", i), Type: FieldText, LabelKey: "f.label"})
			}
		}, Problem{"connection.fields", "too_many"}},
		{"connection field inside the connection", func(m *Manifest) {
			m.Connection.Fields = append(m.Connection.Fields, Field{Key: "other", Type: FieldConnection, LabelKey: "f.label", Required: true})
		}, Problem{"connection.fields[2].type", "unknown_type"}},
		{"two connection fields in a card", func(m *Manifest) {
			m.Cards[0].Fields = append(m.Cards[0].Fields, Field{Key: "other", Type: FieldConnection, LabelKey: "f.label", Required: true})
		}, Problem{"cards[0].fields[5].type", "duplicate"}},
		{"optional connection field", func(m *Manifest) { m.Cards[0].Fields[4].Required = false }, Problem{"cards[0].fields[4].required", "invalid_format"}},
		{"connection field without a connection", func(m *Manifest) { m.Connection = nil }, Problem{"cards[0].fields[4].type", "unknown_type"}},
		{"connection as list items", func(m *Manifest) { m.Cards[0].Fields[3].Items = FieldConnection }, Problem{"cards[0].fields[3].items", "unknown_type"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := connManifest()
			tt.change(&m)
			if ps := CheckManifest(m, both); !slices.Contains(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
			if _, err := NewRegistry(stub{m}); err == nil {
				t.Fatal("NewRegistry accepted it")
			}
		})
	}
}

func TestConnectionSpecAccepted(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	tests := []struct {
		name   string
		change func(m *Manifest)
	}{
		{"user URL with TLS opt-in and header secret", func(*Manifest) {}},
		{"fixed https origin", func(m *Manifest) { fixed(m, "https://opendata.aemet.es") }},
		{"fixed origin with a port", func(m *Manifest) { fixed(m, "https://a.example:8443") }},
		{"fixed http origin on a loopback IP", func(m *Manifest) { fixed(m, "http://127.0.0.1:8080") }},
		{"fixed http origin on IPv6 loopback", func(m *Manifest) { fixed(m, "http://[::1]:8080") }},
		{"Authorization header with a prefix", func(m *Manifest) {
			m.Connection.Secret.Name, m.Connection.Secret.Prefix = "Authorization", "Bearer "
		}},
		{"Authorization header with a prefix and a suffix", func(m *Manifest) {
			s := m.Connection.Secret
			s.Name, s.Prefix, s.Suffix = "Authorization", "MediaBrowser Token=\"", "\""
		}},
		{"query secret", func(m *Manifest) {
			m.Connection.Secret.In, m.Connection.Secret.Name = SecretInQuery, "api_key"
		}},
		{"no secret, no help", func(m *Manifest) { m.Connection.Secret = nil }},
		{"no fields with a fixed origin", func(m *Manifest) {
			fixed(m, "https://a.example")
			m.Connection.Fields = nil
		}},
		{"connection spec without a connection card", func(m *Manifest) { m.Cards[0].Fields = m.Cards[0].Fields[:4] }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := connManifest()
			tt.change(&m)
			if ps := CheckManifest(m, both); len(ps) != 0 {
				t.Fatalf("problems %v", ps)
			}
		})
	}
}

// tester is stub with a ConnectionTester.
type tester struct{ stub }

func (tester) TestConnection(context.Context, Connection, Env) error { return nil }

func TestRegistryMarksTestableConnections(t *testing.T) {
	m := connManifest()
	m.Connection.Testable = true // declared: ignored
	other := connManifest()
	other.ID, other.Cards[0].Type = "other", "other.card"
	r, err := NewRegistry(stub{m}, tester{stub{other}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, m := range r.Manifests() {
		got[m.ID] = m.Connection.Testable
	}
	if got["demo"] || !got["other"] {
		t.Fatalf("testable = %v, want only the tester", got)
	}
	if !m.Connection.Testable {
		t.Fatal("the registry changed the caller's manifest")
	}
	spec, impl, ok := r.Integration("other")
	if !ok || impl == nil || spec.ID != "other" || spec.Connection == nil {
		t.Fatalf("Integration(other) = %+v %v %v", spec, impl, ok)
	}
	if _, _, ok := r.Integration("nope"); ok {
		t.Fatal("found an unknown integration")
	}
	var empty *Registry
	if _, _, ok := empty.Integration("demo"); ok {
		t.Fatal("nil registry is not empty")
	}
}

func TestOrigin(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://a.example", "https://a.example"},
		{"HTTPS://A.Example:443/x?y#z", "https://a.example"},
		{"http://NAS.lan:80/", "http://nas.lan"},
		{"http://nas.lan.:8096", "http://nas.lan:8096"},
		{"https://a.example:80", "https://a.example:80"},
		{"http://[::1]:80/x", "http://[::1]"},
		{"http://[0:0::1]:8080", "http://[::1]:8080"},
		{"https://user:pw@a.example", "https://a.example"},
		{"http://inas.com", "http://inas.com"},
		{"http://xn--inas-qwc.com", "http://xn--inas-qwc.com"},
		{"http://nas/x", "http://nas"},
		// Fails closed (""): the transport would convert a non-ASCII host
		// through IDNA, so the string would not name where it connects.
		{"http://İnas.com", ""},
		{"http://bücher.de", ""},
		{"http://b%C3%BCcher.de", ""},
		{"http://[fe80::1%25eth0]:80", ""},
		// "nas." is not "nas": the resolver skips search domains for it.
		{"http://nas.", ""},
		{"http://nas.:80", ""},
		{"http:///x", ""},
	}
	for _, tt := range tests {
		u, err := url.Parse(tt.in)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := Origin(u)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("Origin(%s) = %q, %v; want %q", tt.in, got, ok, tt.want)
		}
	}
}

func TestResolveConnectionRefusesNonASCIIHosts(t *testing.T) {
	m := connManifest()
	m.Connection.Fields[0].Required = true
	// The field rule refuses it first; ResolveConnection fails closed too.
	if _, err := ResolveConnection(m.Connection, "k1", json.RawMessage(`{"url":"http://İnas.com"}`), false); err == nil {
		t.Fatal("non-ASCII host resolved")
	}
}

func TestConnectionSpecJSON(t *testing.T) {
	m := connManifest()
	b, err := json.Marshal(m.Connection)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"labelKey":"conn","fields":[{"key":"url","type":"url","labelKey":"f.label","required":true},` +
		`{"key":"user","type":"text","labelKey":"f.label"}],"urlField":"url","insecureTls":true,` +
		`"secret":{"labelKey":"s.label","helpKey":"s.help","in":"header","name":"X-Api-Key"},"testable":false,"actionSwitch":false}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
	if b, _ := json.Marshal(goodManifest()); strings.Contains(string(b), "connection") {
		t.Fatalf("manifest without a connection: %s", b)
	}
}

func TestResolveConnection(t *testing.T) {
	m := connManifest()
	c, err := ResolveConnection(m.Connection, "k1", json.RawMessage(`{"user":"me","url":"HTTPS://NAS.lan:443/x"}`), true)
	if err != nil {
		t.Fatal(err)
	}
	want := Connection{ID: "k1", Options: json.RawMessage(`{"url":"HTTPS://NAS.lan:443/x","user":"me"}`), InsecureTLS: true, Origin: "https://nas.lan"}
	if c.ID != want.ID || string(c.Options) != string(want.Options) || c.InsecureTLS != want.InsecureTLS || c.Origin != want.Origin {
		t.Fatalf("got %+v (options %s)", c, c.Options)
	}

	fixed(&m, "https://opendata.aemet.es")
	m.Connection.Fields = nil
	c, err = ResolveConnection(m.Connection, "k2", nil, true)
	if err != nil || c.Origin != "https://opendata.aemet.es" || c.InsecureTLS || string(c.Options) != `{}` {
		t.Fatalf("fixed origin: %+v, %v", c, err)
	}

	m = connManifest()
	if _, err := ResolveConnection(m.Connection, "k3", json.RawMessage(`{}`), false); err == nil {
		t.Fatal("invalid options resolved")
	}
}

func TestKeyWithConnection(t *testing.T) {
	base := func() Card {
		return Card{Type: "demo.card", Options: json.RawMessage(`{"connection":"k1"}`),
			Connection: &Connection{ID: "k1", Options: json.RawMessage(`{"url":"https://a.lan"}`), Origin: "https://a.lan"}}
	}
	k := Key(base(), "1")
	if Key(base(), "1") != k {
		t.Fatal("equal cards, different keys")
	}
	changes := map[string]func(c *Card){
		"no connection": func(c *Card) { c.Connection = nil },
		"id":            func(c *Card) { c.Connection.ID = "k2" },
		"options":       func(c *Card) { c.Connection.Options = json.RawMessage(`{"url":"https://b.lan"}`) },
		"insecureTls":   func(c *Card) { c.Connection.InsecureTLS = true },
		"secret rev":    func(c *Card) { c.Connection.SecretRev = "4f9c1e7a20b3d865" },
	}
	for name, change := range changes {
		c := base()
		change(&c)
		if Key(c, "1") == k {
			t.Errorf("%s: same key", name)
		}
	}
	// Layout of the connection options does not matter.
	c := base()
	c.Connection.Options = json.RawMessage("{\n  \"url\": \"https://a.lan\"\n}")
	if Key(c, "1") != k {
		t.Error("layout changed the key")
	}
}
