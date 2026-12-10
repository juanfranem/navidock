package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
)

// Limits from ADR 0004.
const (
	MaxBoards   = 50
	MaxSections = 50
	MaxCards    = 200
	// MaxCustomCSS is the size limit of settings.customCss in bytes (ADR 0011).
	MaxCustomCSS = 64 << 10
	// MaxExternalOptions is the size limit of an external plugin card's
	// canonical options in bytes (ADR 0021).
	MaxExternalOptions = 8 << 10
	// MaxExternalDepth is how deep those options may nest, counting objects
	// and arrays (the options object is level 1).
	MaxExternalDepth = 16
	// MaxConnections caps the connections of a document (ADR 0023).
	MaxConnections = 50
)

var (
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Problem is one validation failure: where (JSON path) and what (stable code).
type Problem struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func (p Problem) String() string { return p.Path + ": " + p.Code }

// ValidationError carries every problem found in a document.
type ValidationError struct{ Problems []Problem }

func (e *ValidationError) Error() string {
	msg := "invalid config: " + e.Problems[0].String()
	if n := len(e.Problems) - 1; n > 0 {
		msg += fmt.Sprintf(" (and %d more)", n)
	}
	return msg
}

// cardType validates a card type's options and re-encodes them. Only the
// re-encoded (validated) values are ever stored: encoding/json matches keys
// case-insensitively, so raw bytes could hide e.g. "url" behind "URL".
// Integration card types come from an *integration.Registry instead.
type cardType struct {
	validate  func(options json.RawMessage, path string) []Problem
	canonical func(options json.RawMessage) (json.RawMessage, error)
	// options is the struct the options decode into (its JSON keys are listed
	// by HostCardTypes); variants are the card variants allowed.
	options  any
	variants []string
}

// cardTypes are the host card types (ADR 0058): no integration behind them.
var cardTypes = map[string]cardType{
	"link":  {validate: validateLink, canonical: canonicalLink, options: LinkOptions{}, variants: []string{"compact", "tile"}},
	"clock": {validate: validateClock, canonical: canonicalClock, options: ClockOptions{}, variants: []string{"compact"}},
	"note":  {validate: validateNote, canonical: canonicalNote, options: NoteOptions{}, variants: []string{"compact"}},

	"bookmarks": {validate: validateBookmarks, canonical: canonicalBookmarks, options: BookmarksOptions{}, variants: []string{"compact"}},
	"countdown": {validate: validateCountdown, canonical: canonicalCountdown, options: CountdownOptions{}, variants: []string{"compact"}},
	"embed":     {validate: validateEmbed, canonical: canonicalEmbed, options: EmbedOptions{}, variants: []string{"compact"}},
	"search":    {validate: validateSearch, canonical: canonicalSearch, options: SearchOptions{}, variants: []string{"compact"}},
}

// Validate returns every rule the document breaks (ADR 0004); nil means
// valid. No integration is built in; see ValidateWith.
func Validate(doc Document) []Problem { return ValidateWith(doc, nil) }

// ValidateWith is Validate with reg (which may be nil) as the built-in
// integrations: their card types are checked strictly, cards of any other
// "<id>.<name>" type are external plugin cards (ADR 0021).
func ValidateWith(doc Document, reg *integration.Registry) []Problem {
	return validate(doc, integrationTypes{reg: reg, builtin: builtinIDs(reg)})
}

// integrationTypes is what validation knows about integration card types:
// the registry in use and which integration ids are built in.
type integrationTypes struct {
	reg     *integration.Registry
	builtin map[string]bool
}

// builtinIDs returns the integration ids of reg.
func builtinIDs(reg *integration.Registry) map[string]bool {
	ids := map[string]bool{}
	for _, m := range reg.Manifests() {
		ids[m.ID] = true
	}
	return ids
}

// external reports whether cardType is a card of an external plugin,
// installed or not: "<id>.<name>" whose id is not built in.
func (it integrationTypes) external(cardType string) bool {
	id, _, ok := integration.SplitType(cardType)
	return ok && !it.builtin[id]
}

func validate(doc Document, types integrationTypes) []Problem {
	v := validator{ids: map[string]bool{}}
	if doc.Version != CurrentVersion {
		v.add("version", CodeUnsupportedVersion)
	}
	v.connections(doc.Connections, types)
	v.theme("settings.theme.", doc.Settings.Theme)
	if len(doc.Settings.CustomCSS) > MaxCustomCSS {
		v.add("settings.customCss", CodeTooLong)
	}
	if len(doc.Boards) > MaxBoards {
		v.add("boards", CodeTooMany)
	}
	slugs := map[string]bool{}
	for i, b := range doc.Boards {
		bp := fmt.Sprintf("boards[%d]", i)
		v.id(bp, b.ID)
		switch {
		case len(b.Slug) > 40 || !slugPattern.MatchString(b.Slug):
			v.add(bp+".slug", CodeInvalidFormat)
		case slugs[b.Slug]:
			v.add(bp+".slug", CodeDuplicate)
		}
		slugs[b.Slug] = true
		v.text(bp+".title", b.Title, true, 100)
		if len(b.Sections) > MaxSections {
			v.add(bp+".sections", CodeTooMany)
		}
		for j, s := range b.Sections {
			sp := fmt.Sprintf("%s.sections[%d]", bp, j)
			v.id(sp, s.ID)
			v.text(sp+".title", s.Title, false, 100)
			v.rangeInt(sp+".span", s.Span)
			v.oneOf(sp+".layout", s.Layout, "grid", "list")
			v.oneOf(sp+".icon", s.Icon, sectionIcons...)
			if len(s.Cards) > MaxCards {
				v.add(sp+".cards", CodeTooMany)
			}
			for k, c := range s.Cards {
				cp := fmt.Sprintf("%s.cards[%d]", sp, k)
				v.id(cp, c.ID)
				v.rangeInt(cp+".w", c.W)
				v.rangeInt(cp+".h", c.H)
				v.card(cp, c, types)
			}
		}
	}
	return v.problems
}

// card checks a card's variant and options by its type.
func (v *validator) card(cp string, c Card, types integrationTypes) {
	if ct, ok := cardTypes[c.Type]; ok {
		v.oneOf(cp+".variant", c.Variant, ct.variants...)
		v.problems = append(v.problems, ct.validate(c.Options, cp+".options")...)
		return
	}
	if types.external(c.Type) {
		// Inert data until its plugin is installed: no option-level checks,
		// whether or not it is installed (ADR 0021).
		v.oneOf(cp+".variant", c.Variant, "compact", "stat")
		switch opts, err := canonicalExternal(c.Options); {
		case err != nil:
			v.add(cp+".options", CodeInvalidFormat)
		case len(opts) > MaxExternalOptions:
			v.add(cp+".options", CodeTooLong)
		}
		return
	}
	spec, impl, ok := types.reg.Lookup(c.Type)
	if !ok {
		v.oneOf(cp+".variant", c.Variant, "compact", "tile")
		v.add(cp+".type", CodeUnknownType)
		return
	}
	if spec.Stat {
		v.oneOf(cp+".variant", c.Variant, "compact", "stat")
	} else {
		v.oneOf(cp+".variant", c.Variant, "compact")
	}
	problems := integration.CheckCardOptions(spec, impl, c.Options, cp+".options")
	for _, p := range problems {
		v.add(p.Path, p.Code)
	}
	if len(problems) == 0 {
		v.connectionRefs(cp+".options", spec, c.Options)
	}
}

type validator struct {
	ids map[string]bool
	// conns maps connection ids to their integration id (first of each id).
	conns    map[string]string
	problems []Problem
}

func (v *validator) add(path, code string) { v.problems = append(v.problems, Problem{path, code}) }

// id checks the format and document-wide uniqueness of an id.
func (v *validator) id(parent, id string) {
	switch {
	case !idPattern.MatchString(id):
		v.add(parent+".id", CodeInvalidFormat)
	case v.ids[id]:
		v.add(parent+".id", CodeDuplicate)
	}
	v.ids[id] = true
}

func (v *validator) text(path, s string, required bool, maxRunes int) {
	switch {
	case required && strings.TrimSpace(s) == "":
		v.add(path, CodeRequired)
	case utf8.RuneCountInString(s) > maxRunes:
		v.add(path, CodeTooLong)
	}
}

// rangeInt checks the 1–4 grid unit range used by span, w and h.
func (v *validator) rangeInt(path string, n int) {
	if n < 1 || n > 4 {
		v.add(path, CodeOutOfRange)
	}
}

// LinkOptions are the options of a "link" card.
type LinkOptions struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	Icon   string `json:"icon,omitempty"`
	NewTab bool   `json:"newTab,omitempty"`
	// Status asks the server to check whether URL is reachable (M1d).
	Status bool `json:"status,omitempty"`
	// InsecureTLS skips certificate verification for that check
	// (self-signed homelab certificates, ADR 0007).
	InsecureTLS bool `json:"insecureTls,omitempty"`
}

