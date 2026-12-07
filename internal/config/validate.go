package config

import (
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
}

var cardTypes = map[string]cardType{
	"link": {validate: validateLink, canonical: canonicalLink},
}

// Validate returns every rule the document breaks (ADR 0004); nil means
// valid. Only built-in card types are known; see ValidateWith.
func Validate(doc Document) []Problem { return ValidateWith(doc, nil) }

// ValidateWith is Validate that also knows the integration card types of reg
// (which may be nil).
func ValidateWith(doc Document, reg *integration.Registry) []Problem {
	v := validator{ids: map[string]bool{}}
	if doc.Version != CurrentVersion {
		v.add("version", CodeUnsupportedVersion)
	}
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
			if len(s.Cards) > MaxCards {
				v.add(sp+".cards", CodeTooMany)
			}
			for k, c := range s.Cards {
				cp := fmt.Sprintf("%s.cards[%d]", sp, k)
				v.id(cp, c.ID)
				v.rangeInt(cp+".w", c.W)
				v.rangeInt(cp+".h", c.H)
				v.card(cp, c, reg)
			}
		}
	}
	return v.problems
}

// card checks a card's variant and options by its type.
func (v *validator) card(cp string, c Card, reg *integration.Registry) {
	if ct, ok := cardTypes[c.Type]; ok {
		v.oneOf(cp+".variant", c.Variant, "compact", "tile")
		v.problems = append(v.problems, ct.validate(c.Options, cp+".options")...)
		return
	}
	spec, impl, ok := reg.Lookup(c.Type)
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
	problems := integration.ValidateOptions(spec.Fields, c.Options, cp+".options")
	if ov, ok := impl.(integration.OptionsValidator); ok && len(problems) == 0 {
		problems = ov.ValidateOptions(c.Type, c.Options, cp+".options")
	}
	for _, p := range problems {
		v.add(p.Path, p.Code)
	}
}

type validator struct {
	ids      map[string]bool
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
	switch {
	case o.URL == "":
		v.add(path+".url", CodeRequired)
	case len(o.URL) > 2048:
		v.add(path+".url", CodeTooLong)
	case !isWebURL(o.URL):
		v.add(path+".url", CodeInvalidURL)
	}
	// An icon is an image URL if it starts with http(s):// (any case),
	// otherwise short text such as an emoji, never a URL with another scheme.
	switch {
	case IsImageURL(o.Icon):
		switch {
		case len(o.Icon) > 2048:
			v.add(path+".icon", CodeTooLong)
		case !isWebURL(o.Icon):
			v.add(path+".icon", CodeInvalidURL)
		}
	case hasScheme(o.Icon):
		v.add(path+".icon", CodeInvalidURL)
	case len(o.Icon) > 32:
		v.add(path+".icon", CodeTooLong)
	}
	return v.problems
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

// isWebURL accepts only absolute http/https URLs with a host, which rules out
// javascript:, data: and relative links.
func isWebURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

// oneOf checks an optional enum: empty (the default) or one of allowed.
func (v *validator) oneOf(path, s string, allowed ...string) {
	if s != "" && !slices.Contains(allowed, s) {
		v.add(path, CodeInvalidFormat)
	}
}
