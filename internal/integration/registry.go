package integration

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TTL limits (ADR 0016).
const (
	MinTTL = 5 * time.Minute
	MaxTTL = 24 * time.Hour
)

var (
	manifestIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	cardNamePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	fieldKeyPattern   = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,31}$`)
	views             = []string{"list", "forecast"}
	locales           = []string{"en", "es"}
)

// Registry holds the integrations this binary offers, checked at start-up.
// A nil *Registry is empty.
type Registry struct {
	byType    map[string]entry
	manifests []Manifest
}

type entry struct {
	spec CardSpec
	impl Integration
}

// NewRegistry checks every manifest and fails on the first problem; a bad
// built-in manifest is a programming error a unit test catches.
func NewRegistry(list ...Integration) (*Registry, error) {
	r := &Registry{byType: map[string]entry{}}
	ids := map[string]bool{}
	for _, impl := range list {
		m := impl.Manifest()
		if err := checkManifest(m); err != nil {
			return nil, err
		}
		if ids[m.ID] {
			return nil, fmt.Errorf("integration %q: duplicate id", m.ID)
		}
		ids[m.ID] = true
		cards := slices.Clone(m.Cards)
		for i, c := range cards {
			if _, dup := r.byType[c.Type]; dup {
				return nil, fmt.Errorf("integration %q: duplicate card type %q", m.ID, c.Type)
			}
			c.TTL = min(max(c.TTL, MinTTL), MaxTTL)
			cards[i] = c
			r.byType[c.Type] = entry{spec: c, impl: impl}
		}
		m.Cards = cards
		r.manifests = append(r.manifests, m)
	}
	slices.SortFunc(r.manifests, func(a, b Manifest) int { return strings.Compare(a.ID, b.ID) })
	return r, nil
}

// Lookup returns the card spec and integration of a card type.
func (r *Registry) Lookup(cardType string) (CardSpec, Integration, bool) {
	if r == nil {
		return CardSpec{}, nil, false
	}
	e, ok := r.byType[cardType]
	return e.spec, e.impl, ok
}

// Manifests returns every manifest, sorted by id, never nil.
func (r *Registry) Manifests() []Manifest {
	if r == nil {
		return []Manifest{}
	}
	return slices.Clone(r.manifests)
}

func checkManifest(m Manifest) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("integration %q: %s", m.ID, fmt.Sprintf(format, args...))
	}
	if !manifestIDPattern.MatchString(m.ID) {
		return fail("id must match %s", manifestIDPattern)
	}
	if m.Contract != ContractVersion {
		return fail("contract %d, this host implements %d", m.Contract, ContractVersion)
	}
	label := func(key string) error {
		for _, loc := range locales {
			if _, ok := m.I18n[loc][key]; !ok {
				return fmt.Errorf("label %q missing in %q", key, loc)
			}
		}
		return nil
	}
	for _, c := range m.Cards {
		name, ok := strings.CutPrefix(c.Type, m.ID+".")
		if !ok || !cardNamePattern.MatchString(name) {
			return fail("card type %q must be %s.<name>", c.Type, m.ID)
		}
		if err := checkCard(c, label); err != nil {
			return fail("card %q: %v", c.Type, err)
		}
	}
	return nil
}

func checkCard(c CardSpec, label func(string) error) error {
	if !slices.Contains(views, c.View) {
		return fmt.Errorf("view %q is not one of %v", c.View, views)
	}
	if c.W < 1 || c.W > 4 || c.H < 1 || c.H > 4 {
		return errors.New("size must be 1–4 grid units")
	}
	if err := label(c.LabelKey); err != nil {
		return err
	}
	keys := map[string]bool{}
	for _, f := range c.Fields {
		if !fieldKeyPattern.MatchString(f.Key) {
			return fmt.Errorf("field key %q must match %s", f.Key, fieldKeyPattern)
		}
		if keys[f.Key] {
			return fmt.Errorf("duplicate field key %q", f.Key)
		}
		keys[f.Key] = true
		if err := checkDeclaration(f, label); err != nil {
			return fmt.Errorf("field %q: %w", f.Key, err)
		}
	}
	return nil
}

// checkDeclaration checks how a field is declared (checkField checks a value).
func checkDeclaration(f Field, label func(string) error) error {
	switch f.Type {
	case FieldText, FieldURL, FieldBoolean:
	case FieldNumber:
		if f.Min == nil || f.Max == nil || *f.Min > *f.Max {
			return errors.New("number needs min ≤ max")
		}
	case FieldSelect:
		if len(f.Choices) < 1 || len(f.Choices) > 50 {
			return errors.New("select needs 1–50 choices")
		}
		seen := map[string]bool{}
		for _, ch := range f.Choices {
			if ch.Value == "" || seen[ch.Value] {
				return fmt.Errorf("choices: empty or duplicate value %q", ch.Value)
			}
			seen[ch.Value] = true
			if err := label(ch.LabelKey); err != nil {
				return err
			}
		}
	case FieldList:
		if f.Items != FieldText && f.Items != FieldURL {
			return fmt.Errorf("list items %q must be text or url", f.Items)
		}
		if f.MaxItems < 1 || f.MaxItems > 50 {
			return errors.New("list maxItems must be 1–50")
		}
	default:
		return fmt.Errorf("unknown type %q", f.Type)
	}
	if f.MaxLength < 0 || f.MaxLength > maxURLLength {
		return errors.New("maxLength must be 1–2048")
	}
	if err := label(f.LabelKey); err != nil {
		return err
	}
	if f.HelpKey != "" {
		if err := label(f.HelpKey); err != nil {
			return err
		}
	}
	if len(f.Default) > 0 {
		lenient := f
		lenient.Required = false
		if _, ps := checkField(lenient, f.Default, "default"); len(ps) > 0 {
			return fmt.Errorf("default is not a valid value (%s)", ps[0].Code)
		}
	}
	return nil
}
