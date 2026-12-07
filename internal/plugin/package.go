// Package plugin parses and checks external plugin packages
// (navidock-plugin.json, ADR 0021): their GitHub source, their version and
// the manifest inside. It never fetches or runs anything.
package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
)

// Package format limits (ADR 0021 Decision 2).
const (
	MaxSize = 256 << 10 // bytes of navidock-plugin.json
	Format  = 1
	maxName = 60  // characters of the plugin name, in every locale
	maxText = 500 // characters of any other i18n text (the description too)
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
	Permissions    json.RawMessage // as written; nil when absent
	// Manifest has each card's TTL clamped like the registry does.
	Manifest integration.Manifest
	// Fetch maps each card type to its raw "fetch" block (nil when absent).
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
	if len(env.Manifest) == 0 || string(env.Manifest) == "null" {
		return Package{}, fail("manifest", CodeRequired)
	}
	var m integration.Manifest
	if err := json.Unmarshal(env.Manifest, &m); err != nil {
		return Package{}, fail(typeErrorPath("manifest", err), CodeInvalidJSON)
	}
	if m.Contract != integration.ContractVersion {
		// Another contract may mean another manifest shape: check nothing else.
		return Package{}, fail("manifest.contract", CodeUnsupportedContract)
	}

	var ps []Problem
	add := func(path, code string) { ps = append(ps, Problem{Path: path, Code: code}) }
	keys := make([]string, 0, len(top))
	for k := range top {
		if !slices.Contains(topLevelKeys, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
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
		Views:          integration.Views(),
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
	fetch, err := fetchBlocks(env.Manifest)
	if err != nil {
		return Package{}, fail(typeErrorPath("manifest", err), CodeInvalidJSON)
	}
	if ps := rt.Check(env.Permissions, fetch, m); len(ps) > 0 {
		return Package{}, &Error{Problems: ps}
	}
	for i, c := range m.Cards {
		m.Cards[i].TTL = min(max(c.TTL, integration.MinTTL), integration.MaxTTL)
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

// fetchBlocks maps each card type to its raw "fetch" block (nil if absent).
func fetchBlocks(manifest json.RawMessage) (map[string]json.RawMessage, error) {
	var raw struct {
		Cards []struct {
			Type  string          `json:"type"`
			Fetch json.RawMessage `json:"fetch"`
		} `json:"cards"`
	}
	if err := json.Unmarshal(manifest, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(raw.Cards))
	for _, c := range raw.Cards {
		out[c.Type] = c.Fetch
	}
	return out, nil
}

// checkTexts limits every i18n text to maxText characters, and the plugin
// name to maxName, in every locale.
func checkTexts(i18n map[string]map[string]string, nameKey string) []Problem {
	var ps []Problem
	for _, loc := range slices.Sorted(maps.Keys(i18n)) {
		texts := i18n[loc]
		for _, key := range slices.Sorted(maps.Keys(texts)) {
			limit := maxText
			if key == nameKey {
				limit = maxName
			}
			if utf8.RuneCountInString(texts[key]) > limit {
				ps = append(ps, Problem{Path: "manifest.i18n." + loc + "." + key, Code: CodeTooLong})
			}
		}
	}
	return ps
}

// typeErrorPath is the JSON path of a type mismatch, or base.
func typeErrorPath(base string, err error) string {
	var te *json.UnmarshalTypeError
	if !errors.As(err, &te) || te.Field == "" {
		return base
	}
	if base == "" {
		return te.Field
	}
	return base + "." + te.Field
}
