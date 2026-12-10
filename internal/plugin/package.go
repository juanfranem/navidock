// Package plugin parses and checks external plugin packages
// (navidock-plugin.json, ADR 0021): their GitHub source, their version and
// the manifest inside. It never fetches or runs anything.
package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
)

// Package format limits (ADR 0021 Decision 2).
const (
	MaxSize = 256 << 10 // bytes of navidock-plugin.json
	Format  = 1
	maxName = 60  // characters of the plugin name, in every locale
	maxText = 500 // characters of any other i18n text (the description too)

	// MinTTL is the shortest cache time a plugin card may ask for. Plugins
	// call third-party URLs, so they keep the 5 min floor; the 30 s floor of
	// ADR 0026 is for built-in cards only.
	MinTTL = 5 * time.Minute
)

// Problem codes of a package; manifest problems use integration's codes.
const (
	CodeTooLarge            = "too_large"
	CodeInvalidJSON         = "invalid_json"
	CodeUnsupportedFormat   = "unsupported_format"
	CodeUnknownField        = "unknown_field"
	CodeRequired            = "required"
	CodeInvalidFormat       = "invalid_format"
	CodeVersionMismatch     = "version_mismatch"
	CodeUnsupportedContract = integration.CodeUnsupportedContract
	CodeHostTooOld          = "host_too_old"
	CodeUnsupportedRuntime  = "unsupported_runtime"
	CodeIDTaken             = "id_taken"
	CodeTooLong             = "too_long"
	CodeInvalidText         = "invalid_text"
	CodeInvalidKey          = "invalid_key"
	// CodeUnsupportedFeature: the manifest uses something only built-ins
	// may use (a connection with a fixed origin, ADR 0021 Q6 = B; see
	// builtinsOnly).
	CodeUnsupportedFeature = "unsupported_feature"
)

// Locale and key names of a plugin's i18n.
var (
	localePattern  = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
	i18nKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// Problem is one thing wrong with a package: a JSON path and a stable code.
type Problem = integration.Problem

// Error lists every problem found; its first problem's code is the main one.
type Error struct {
	Problems []Problem
}

func fail(path, code string) *Error {
	return &Error{Problems: []Problem{{Path: path, Code: code}}}
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		parts[i] = p.Code
		if p.Path != "" {
			parts[i] = p.Path + ": " + p.Code
		}
	}
	return "plugin: " + strings.Join(parts, "; ")
}

// Code is the code of the first problem.
func (e *Error) Code() string {
	if len(e.Problems) == 0 {
		return ""
	}
	return e.Problems[0].Code
}

// Expect is what the caller knows about a package before parsing it.
type Expect struct {
	Source      string // the GitHub repository, any form ParseSource accepts
	Version     string // the release version or tag ("v" prefix allowed)
	HostVersion string // this NaviDock's version; not semver for a dev build
	BuiltinIDs  []string
	Runtimes    map[string]Runtime // by Runtime.Name
}

// Package is a parsed and fully checked navidock-plugin.json.
type Package struct {
	Source         string // canonical github.com/<owner>/<repo>
	Version        string // without a leading "v"
	SHA256         string // hex digest of the exact package bytes
	NameKey        string
	DescriptionKey string
	Runtime        string
	Permissions    json.RawMessage // as written; nil when absent or null
	// Manifest has each card's TTL clamped like the registry does.
	Manifest integration.Manifest
	// Fetch maps each card type to its raw "fetch" block (nil when absent or null).
	Fetch map[string]json.RawMessage
}

var topLevelKeys = []string{"format", "runtime", "minHost", "nameKey", "descriptionKey", "permissions", "manifest"}

// envelope is format 1 of navidock-plugin.json.
type envelope struct {
	Runtime        string          `json:"runtime"`
	MinHost        *string         `json:"minHost"`
	NameKey        string          `json:"nameKey"`
	DescriptionKey string          `json:"descriptionKey"`
	Permissions    json.RawMessage `json:"permissions"`
	Manifest       json.RawMessage `json:"manifest"`
}

