package integration

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	// maxConnectionFields bounds ConnectionSpec.Fields.
	maxConnectionFields = 10
	// maxSecretPrefix bounds SecretSpec.Prefix, in bytes.
	maxSecretPrefix = 32
)

var (
	// headerToken is an RFC 9110 field name (token).
	headerToken = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")
	queryName   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	// deniedHeaders may not carry a secret: the transport or the host owns
	// them. Authorization is allowed: the host sets it from the secret.
	deniedHeaders = map[string]bool{
		"Host": true, "Cookie": true, "Content-Length": true, "Transfer-Encoding": true,
		"Connection": true, "Upgrade": true, "Te": true, "Trailer": true,
		"Keep-Alive": true, "User-Agent": true,
	}
)

// Origin returns u's origin as connections and secrets compare it:
// scheme://host[:port], scheme and host lower-cased, a trailing dot and the
// default port (80 for http, 443 for https) removed, IP addresses in their
// canonical form (ADR 0023).
func Origin(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	port := u.Port()
	if port == map[string]string{"http": "80", "https": "443"}[scheme] {
		port = ""
	}
	if port != "" {
		return scheme + "://" + net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return scheme + "://" + host
}

// checkConnection checks a manifest's connection spec; paths start with
// "connection".
func checkConnection(c ConnectionSpec, label labelCheck) []issue {
	var out []issue
	add := func(is *issue) {
		if is != nil {
			out = append(out, *is)
		}
	}
	const p = "connection"
	add(label(p+".labelKey", c.LabelKey))
	if len(c.Fields) > maxConnectionFields {
		add(newIssue(p+".fields", codeTooMany, "at most %d fields", maxConnectionFields))
	}
	out = append(out, checkFields(c.Fields, p, label)...)
	for j, f := range c.Fields {
		if f.Type == FieldConnection {
			add(newIssue(fmt.Sprintf("%s.fields[%d].type", p, j), CodeUnknownType, "field %q: no connection field inside a connection", f.Key))
		}
	}
	switch {
	case c.URLField == "" && c.Origin == "":
		add(newIssue(p, codeRequired, "needs urlField or origin"))
	case c.URLField != "" && c.Origin != "":
		add(newIssue(p+".origin", codeInvalidFormat, "urlField and origin are exclusive"))
	case c.URLField != "":
		if !hasRequiredURLField(c.Fields, c.URLField) {
			add(newIssue(p+".urlField", codeInvalidFormat, "urlField %q must name a required url field", c.URLField))
		}
	default:
		if !validFixedOrigin(c.Origin) {
			add(newIssue(p+".origin", codeInvalidURL, "origin %q must be https://host[:port] in canonical form", c.Origin))
		}
		if c.InsecureTLS {
			add(newIssue(p+".insecureTls", codeInvalidFormat, "insecureTls needs urlField"))
		}
	}
	if c.Secret != nil {
		out = append(out, checkSecret(*c.Secret, label)...)
	}
	return out
}

func hasRequiredURLField(fields []Field, key string) bool {
	for _, f := range fields {
		if f.Key == key {
			return f.Type == FieldURL && f.Required
		}
	}
	return false
}

// validFixedOrigin accepts an origin in the form Origin returns, over https,
// or over http to a loopback IP literal (tests with httptest).
func validFixedOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" || u.Path != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(s, "#") || Origin(u) != s {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		ip := net.ParseIP(u.Hostname())
		return ip != nil && ip.IsLoopback()
	}
	return false
}

func checkSecret(s SecretSpec, label labelCheck) []issue {
	var out []issue
	add := func(is *issue) {
		if is != nil {
			out = append(out, *is)
		}
	}
	const p = "connection.secret"
	add(label(p+".labelKey", s.LabelKey))
	if s.HelpKey != "" {
		add(label(p+".helpKey", s.HelpKey))
	}
	switch s.In {
	case SecretInHeader:
		if !headerToken.MatchString(s.Name) || deniedHeader(s.Name) {
			add(newIssue(p+".name", codeInvalidFormat, "header %q cannot carry a secret", s.Name))
		}
	case SecretInQuery:
		if !queryName.MatchString(s.Name) {
			add(newIssue(p+".name", codeInvalidFormat, "query parameter %q must match %s", s.Name, queryName))
		}
		if s.Prefix != "" {
			add(newIssue(p+".prefix", codeInvalidFormat, "prefix is for header secrets only"))
		}
	default:
		add(newIssue(p+".in", codeInvalidFormat, "in must be header or query"))
	}
	switch {
	case len(s.Prefix) > maxSecretPrefix:
		add(newIssue(p+".prefix", codeTooLong, "prefix longer than %d characters", maxSecretPrefix))
	case strings.ContainsFunc(s.Prefix, func(r rune) bool { return r < 0x20 || r > 0x7e }):
		add(newIssue(p+".prefix", codeInvalidFormat, "prefix must be printable ASCII"))
	}
	return out
}

func deniedHeader(name string) bool {
	c := strings.ToLower(name)
	if strings.HasPrefix(c, "proxy-") || strings.HasPrefix(c, "sec-") {
		return true
	}
	return deniedHeaders[http.CanonicalHeaderKey(name)]
}

// ResolveConnection builds what Fetch receives for a stored connection of an
// integration with spec: options canonical, insecureTls only where the spec
// allows it, origin from URLField's value or the fixed Origin. options must
// be valid for spec.Fields.
func ResolveConnection(spec *ConnectionSpec, id string, options json.RawMessage, insecureTLS bool) (Connection, error) {
	opts, err := CanonicalOptions(spec.Fields, options)
	if err != nil {
		return Connection{}, err
	}
	origin := spec.Origin
	if spec.URLField != "" {
		var values map[string]json.RawMessage
		var raw string
		if json.Unmarshal(opts, &values) != nil || json.Unmarshal(values[spec.URLField], &raw) != nil {
			return Connection{}, fmt.Errorf("connection %s: no %s", id, spec.URLField)
		}
		u, err := url.Parse(raw)
		if err != nil {
			return Connection{}, err
		}
		origin = Origin(u)
	}
	return Connection{ID: id, Options: opts, InsecureTLS: insecureTLS && spec.InsecureTLS, Origin: origin}, nil
}
