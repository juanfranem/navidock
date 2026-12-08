package plugin

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// RuntimeDeclarative is the "runtime" of declarative packages (ADR 0022):
// one HTTP GET per card, mapped onto the card's view. No plugin code runs.
const RuntimeDeclarative = "declarative"

// Problem codes of the declarative runtime (with the package codes).
const (
	CodeTooMany           = "too_many"
	CodeOutOfRange        = "out_of_range"
	CodeInvalidHost       = "invalid_host"
	CodeHostNotPermitted  = "host_not_permitted"
	CodeInvalidURL        = "invalid_url"
	CodeInvalidTemplate   = "invalid_template"
	CodeUnknownOption     = "unknown_option"
	CodeInvalidOptionType = "invalid_option_type"
	CodeInvalidPlacement  = "invalid_placement"
	CodeDeniedHeader      = "denied_header"
	CodeInvalidExpression = "invalid_expression"
	CodeEachNotAllowed    = "each_not_allowed"
	CodeStatNotAllowed    = "stat_not_allowed"
)

// Fetch block limits (ADR 0022).
const (
	maxFetchBlock   = 16 << 10
	defaultMaxBytes = 256 << 10
	maxMaxBytes     = 2 << 20
)

var fetchKeys = []string{"url", "query", "headers", "maxBytes", "data", "stat"}

// Declarative is the declarative Runtime. DeniedHeaders adds header names a
// plugin may not set on top of the fixed list: the host's -auth-header.
type Declarative struct {
	DeniedHeaders []string
}

// Name implements Runtime.
func (Declarative) Name() string { return RuntimeDeclarative }

// Check implements Runtime: everything is checked at install and load
// time, so a fetch does no parsing.
func (r Declarative) Check(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest) []Problem {
	_, ps := compile(perms, cards, m, r.denied)
	return ps
}

// New implements Runtime.
func (r Declarative) New(pkg Package) (integration.Integration, error) {
	d, ps := compile(pkg.Permissions, pkg.Fetch, pkg.Manifest, r.denied)
	if len(ps) > 0 {
		return nil, &Error{Problems: ps}
	}
	d.source = pkg.Source
	return d, nil
}

// declarative is a loaded declarative plugin.
type declarative struct {
	manifest integration.Manifest
	hosts    []hostPattern
	cards    map[string]*cardFetch
	source   string // Package.Source
}

// Source implements integration.Sourced: the repository the plugin was
// installed from, which its connection secrets are bound to (ADR 0023, #75).
func (d *declarative) Source() string { return d.source }

// cardFetch is one card's compiled fetch block.
type cardFetch struct {
	spec     integration.CardSpec
	url      template
	query    []namedTemplate // sorted by name
	headers  []namedTemplate // sorted by name
	maxBytes int64
	data     objMap
	stat     *objMap
	// hasConn: the card spec has a connection field, so its requests may
	// use {{connection.<key>}} and go to the connection's origin (M8f).
	hasConn bool
	// connStart: the url starts with the connection's urlField; only then
	// does the guard allow the connection's origin.
	connStart bool
}

type namedTemplate struct {
	name string
	t    template
}

func (r Declarative) denied(name string) bool { return deniedHeader(name, r.DeniedHeaders) }

func compile(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest, denied func(string) bool) (*declarative, []Problem) {
	var ps problems
	d := &declarative{manifest: m, hosts: checkPermissions(perms, &ps), cards: map[string]*cardFetch{}}
	var connFields map[string]integration.Field
	var connURL string
	if cs := m.Connection; cs != nil {
		connFields, connURL = fieldsByKey(cs.Fields), cs.URLField
		// The user types the secret; a plugin may not make it claim an
		// identity (or set a header it could not set itself). Authorization
		// is what secret headers are for.
		if s := cs.Secret; s != nil && s.In == integration.SecretInHeader && !strings.EqualFold(s.Name, "Authorization") && denied(s.Name) {
			ps.add("manifest.connection.secret.name", CodeDeniedHeader)
		}
	}
	for i, spec := range m.Cards {
		path := fmt.Sprintf("manifest.cards[%d].fetch", i)
		sc := scope{options: fieldsByKey(spec.Fields)}
		if hasConnectionField(spec) {
			sc.conn, sc.connURL = connFields, connURL
		}
		if c, ok := compileCard(spec, cards[spec.Type], path, sc, d.hosts, denied, m.I18n["en"], &ps); ok {
			d.cards[spec.Type] = c
		}
	}
	return d, ps
}

// fieldsByKey indexes fields by key.
func fieldsByKey(fs []integration.Field) map[string]integration.Field {
	out := make(map[string]integration.Field, len(fs))
	for _, f := range fs {
		out[f.Key] = f
	}
	return out
}

func hasConnectionField(spec integration.CardSpec) bool {
	return slices.ContainsFunc(spec.Fields, func(f integration.Field) bool { return f.Type == integration.FieldConnection })
}