// Parse checks a package's bytes against expect and returns it. Every
// failure is an *Error whose problems carry package paths
// ("manifest.cards[0].view") and stable codes.
func Parse(data []byte, expect Expect) (Package, error) {
	if len(data) > MaxSize {
		return Package{}, fail("", CodeTooLarge)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil {
		return Package{}, fail("", CodeInvalidJSON)
	}
	var format int
	if err := json.Unmarshal(top["format"], &format); err != nil || format != Format {
		return Package{}, fail("format", CodeUnsupportedFormat)
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return Package{}, fail(typeErrorPath("", err), CodeInvalidJSON)
	}
	env.Permissions = nilIfNull(env.Permissions)
	if nilIfNull(env.Manifest) == nil {
		return Package{}, fail("manifest", CodeRequired)
	}
	m, rawCards, perr := decodeManifest(env.Manifest)
	if perr != nil {
		return Package{}, perr
	}
	if m.Contract != integration.ContractVersion {
		// Another contract may mean another manifest shape: check nothing else.
		return Package{}, fail("manifest.contract", CodeUnsupportedContract)
	}
	var ps []Problem
	add := func(path, code string) { ps = append(ps, Problem{Path: path, Code: code}) }
	ps = append(ps, builtinsOnly(m)...)
	keys := make([]string, 0, len(top))
	for k := range top {
		if !slices.Contains(topLevelKeys, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		// Only plain names go into a path: it is printed (UI, -check-plugin).
		if !pathKey.MatchString(k) {
			k = ""
		}
		add(k, CodeUnknownField)
	}
	source, err := ParseSource(expect.Source)
	if err != nil {
		add("source", CodeInvalidSource)
	}
	if v, err := ParseVersion(expect.Version); err != nil || m.Version != v.String() {
		add("manifest.version", CodeVersionMismatch)
	}
	if env.MinHost != nil {
		minHost, err := ParseVersion(*env.MinHost)
		if err != nil {
			add("minHost", CodeInvalidFormat)
		} else if host, err := ParseVersion(expect.HostVersion); err == nil && Compare(minHost, host) > 0 {
			add("minHost", CodeHostTooOld)
		}
	}
	rt := expect.Runtimes[env.Runtime]
	if rt == nil {
		add("runtime", CodeUnsupportedRuntime)
	}
	for _, p := range integration.CheckManifest(m, integration.CheckOptions{
		RequireLocales: []string{"en"},
		Views:          pluginViews(),
	}) {
		add("manifest."+p.Path, p.Code)
	}
	if slices.Contains(expect.BuiltinIDs, m.ID) {
		add("manifest.id", CodeIDTaken)
	}
	for _, k := range []struct{ path, key string }{{"nameKey", env.NameKey}, {"descriptionKey", env.DescriptionKey}} {
		if _, ok := m.I18n["en"][k.key]; k.key == "" || !ok {
			add(k.path, integration.CodeMissingLabel)
		}
	}
	ps = append(ps, checkTexts(m.I18n, env.NameKey)...)
	if len(ps) > 0 {
		return Package{}, &Error{Problems: ps}
	}
	fetch := fetchBlocks(rawCards)
	if ps := rt.Check(env.Permissions, fetch, m); len(ps) > 0 {
		return Package{}, &Error{Problems: ps}
	}
	for i, c := range m.Cards {
		m.Cards[i].TTL = min(max(c.TTL, MinTTL), integration.MaxTTL)
	}
	sum := sha256.Sum256(data)
	return Package{
		Source:         source,
		Version:        m.Version,
		SHA256:         hex.EncodeToString(sum[:]),
		NameKey:        env.NameKey,
		DescriptionKey: env.DescriptionKey,
		Runtime:        env.Runtime,
		Permissions:    env.Permissions,
		Manifest:       m,
		Fetch:          fetch,
	}, nil
}

// builtinsOnly reports the manifest keys only built-in integrations may
// use (docs/plugins/reference.md, M9c AC6), checked on the decoded values so
// a key's letter case does not matter:
//   - connection.origin: a plugin-chosen fixed origin would send the user's
//     secret to a host the plugin picked (ADR 0021 Q6 option C, not B; ADR 0023);
//   - private: guests' access to private integrations (ADR 0033 Q7 = B) is
//     for built-ins reviewed with it;
//   - cards[i].private: one signed-in-only card type of a public integration
//     (ADR 0065), also for built-ins only;
//   - connection.testable: set by the registry, never declared;
//   - a field's import: the YouTube subscriptions import of a built-in;
//   - a field's search: the municipality search of a built-in (M13c);
//   - a field's integration: a card using another integration's connection
//     (ADR 0060 Decision 7);
//   - a card's remoteImages: pictures loaded from other sites by viewers'
//     browsers are for the built-in card types reviewed with them (ADR 0067);
//   - connection.secret in "basic", "session" or "subsonic", userField and session: the
//     host-side sign-in with a password (ADR 0062 Decision 7);
//   - connection.secret in "address": the whole address is the secret and the
//     host fetches it (ADR 0063 Decision 7).
func builtinsOnly(m integration.Manifest) []Problem {
	var ps []Problem
	add := func(path string) { ps = append(ps, Problem{Path: path, Code: CodeUnsupportedFeature}) }
	if m.Private {
		add("manifest.private")
	}
	if m.Category != "" {
		add("manifest.category")
	}
	if c := m.Connection; c != nil {
		if c.Origin != "" {
			add("manifest.connection.origin")
		}
		if c.Testable {
			add("manifest.connection.testable")
		}
		if c.ActionSwitch {
			add("manifest.connection.actionSwitch")
		}
		if sec := c.Secret; sec != nil {
			if sec.In == integration.SecretInBasic || sec.In == integration.SecretInSubsonic || sec.In == integration.SecretInWSLogin || sec.In == integration.SecretInSession || sec.In == integration.SecretInAddress {
				add("manifest.connection.secret.in")
			}
			if sec.UserField != "" {
				add("manifest.connection.secret.userField")
			}
			if sec.Session != nil {
				add("manifest.connection.secret.session")
			}
		}
		for j, f := range c.Fields {
			if f.Import != "" {
				add(fmt.Sprintf("manifest.connection.fields[%d].import", j))
			}
			if f.Search != "" {
				add(fmt.Sprintf("manifest.connection.fields[%d].search", j))
			}
		}
	}
	for i, c := range m.Cards {
		if c.RemoteImages {
			add(fmt.Sprintf("manifest.cards[%d].remoteImages", i))
		}
		if c.Private {
			add(fmt.Sprintf("manifest.cards[%d].private", i))
		}
		for j, f := range c.Fields {
			if f.Import != "" {
				add(fmt.Sprintf("manifest.cards[%d].fields[%d].import", i, j))
			}
			if f.Search != "" {
				add(fmt.Sprintf("manifest.cards[%d].fields[%d].search", i, j))
			}
			if f.Integration != "" {
				add(fmt.Sprintf("manifest.cards[%d].fields[%d].integration", i, j))
			}
		}
	}
	if c := m.Connection; c != nil {
		for j, f := range c.Fields {
			if f.Integration != "" {
				add(fmt.Sprintf("manifest.connection.fields[%d].integration", j))
			}
		}
	}
	return ps
}

// decodeManifest decodes the manifest card by card, so a type error inside a
// card (CardSpec has its own UnmarshalJSON) gets its full path.
func decodeManifest(raw json.RawMessage) (integration.Manifest, []json.RawMessage, *Error) {
	var shape struct {
		Cards []json.RawMessage `json:"cards"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return integration.Manifest{}, nil, fail(typeErrorPath("manifest", err), CodeInvalidJSON)
	}
	for i, c := range shape.Cards {
		var spec integration.CardSpec
		if err := json.Unmarshal(c, &spec); err != nil {
			return integration.Manifest{}, nil, fail(typeErrorPath(fmt.Sprintf("manifest.cards[%d]", i), err), CodeInvalidJSON)
		}
	}
	var m integration.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return integration.Manifest{}, nil, fail(typeErrorPath("manifest", err), CodeInvalidJSON)
	}
	return m, shape.Cards, nil
}

// fetchBlocks maps each card type to its raw "fetch" block (nil if absent).
// The cards were already decoded, so errors cannot happen here.
func fetchBlocks(cards []json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(cards))
	for _, raw := range cards {
		var c struct {
			Type  string          `json:"type"`
			Fetch json.RawMessage `json:"fetch"`
		}
		_ = json.Unmarshal(raw, &c)
		out[c.Type] = nilIfNull(c.Fetch)
	}
	return out
}

// nilIfNull treats a JSON null like an absent value.
func nilIfNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}

// checkTexts checks the plugin's i18n: locale and key names follow fixed
// patterns (so paths built from them stay bounded; a bad name is reported at
// its parent), texts carry no control or format characters (bidi overrides,
// zero-width) and are at most maxText characters, the name at most maxName.
func checkTexts(i18n map[string]map[string]string, nameKey string) []Problem {
	var ps []Problem
	for _, loc := range slices.Sorted(maps.Keys(i18n)) {
		if !localePattern.MatchString(loc) {
			ps = append(ps, Problem{Path: "manifest.i18n", Code: CodeInvalidKey})
			continue
		}
		texts := i18n[loc]
		for _, key := range slices.Sorted(maps.Keys(texts)) {
			if !i18nKeyPattern.MatchString(key) {
				ps = append(ps, Problem{Path: "manifest.i18n." + loc, Code: CodeInvalidKey})
				continue
			}
			path := "manifest.i18n." + loc + "." + key
			limit := maxText
			if key == nameKey {
				limit = maxName
			}
			switch text := texts[key]; {
			case strings.ContainsFunc(text, isHidden):
				ps = append(ps, Problem{Path: path, Code: CodeInvalidText})
			case utf8.RuneCountInString(text) > limit:
				ps = append(ps, Problem{Path: path, Code: CodeTooLong})
			}
		}
	}
	return ps
}

// isHidden reports control (Cc) and format (Cf) characters.
// isHidden reports control and format characters (bidi overrides,
// zero-width spaces), which could disguise a plugin's name. The zero-width
// joiner and non-joiner stay allowed: emoji sequences and scripts such as
// Persian need them.
func isHidden(r rune) bool {
	if r == '‌' || r == '‍' {
		return false
	}
	return unicode.In(r, unicode.Cc, unicode.Cf)
}

// typeErrorPath is the JSON path of a type mismatch below base, or base.
// encoding/json writes array indexes as segments ("fields.1.min"); they
// become "fields[1].min".
func typeErrorPath(base string, err error) string {
	var te *json.UnmarshalTypeError
	if !errors.As(err, &te) || te.Field == "" {
		return base
	}
	path := base
	for _, seg := range strings.Split(te.Field, ".") {
		switch {
		case allDigits(seg):
			path += "[" + seg + "]"
		case path == "":
			path = seg
		default:
			path += "." + seg
		}
	}
	return path
}