// Link returns the card's link options; ok is false for other card types or
// options that do not decode.
func (c Card) Link() (o LinkOptions, ok bool) {
	if c.Type != "link" || json.Unmarshal(c.Options, &o) != nil {
		return LinkOptions{}, false
	}
	return o, true
}

func canonicalLink(raw json.RawMessage) (json.RawMessage, error) {
	var o LinkOptions
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	return json.Marshal(o)
}

func validateLink(raw json.RawMessage, path string) []Problem {
	var o LinkOptions
	if len(raw) > 0 && string(raw) != "null" {
		if err := DecodeStrict(raw, &o); err != nil {
			var de *DecodeError
			if errors.As(err, &de) && de.Code == CodeUnknownField {
				return []Problem{{path, CodeUnknownField}}
			}
			return []Problem{{path, CodeInvalidFormat}}
		}
	}
	v := validator{}
	v.text(path+".label", o.Label, true, 100)
	v.linkURL(path+".url", o.URL)
	v.linkIcon(path+".icon", o.Icon)
	return v.problems
}

// linkURL checks the destination of a link (the link and bookmarks cards).
func (v *validator) linkURL(path, url string) {
	switch {
	case url == "":
		v.add(path, CodeRequired)
	case len(url) > 2048:
		v.add(path, CodeTooLong)
	case !isWebURL(url):
		v.add(path, CodeInvalidURL)
	}
}