func compileCard(spec integration.CardSpec, raw json.RawMessage, path string, sc scope, hosts []hostPattern, denied func(string) bool, texts map[string]string, ps *problems) (*cardFetch, bool) {
	if raw == nil {
		ps.add(path, CodeRequired)
		return nil, false
	}
	if len(raw) > maxFetchBlock {
		ps.add(path, CodeTooLarge)
		return nil, false
	}
	obj, ok := object(raw)
	if !ok {
		ps.add(path, CodeInvalidFormat)
		return nil, false
	}
	before := len(*ps)
	for _, k := range sortedKeys(obj) {
		if !slices.Contains(fetchKeys, k) {
			ps.add(child(path, k), CodeUnknownField)
		}
	}
	c := &cardFetch{spec: spec, maxBytes: defaultMaxBytes, hasConn: sc.conn != nil}
	var rawURL string
	if !has(obj, "url") {
		ps.add(path+".url", CodeRequired)
	} else if json.Unmarshal(obj["url"], &rawURL) != nil {
		ps.add(path+".url", CodeInvalidFormat)
	} else {
		n := len(*ps)
		c.url = compileURL(rawURL, sc, hosts, path+".url", ps)
		// A connection card's requests start at the connection's address:
		// the guard allows that origin only then, so no other server can
		// redirect the secret to a path of its choosing.
		if sc.conn != nil && len(*ps) == n && !c.url.startsAt(sc.connURL) {
			ps.add(path+".url", CodeInvalidPlacement)
		}
		c.connStart = sc.conn != nil && c.url.startsAt(sc.connURL)
	}
	c.query = compileTemplates(obj["query"], sc, path+".query", nil, ps)
	c.headers = compileTemplates(obj["headers"], sc, path+".headers", denied, ps)
	if raw, ok := obj["maxBytes"]; ok {
		var n int64
		if json.Unmarshal(raw, &n) != nil || n < 1 || n > maxMaxBytes {
			ps.add(path+".maxBytes", CodeOutOfRange)
		}
		c.maxBytes = n
	}
	if raw, ok := obj["data"]; !ok {
		ps.add(path+".data", CodeRequired)
	} else {
		c.data = compileObject(raw, shapes[spec.View], path+".data", ps)
		if spec.View == "counts" {
			checkCountLabels(c.data, texts, path+".data", ps)
		}
	}
	if raw, ok := obj["stat"]; ok {
		if !spec.Stat {
			ps.add(path+".stat", CodeStatNotAllowed)
		} else {
			s := compileObject(raw, viewShape{fields: statShape}, path+".stat", ps)
			c.stat = &s
		}
	}
	return c, len(*ps) == before
}

// compileTemplates checks an object of name → template ("query",
// "headers"); denied, if not nil, refuses names.
func compileTemplates(raw json.RawMessage, sc scope, path string, denied func(string) bool, ps *problems) []namedTemplate {
	if raw == nil {
		return nil
	}
	var obj map[string]string
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		ps.add(path, CodeInvalidFormat)
		return nil
	}
	out := make([]namedTemplate, 0, len(obj))
	for _, name := range slices.Sorted(maps.Keys(obj)) {
		p := child(path, name)
		switch {
		case name == "":
			ps.add(path, CodeInvalidFormat)
			continue
		case denied != nil && !validHeaderName(name):
			ps.add(p, CodeInvalidFormat)
			continue
		case denied != nil && denied(name):
			ps.add(p, CodeDeniedHeader)
			continue
		}
		if t, ok := parseTemplate(obj[name], sc, p, ps); ok {
			out = append(out, namedTemplate{name, t})
		}
	}
	return out
}

// problems collects Problems.
type problems []Problem

func (ps *problems) add(path, code string) { *ps = append(*ps, Problem{Path: path, Code: code}) }

// object decodes a JSON object; null and other types are not objects.
func object(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// pathKey is a key that may appear in a problem path as is.
var pathKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// child is path.key, or path when the key is not a plain name, so paths
// stay bounded and printable.
func child(path, key string) string {
	if !pathKey.MatchString(key) {
		return path
	}
	return path + "." + key
}

// CardTarget is where a card's request goes and which of its fields travel
// with it, for the install preview (M8c security review): a fixed host, or
// the address the user types in the card's url field or in its connection's
// url field (M8f).
type CardTarget struct {
	Host     string // the fixed host (with its port, if any), lower case
	Scheme   string // the fixed host's scheme, "http" or "https"
	URLField string // or the key of the card's url field the request starts with
	// Connection: or the request starts with the connection's url field.
	Connection bool
	Fields     []string // other card fields sent in the path, query or headers, in manifest order
	// ConnectionFields are the connection's fields sent, its url field
	// aside, in manifest order.
	ConnectionFields []string
}

// Targets maps each card type of a declarative package to its target; an
// empty map for other runtimes. pkg has been checked by Parse.
func Targets(pkg Package) map[string]CardTarget {
	out := map[string]CardTarget{}
	if pkg.Runtime != RuntimeDeclarative {
		return out
	}
	d, _ := compile(pkg.Permissions, pkg.Fetch, pkg.Manifest, func(string) bool { return false })
	for _, spec := range pkg.Manifest.Cards {
		c, ok := d.cards[spec.Type]
		if !ok {
			continue
		}
		var t CardTarget
		sent, sentConn := map[string]bool{}, map[string]bool{}
		mark := func(tm template) {
			for _, p := range tm.parts {
				switch {
				case p.key == "":
				case p.conn:
					sentConn[p.key] = true
				default:
					sent[p.key] = true
				}
			}
		}
		switch {
		case c.url.urlStart && c.url.parts[0].conn:
			t.Connection = true
		case c.url.urlStart:
			t.URLField = c.url.parts[0].key
		default:
			t.Host, t.Scheme = c.url.host, c.url.scheme
		}
		mark(c.url)
		for _, n := range append(slices.Clone(c.query), c.headers...) {
			mark(n.t)
		}
		t.Fields = []string{}
		for _, f := range spec.Fields {
			if sent[f.Key] && f.Key != t.URLField {
				t.Fields = append(t.Fields, f.Key)
			}
		}
		t.ConnectionFields = []string{}
		if cs := pkg.Manifest.Connection; cs != nil {
			for _, f := range cs.Fields {
				if sentConn[f.Key] && (!t.Connection || f.Key != c.url.parts[0].key) {
					t.ConnectionFields = append(t.ConnectionFields, f.Key)
				}
			}
		}
		out[spec.Type] = t
	}
	return out
}
