package plugin

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// template is a string with {{options.<key>}} placeholders, parsed at load.
type template struct {
	parts []tpart
	// urlStart means the template starts with a url field placeholder,
	// which supplies scheme, host and path prefix (ADR 0022).
	urlStart bool
	// host (lower case, with its port if any) and scheme of a url that
	// does not start with a url field, set by compileURL.
	host, scheme string
}

// tpart is a literal or, when key is set, a placeholder.
type tpart struct {
	lit string
	key string
}

var placeholder = regexp.MustCompile(`^\{\{options\.([A-Za-z0-9]{1,32})\}\}`)

// parseTemplate splits s into literals and placeholders of fields of type
// text, number, select or url.
func parseTemplate(s string, fields map[string]integration.Field, path string, ps *problems) (template, bool) {
	var t template
	ok := true
	for s != "" {
		i := strings.Index(s, "{{")
		if i < 0 {
			t.parts = append(t.parts, tpart{lit: s})
			break
		}
		if i > 0 {
			t.parts = append(t.parts, tpart{lit: s[:i]})
		}
		m := placeholder.FindStringSubmatch(s[i:])
		if m == nil {
			ps.add(path, CodeInvalidTemplate)
			return t, false
		}
		f, known := fields[m[1]]
		switch {
		case !known:
			ps.add(path, CodeUnknownOption)
			ok = false
		case f.Type != integration.FieldText && f.Type != integration.FieldNumber &&
			f.Type != integration.FieldSelect && f.Type != integration.FieldURL:
			ps.add(path, CodeInvalidOptionType)
			ok = false
		}
		t.parts = append(t.parts, tpart{key: m[1]})
		s = s[i+len(m[0]):]
	}
	return t, ok
}

// compileURL checks the url template: http(s) only; a url field only at
// the very start, followed by "/", "?" or nothing; other placeholders only
// in the path (after the host, before "?" or "#"); a fixed host must be in
// permissions.hosts.
func compileURL(s string, fields map[string]integration.Field, hosts []hostPattern, path string, ps *problems) template {
	t, ok := parseTemplate(s, fields, path, ps)
	if !ok {
		return t
	}
	sample := "" // the template with placeholders filled in, to parse it
	for i, p := range t.parts {
		if p.key == "" {
			sample += p.lit
			continue
		}
		if fields[p.key].Type == integration.FieldURL {
			if i != 0 {
				ps.add(path, CodeInvalidPlacement)
				return t
			}
			t.urlStart = true
			sample = "http://host.invalid"
			continue
		}
		if !t.urlStart && !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(sample, "https://"), "http://"), "/") ||
			strings.ContainsAny(sample, "?#") {
			ps.add(path, CodeInvalidPlacement)
			return t
		}
		sample += "x"
	}
	if t.urlStart && len(t.parts) > 1 && !strings.HasPrefix(t.parts[1].lit, "/") && !strings.HasPrefix(t.parts[1].lit, "?") {
		ps.add(path, CodeInvalidPlacement)
		return t
	}
	u, err := url.Parse(sample)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		!strings.HasPrefix(sample, u.Scheme+"://") {
		ps.add(path, CodeInvalidURL)
		return t
	}
	if !t.urlStart {
		if !permitted(u, hosts, nil) {
			ps.add(path, CodeHostNotPermitted)
		}
		t.host, t.scheme = strings.ToLower(u.Host), strings.ToLower(u.Scheme)
	}
	return t
}

// optionValues reads canonical options as text: strings as they are,
// numbers as written. Booleans and lists are not placeholders.
func optionValues(raw json.RawMessage) (map[string]string, bool) {
	var obj map[string]json.RawMessage
	if len(raw) > 0 && json.Unmarshal(raw, &obj) != nil {
		return nil, false
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		var s string
		if json.Unmarshal(v, &s) == nil {
			out[k] = s
			continue
		}
		var n json.Number
		if json.Unmarshal(v, &n) == nil {
			out[k] = n.String()
		}
	}
	return out, true
}

// render fills in the placeholders, escaping each value with esc. complete
// is false when a placeholder's value is empty or absent.
func (t template) render(opts map[string]string, esc func(string) string) (s string, complete bool) {
	var b strings.Builder
	complete = true
	for i, p := range t.parts {
		if p.key == "" {
			b.WriteString(p.lit)
			continue
		}
		v := opts[p.key]
		if v == "" {
			complete = false
		}
		if i == 0 && t.urlStart {
			// Validated as an absolute http(s) URL by its field (ADR 0015).
			if len(t.parts) > 1 && strings.HasPrefix(t.parts[1].lit, "/") {
				v = strings.TrimRight(v, "/")
			}
			b.WriteString(v)
			continue
		}
		b.WriteString(esc(v))
	}
	return b.String(), complete
}

func raw(s string) string { return s }

// identityPrefixes are header families that forward-auth proxies use to
// tell a service who the user is (Authelia, Authentik, oauth2-proxy, Grafana,
// Cloudflare Access, Pomerium): a plugin must not claim an identity to a
// service that trusts its LAN.
var identityPrefixes = []string{
	"proxy-", "sec-", "x-forwarded-", "remote-", "x-remote-", "x-authentik-",
	"x-auth-request-", "x-webauth-", "cf-access-", "x-pomerium-",
}

// deniedHeader reports headers a plugin may not set: they carry the host's
// identity or credentials, are hop-by-hop (ADR 0022), or name a user to an
// auth proxy. extra adds the names this host trusts (its -auth-header).
func deniedHeader(name string, extra []string) bool {
	n := strings.ToLower(name)
	switch n {
	case "host", "cookie", "authorization", "connection", "keep-alive", "te", "trailer",
		"transfer-encoding", "upgrade", "user-agent", "content-length", "forwarded", "x-real-ip",
		"x-user", "x-email", "x-username", "accept-encoding":
		return true
	}
	for _, p := range identityPrefixes {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	for _, e := range extra {
		if strings.EqualFold(n, e) {
			return true
		}
	}
	return false
}

// validHeaderName is an RFC 9110 token.
func validHeaderName(s string) bool {
	if s == "" || len(s) > 100 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}
