package integration

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	// maxConnectionFields bounds ConnectionSpec.Fields.
	maxConnectionFields = 10
	// maxSecretAffix bounds SecretSpec.Prefix and Suffix, in bytes.
	maxSecretAffix = 32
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
// scheme://host[:port], scheme and host lower-cased (ASCII only), the
// trailing dot of a multi-label host and the default port (80 for http, 443
// for https) removed, IP addresses in their canonical form (ADR 0023).
//
// It fails closed (ok false) when the string could not name where the
// transport connects: an empty host, a host with a byte >= 0x80 or a "%"
// (the transport converts non-ASCII hosts through IDNA, so "İnas.com" would
// look like "inas.com"; IPv6 zones), or a single-label host with a trailing
// dot ("nas." skips the resolver's search domains, so it is not "nas").
func Origin(u *url.URL) (origin string, ok bool) {
	scheme := asciiLower(u.Scheme)
	host := u.Hostname()
	if host == "" || strings.ContainsFunc(host, func(r rune) bool { return r >= 0x80 || r == '%' }) {
		return "", false
	}
	host = asciiLower(host)
	if trimmed, dot := strings.CutSuffix(host, "."); dot {
		if !strings.Contains(trimmed, ".") {
			return "", false
		}
		host = trimmed
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	port := u.Port()
	if port == map[string]string{"http": "80", "https": "443"}[scheme] {
		port = ""
	}
	if port != "" {
		return scheme + "://" + net.JoinHostPort(host, port), true
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return scheme + "://" + host, true
}

// asciiLower lower-cases A-Z only: Unicode case mapping is not what IDNA or
// the resolver do.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// ASCIIHost reports whether the host of a URL string, as written, is plain
// ASCII without percent-escapes. Field values must name hosts in punycode
// ("xn--..."): the origin secrets are bound to is then the host the
// transport connects to. The authority is read from the raw string, as the
// TypeScript validator does (its URL parser would convert the host itself).
func ASCIIHost(s string) bool {
	_, rest, ok := strings.Cut(s, "//")
	if !ok {
		return true
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	return !strings.ContainsFunc(rest, func(r rune) bool { return r >= 0x80 || r == '%' })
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
	address := c.Secret != nil && c.Secret.In == SecretInAddress
	switch {
	case address:
		// ADR 0063 Decision 1: the secret is the destination, so the spec names
		// no other one and cannot skip certificate checks (ADR 0019 Q6 = A).
		if c.URLField != "" {
			add(newIssue(p+".urlField", codeInvalidFormat, "an address secret takes no urlField"))
		}
		if c.Origin != "" {
			add(newIssue(p+".origin", codeInvalidFormat, "an address secret takes no origin"))
		}
		if c.InsecureTLS {
			add(newIssue(p+".insecureTls", codeInvalidFormat, "insecureTls is not allowed with an address secret"))
		}
	case c.URLField == "" && c.Origin == "":
		add(newIssue(p, codeRequired, "needs urlField, origin or an address secret"))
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
		out = append(out, checkSecret(*c.Secret, c.Fields, label)...)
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
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(s, "#") {
		return false
	}
	if o, ok := Origin(u); !ok || o != s {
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

func checkSecret(s SecretSpec, fields []Field, label labelCheck) []issue {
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
		if s.Suffix != "" {
			add(newIssue(p+".suffix", codeInvalidFormat, "suffix is for header secrets only"))
		}
	case SecretInSession:
		out = append(out, checkSession(s, fields, p)...)
	case SecretInBasic:
		out = append(out, checkBasic(s, fields, p)...)
	case SecretInSubsonic:
		out = append(out, checkSubsonic(s, fields, p)...)
	case SecretInWSLogin:
		out = append(out, checkWSLogin(s, fields, p)...)
	case SecretInAddress:
		if s.Name != "" {
			add(newIssue(p+".name", codeInvalidFormat, "name is not used by an address secret"))
		}
		if s.Prefix != "" {
			add(newIssue(p+".prefix", codeInvalidFormat, "prefix is for header secrets only"))
		}
		if s.Suffix != "" {
			add(newIssue(p+".suffix", codeInvalidFormat, "suffix is for header secrets only"))
		}
		if s.Optional {
			add(newIssue(p+".optional", codeInvalidFormat, "an address secret cannot be optional"))
		}
	default:
		add(newIssue(p+".in", codeInvalidFormat, "in must be header, query, basic, session, subsonic, wslogin or address"))
	}
	add(checkAffix(p+".prefix", "prefix", s.Prefix))
	add(checkAffix(p+".suffix", "suffix", s.Suffix))
	if s.In != SecretInSession && s.In != SecretInBasic && s.In != SecretInSubsonic && s.In != SecretInWSLogin && s.UserField != "" {
		add(newIssue(p+".userField", codeInvalidFormat, "userField is for basic, session and subsonic secrets only"))
	}
	if s.In != SecretInSession && s.Session != nil {
		add(newIssue(p+".session", codeInvalidFormat, "session is for session secrets only"))
	}
	return out
}

// checkBasic checks a secret of kind "basic" (ADR 0062 Decision 1): the host
// builds the header, so only the user name field may be named.
func checkBasic(s SecretSpec, fields []Field, p string) []issue {
	var out []issue
	if s.Name != "" {
		out = append(out, *newIssue(p+".name", codeInvalidFormat, "name is not used by a basic secret"))
	}
	if s.Prefix != "" {
		out = append(out, *newIssue(p+".prefix", codeInvalidFormat, "prefix is for header secrets only"))
	}
	if s.Suffix != "" {
		out = append(out, *newIssue(p+".suffix", codeInvalidFormat, "suffix is for header secrets only"))
	}
	if s.UserField != "" && !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == s.UserField && f.Type == FieldText }) {
		out = append(out, *newIssue(p+".userField", codeInvalidFormat, "userField %q must name a text field of the connection", s.UserField))
	}
	return out
}

var (
	// loginPath is the login path of a session secret: printable ASCII that
	// cannot carry a query, fragment, escape or authority.
	loginPath = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
	// cookieName is a cookie name a session secret looks for, optionally a
	// prefix ending in "*".
	cookieName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,63}\*?$`)
)

const (
	maxLoginPath      = 128
	maxSessionCookies = 4
)

// checkSession checks the session part of a secret of kind "session"
// (ADR 0062 Decision 1). Only the form body, a cookie that comes back and a
// cookie that goes out are built; the other shapes are refused until M14b.
func checkSession(s SecretSpec, fields []Field, p string) []issue {
	var out []issue
	add := func(is *issue) {
		if is != nil {
			out = append(out, *is)
		}
	}
	if s.Name != "" {
		add(newIssue(p+".name", codeInvalidFormat, "name is not used by a session secret"))
	}
	if s.Prefix != "" {
		add(newIssue(p+".prefix", codeInvalidFormat, "prefix is for header secrets only"))
	}
	if s.Suffix != "" {
		add(newIssue(p+".suffix", codeInvalidFormat, "suffix is for header secrets only"))
	}
	if s.UserField != "" && !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == s.UserField && f.Type == FieldText }) {
		add(newIssue(p+".userField", codeInvalidFormat, "userField %q must name a text field of the connection", s.UserField))
	}
	if s.Session == nil {
		add(newIssue(p+".session", codeRequired, "a session secret needs session"))
		return out
	}
	q := p + ".session"
	login, value := s.Session.Login, s.Session.Value
	switch {
	case len(login.Path) > maxLoginPath:
		add(newIssue(q+".login.path", codeTooLong, "path longer than %d characters", maxLoginPath))
	case !loginPath.MatchString(login.Path) || badPathSegments(login.Path):
		add(newIssue(q+".login.path", codeInvalidFormat, "path must start with / and have no query, fragment, escape or . / .. / empty segment"))
	}
	if login.Body != "form" && login.Body != "json" {
		add(newIssue(q+".login.body", codeInvalidFormat, "body must be form or json"))
	}
	switch {
	case s.UserField == "" && login.User != "":
		add(newIssue(q+".login.user", codeInvalidFormat, "user needs a userField"))
	case s.UserField != "" && !queryName.MatchString(login.User):
		add(newIssue(q+".login.user", codeInvalidFormat, "user must match %s", queryName))
	}
	switch {
	case !queryName.MatchString(login.Password):
		add(newIssue(q+".login.password", codeInvalidFormat, "password must match %s", queryName))
	case login.Password == login.User && login.User != "":
		add(newIssue(q+".login.password", codeDuplicate, "user and password need different names"))
	}
	if len(login.Refused) > 0 && !slices.Equal(login.Refused, []int{http.StatusBadRequest}) {
		add(newIssue(q+".login.refused", codeInvalidFormat, "refused can only be [400]"))
	}
	switch value.From {
	case "cookie":
		switch {
		case len(value.Names) == 0:
			add(newIssue(q+".value.names", codeRequired, "names needs a cookie name"))
		case len(value.Names) > maxSessionCookies:
			add(newIssue(q+".value.names", codeTooMany, "at most %d cookie names", maxSessionCookies))
		}
		for i, n := range value.Names {
			if !cookieName.MatchString(n) || n == "*" {
				add(newIssue(fmt.Sprintf("%s.value.names[%d]", q, i), codeInvalidFormat, "cookie name %q: letters, digits, _ . - and an optional * at the end", n))
			}
		}
		if value.Pointer != "" {
			add(newIssue(q+".value.pointer", codeInvalidFormat, "pointer is for from json only"))
		}
	case "json":
		if len(value.Names) > 0 {
			add(newIssue(q+".value.names", codeInvalidFormat, "names is for from cookie only"))
		}
		switch {
		case len(value.Pointer) > maxJSONPointer:
			add(newIssue(q+".value.pointer", codeTooLong, "pointer longer than %d characters", maxJSONPointer))
		case !validJSONPointer(value.Pointer):
			add(newIssue(q+".value.pointer", codeInvalidFormat, "pointer must be an RFC 6901 pointer of printable ASCII without spaces, starting with /"))
		}
	default:
		add(newIssue(q+".value.from", codeInvalidFormat, "from must be cookie or json"))
	}
	send := s.Session.Send
	switch send.In {
	case "cookie":
		if send.Name != "" {
			add(newIssue(q+".send.name", codeInvalidFormat, "name is for send in header only"))
		}
	case "header":
		if !headerToken.MatchString(send.Name) || deniedHeader(send.Name) || strings.EqualFold(send.Name, "Authorization") && !s.Session.AllowAuthorization {
			add(newIssue(q+".send.name", codeInvalidFormat, "header %q cannot carry a session", send.Name))
		}
	default:
		add(newIssue(q+".send.in", codeInvalidFormat, "send.in must be cookie or header"))
	}
	if s.Session.AllowAuthorization && (send.In != "header" || !strings.EqualFold(send.Name, "Authorization")) {
		add(newIssue(q+".allowAuthorization", codeInvalidFormat, "allowAuthorization is for a session sent as the Authorization header"))
	}
	// A cookie value goes back as a cookie, a JSON value as a header: the other
	// pairs have no name to send under.
	if (value.From == "cookie" && send.In == "header") || (value.From == "json" && send.In == "cookie") {
		add(newIssue(q+".send.in", codeInvalidFormat, "a %s value is sent back in a %s, not a %s", value.From, map[string]string{"cookie": "cookie", "json": "header"}[value.From], send.In))
	}
	if lo := s.Session.Logout; lo != nil {
		switch {
		case len(lo.Path) > maxLoginPath:
			add(newIssue(q+".logout.path", codeTooLong, "path longer than %d characters", maxLoginPath))
		case !loginPath.MatchString(lo.Path) || badPathSegments(lo.Path):
			add(newIssue(q+".logout.path", codeInvalidFormat, "path must start with / and have no query, fragment, escape or . / .. / empty segment"))
		}
		out = append(out, checkLogoutRequest(*lo, login.Body, q)...)
	}
	out = append(out, checkSessionExtension(s.Session, q)...)
	if len(s.Session.Expired) == 0 && s.Session.ExpiredBody == nil {
		add(newIssue(q+".expired", codeRequired, "expired needs a status"))
	}
	for i, st := range s.Session.Expired {
		switch {
		case st != http.StatusUnauthorized && st != http.StatusForbidden:
			add(newIssue(fmt.Sprintf("%s.expired[%d]", q, i), codeOutOfRange, "expired status must be 401 or 403"))
		case slices.Contains(s.Session.Expired[:i], st):
			add(newIssue(fmt.Sprintf("%s.expired[%d]", q, i), codeDuplicate, "duplicate status %d", st))
		}
	}
	return out
}

// Limits of the session extension (ADR 0081).
const (
	maxLoginConstants = 8
	maxConstantValue  = 128
	maxLogoutBody     = 512
	maxExpiredCodes   = 8
)

func printableASCII(v string) bool {
	return !strings.ContainsFunc(v, func(r rune) bool { return r < ' ' || r > '~' })
}

// checkLogoutRequest checks the method and constant body of a logout.
func checkLogoutRequest(lo SessionLogout, loginBody, q string) []issue {
	var out []issue
	switch {
	case lo.Method != "" && lo.Method != http.MethodPost:
		out = append(out, *newIssue(q+".logout.method", codeInvalidFormat, "method must be empty (DELETE) or POST"))
	case lo.Method == "" && lo.Body != "":
		out = append(out, *newIssue(q+".logout.body", codeInvalidFormat, "body is for a POST logout only"))
	case lo.Method == http.MethodPost && lo.Body == "":
		out = append(out, *newIssue(q+".logout.body", codeRequired, "a POST logout needs a body"))
	case len(lo.Body) > maxLogoutBody:
		out = append(out, *newIssue(q+".logout.body", codeTooLong, "body longer than %d bytes", maxLogoutBody))
	case lo.Body != "" && (!printableASCII(lo.Body) || loginBody == "json" && !json.Valid([]byte(lo.Body))):
		out = append(out, *newIssue(q+".logout.body", codeInvalidFormat, "body must be printable ASCII, and JSON when the login body is json"))
	}
	return out
}

// checkSessionExtension checks the login constants, success match, extra
// header and expired body codes (ADR 0081).
func checkSessionExtension(sp *SessionSpec, q string) []issue {
	var out []issue
	add := func(code, path, format string, args ...any) {
		out = append(out, *newIssue(q+path, code, format, args...))
	}
	l := sp.Login
	if len(l.Constants) > maxLoginConstants {
		add(codeTooMany, ".login.constants", "at most %d constants", maxLoginConstants)
	}
	for k, v := range l.Constants {
		switch {
		case !queryName.MatchString(k) || !printableASCII(v) || len(v) > maxConstantValue:
			add(codeInvalidFormat, ".login.constants", "constant %q: a plain name and a printable ASCII value of at most %d characters", k, maxConstantValue)
		case k == l.User || k == l.Password || l.Nest != "" && k == l.Nest:
			add(codeDuplicate, ".login.constants", "constant %q collides with the user, password or nest member", k)
		}
	}
	switch {
	case l.Nest == "":
	case l.Body != "json":
		add(codeInvalidFormat, ".login.nest", "nest is for a json body only")
	case !queryName.MatchString(l.Nest):
		add(codeInvalidFormat, ".login.nest", "nest must match %s", queryName)
	case l.Nest == l.User || l.Nest == l.Password:
		add(codeDuplicate, ".login.nest", "nest collides with the user or password member")
	}
	if l.Array && (l.Body != "json" || l.Nest == "" || l.User != "") {
		add(codeInvalidFormat, ".login.array", "array needs a json body and a nest, and takes no user")
	}
	if m := l.Success; m != nil {
		if !validJSONPointer(m.Pointer) {
			add(codeInvalidFormat, ".login.success.pointer", "pointer must be an RFC 6901 pointer of printable ASCII, starting with /")
		}
		if m.Equals == "" || len(m.Equals) > 64 || !printableASCII(m.Equals) {
			add(codeRequired, ".login.success.equals", "equals needs 1 to 64 printable ASCII characters")
		}
	}
	if x := sp.Extra; x != nil {
		if !validJSONPointer(x.Pointer) {
			add(codeInvalidFormat, ".extra.pointer", "pointer must be an RFC 6901 pointer of printable ASCII, starting with /")
		}
		switch {
		case !headerToken.MatchString(x.Header) || deniedHeader(x.Header) || strings.EqualFold(x.Header, "Authorization"):
			add(codeInvalidFormat, ".extra.header", "header %q cannot carry a session value", x.Header)
		case strings.EqualFold(x.Header, sp.Send.Name):
			add(codeDuplicate, ".extra.header", "header %q is already the session header", x.Header)
		}
	}
	if b := sp.ExpiredBody; b != nil {
		if !validJSONPointer(b.Pointer) {
			add(codeInvalidFormat, ".expiredBody.pointer", "pointer must be an RFC 6901 pointer of printable ASCII, starting with /")
		}
		if len(b.Codes) == 0 || len(b.Codes) > maxExpiredCodes {
			add(codeRequired, ".expiredBody.codes", "1 to %d codes", maxExpiredCodes)
		}
		for i, c := range b.Codes {
			switch {
			case c < 1 || c > 9999:
				add(codeOutOfRange, fmt.Sprintf(".expiredBody.codes[%d]", i), "code must be 1 to 9999")
			case slices.Contains(b.Codes[:i], c):
				add(codeDuplicate, fmt.Sprintf(".expiredBody.codes[%d]", i), "duplicate code %d", c)
			}
		}
	}
	return out
}

// maxJSONPointer is the longest pointer to a session value in a login answer.
const maxJSONPointer = 128

// validJSONPointer reports an RFC 6901 pointer of 2 to maxJSONPointer
// printable ASCII characters without spaces, starting with "/", whose "~" is
// always "~0" or "~1".
func validJSONPointer(p string) bool {
	if len(p) < 2 || len(p) > maxJSONPointer || p[0] != '/' {
		return false
	}
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c <= ' ' || c > '~':
			return false
		case c == '~' && (i+1 >= len(p) || p[i+1] != '0' && p[i+1] != '1'):
			return false
		}
	}
	return true
}

// badPathSegments reports a "." or ".." segment, or an empty one (a "//"):
// every segment of a login path names something.
func badPathSegments(p string) bool {
	rest := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")
	if rest == "" {
		return false
	}
	for seg := range strings.SplitSeq(rest, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// checkAffix checks a secret's constant prefix or suffix: at most
// maxSecretAffix bytes of printable ASCII.
func checkAffix(path, what, s string) *issue {
	switch {
	case len(s) > maxSecretAffix:
		return newIssue(path, codeTooLong, "%s longer than %d characters", what, maxSecretAffix)
	case strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r > 0x7e }):
		return newIssue(path, codeInvalidFormat, "%s must be printable ASCII", what)
	}
	return nil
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
	// An empty origin is for address specs only (ADR 0063 Decision 3).
	if spec.URLField == "" && spec.Origin == "" && (spec.Secret == nil || spec.Secret.In != SecretInAddress) {
		return Connection{}, fmt.Errorf("connection %s: no origin", id)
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
		var ok bool
		if origin, ok = Origin(u); !ok {
			return Connection{}, fmt.Errorf("connection %s: no origin for %s", id, spec.URLField)
		}
	}
	address := origin
	if spec.URLField != "" {
		var values map[string]json.RawMessage
		_ = json.Unmarshal(opts, &values)
		_ = json.Unmarshal(values[spec.URLField], &address)
	}
	return Connection{ID: id, Options: opts, InsecureTLS: insecureTLS && spec.InsecureTLS, Origin: origin, URL: address}, nil
}