// linkIcon checks the icon of a link. An icon is an image URL if it starts
// with http(s):// (any case), otherwise short text such as an emoji, never a
// URL with another scheme.
func (v *validator) linkIcon(path, icon string) {
	switch {
	case IsImageURL(icon):
		switch {
		case len(icon) > 2048:
			v.add(path, CodeTooLong)
		case !isWebURL(icon):
			v.add(path, CodeInvalidURL)
		}
	case hasScheme(icon):
		v.add(path, CodeInvalidURL)
	case len(icon) > 32:
		v.add(path, CodeTooLong)
	}
}

// IsImageURL reports whether a link icon is an image URL rather than text.
func IsImageURL(icon string) bool {
	lower := strings.ToLower(icon)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func hasScheme(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != ""
}

// isWebURL is the one URL rule shared with integration options.
func isWebURL(s string) bool { return integration.IsWebURL(s) }

// canonicalExternal re-encodes the options of an external plugin card: a
// JSON object at most MaxExternalDepth levels deep, compact, keys sorted,
// numbers as written.
func canonicalExternal(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("options are not an object")
	}
	// Bounded before decoding: every level costs a line and its indentation
	// in the stored file, so 8 KiB of deep nesting would grow to megabytes.
	if jsonDepth(trimmed) > MaxExternalDepth {
		return nil, fmt.Errorf("options nested more than %d levels", MaxExternalDepth)
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("unexpected data after the options")
	}
	return json.Marshal(v)
}

// oneOf checks an optional enum: empty (the default) or one of allowed.
func (v *validator) oneOf(path, s string, allowed ...string) {
	if s != "" && !slices.Contains(allowed, s) {
		v.add(path, CodeInvalidFormat)
	}
}

// jsonDepth returns the deepest nesting of objects and arrays in data,
// ignoring brackets inside strings. data need not be valid JSON.
func jsonDepth(data []byte) int {
	depth, deepest := 0, 0
	inString, escaped := false, false
	for _, b := range data {
		switch {
		case inString:
			switch {
			case escaped:
				escaped = false
			case b == '\\':
				escaped = true
			case b == '"':
				inString = false
			}
		case b == '"':
			inString = true
		case b == '{' || b == '[':
			depth++
			deepest = max(deepest, depth)
		case b == '}' || b == ']':
			depth--
		}
	}
	return deepest
}
