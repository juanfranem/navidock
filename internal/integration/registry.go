package integration

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TTL limits (ADR 0016, ADR 0032): built-in cards may go down to
// MinBuiltinTTL (only LAN services without quotas do), plugin cards to MinTTL.
const (
	MinBuiltinTTL = 10 * time.Second
	MinTTL        = 5 * time.Minute
	MaxTTL        = 24 * time.Hour
)

var (
	manifestIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	cardNamePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	fieldKeyPattern   = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,31}$`)
	views             = []string{"list", "forecast", "progress", "status", "counts", "entities", "image", "gauge", "chart", "posters"}
	locales           = []string{"en", "es"}
)

// Registry holds the integrations this binary offers, checked at start-up.
// A nil *Registry is empty.
type Registry struct {
	byType    map[string]entry
	byID      map[string]Integration
	manifests []Manifest
	// sources is what secrets of each integration are bound to besides its
	// id (SecretSource); an id missing here binds no secret.
	sources map[string]string
}

type entry struct {
	spec    CardSpec
	impl    Integration
	version string
	// builtin is set for integrations compiled in; only they may act
	// (ADR 0043 Decision 2) or serve images (ADR 0047).
	builtin bool
}

// NewRegistry checks every manifest and fails on the first problem; a bad
// built-in manifest is a programming error a unit test catches.
func NewRegistry(list ...Integration) (*Registry, error) {
	return NewRegistryWithPlugins(list, nil)
}

// NewRegistryWithPlugins is NewRegistry for the built-ins plus installed
// plugins, whose manifests need labels in "en" only (ADR 0021): the UI
// falls back to "en". Ids are unique across both lists.
func NewRegistryWithPlugins(builtins, plugins []Integration) (*Registry, error) {
	r := &Registry{byType: map[string]entry{}, byID: map[string]Integration{}, sources: map[string]string{}}
	ids := map[string]bool{}
	for i, impl := range slices.Concat(builtins, plugins) {
		m := impl.Manifest()
		o := CheckOptions{RequireLocales: locales, Views: views}
		minTTL := MinBuiltinTTL
		if i >= len(builtins) {
			o.RequireLocales = locales[:1]
			minTTL = MinTTL
		}
		if is := checkManifest(m, o); len(is) > 0 {
			return nil, fmt.Errorf("integration %q: %s", m.ID, is[0].msg)
		}
		if ids[m.ID] {
			return nil, fmt.Errorf("integration %q: duplicate id", m.ID)
		}
		ids[m.ID] = true
		cards := slices.Clone(m.Cards)
		builtin := i < len(builtins)
		for i, c := range cards {
			if _, dup := r.byType[c.Type]; dup {
				return nil, fmt.Errorf("integration %q: duplicate card type %q", m.ID, c.Type)
			}
			c.TTL = min(max(c.TTL, minTTL), MaxTTL)
			cards[i] = c
			r.byType[c.Type] = entry{spec: c, impl: impl, version: m.Version, builtin: builtin}
		}
		m.Cards = cards
		optIn := false
		if a, ok := impl.(Actor); ok && builtin {
			optIn = a.ActionPolicy() == ActOptIn
		}
		if optIn && m.Connection == nil {
			return nil, fmt.Errorf("integration %q: an ActOptIn actor needs a connection for its switch", m.ID)
		}
		if m.Connection != nil {
			conn := *m.Connection
			_, conn.Testable = impl.(ConnectionTester)
			conn.ActionSwitch = optIn // host-set, never declared
			m.Connection = &conn
		}
		r.byID[m.ID] = impl
		if src, ok := secretSource(impl, builtin); ok {
			r.sources[m.ID] = src
		}
		r.manifests = append(r.manifests, m)
	}
	if err := checkNamedConnections(r.manifests, builtins); err != nil {
		return nil, err
	}
	slices.SortFunc(r.manifests, func(a, b Manifest) int { return strings.Compare(a.ID, b.ID) })
	return r, nil
}

// checkNamedConnections checks, across manifests, the connection fields that
// name an integration (ADR 0060): the integration must be a built-in of this
// registry that declares a connection, and only a built-in may use the
// attribute at all, so plugin code never drives a request that carries another
// integration's key. manifests are in the order builtins then plugins.
func checkNamedConnections(manifests []Manifest, builtins []Integration) error {
	withConn := map[string]bool{}
	for _, b := range builtins {
		if m := b.Manifest(); m.Connection != nil {
			withConn[m.ID] = true
		}
	}
	for i, m := range manifests {
		for _, c := range m.Cards {
			for _, f := range c.Fields {
				switch {
				case f.Integration == "":
				case i >= len(builtins):
					return fmt.Errorf("integration %q: card %q field %q: only built-in integrations may name an integration", m.ID, c.Type, f.Key)
				case !withConn[f.Integration]:
					return fmt.Errorf("integration %q: card %q field %q: %q is not a built-in integration with a connection", m.ID, c.Type, f.Key, f.Integration)
				}
			}
		}
	}
	return nil
}

// secretSource is what a secret of impl is bound to besides its id: "" for
// a built-in; for a plugin, "plugin:" and its lower-case source (owner and
// repository names are case-insensitive); none for a plugin that reports no
// source.
func secretSource(impl Integration, builtin bool) (string, bool) {
	if builtin {
		return "", true
	}
	s, ok := impl.(Sourced)
	if !ok || s.Source() == "" {
		return "", false
	}
	return PluginSecretSource(s.Source()), true
}

// PluginSecretSource is the SecretSource of a plugin installed from source
// (github.com/<owner>/<repo>): owner and repository names are
// case-insensitive.
func PluginSecretSource(source string) string {
	return "plugin:" + strings.ToLower(source)
}

// SecretSource returns what a secret saved for integration id is bound to
// besides the id and the origin (ADR 0023, #75): "" for a built-in, a value
// naming the plugin's source repository for a plugin, so a plugin later
// installed under the same id from another repository does not get it. ok
// is false for an unknown id and for a plugin that reports no source: no
// secret is sent or saved for it.
func (r *Registry) SecretSource(id string) (string, bool) {
	if r == nil {
		return "", false
	}
	s, ok := r.sources[id]
	return s, ok
}

// Lookup returns the card spec and integration of a card type.
func (r *Registry) Lookup(cardType string) (CardSpec, Integration, bool) {
	if r == nil {
		return CardSpec{}, nil, false
	}
	e, ok := r.byType[cardType]
	return e.spec, e.impl, ok
}

// Actor returns the actor of a card type: only a built-in integration
// implementing Actor acts; a plugin satisfying the interface is ignored
// (ADR 0043 Decision 2).
func (r *Registry) Actor(cardType string) (Actor, bool) {
	if r == nil {
		return nil, false
	}
	e, ok := r.byType[cardType]
	if !ok || !e.builtin {
		return nil, false
	}
	a, ok := e.impl.(Actor)
	return a, ok
}

// Integration returns the manifest (as served) and implementation of an
// integration id.
func (r *Registry) Integration(id string) (Manifest, Integration, bool) {
	if r == nil || r.byID[id] == nil {
		return Manifest{}, nil, false
	}
	i, _ := slices.BinarySearchFunc(r.manifests, id, func(m Manifest, id string) int { return strings.Compare(m.ID, id) })
	return r.manifests[i], r.byID[id], true
}

// Version returns the version of the integration offering cardType.
func (r *Registry) Version(cardType string) string {
	if r == nil {
		return ""
	}
	return r.byType[cardType].version
}

// Manifests returns every manifest, sorted by id, never nil.
func (r *Registry) Manifests() []Manifest {
	if r == nil {
		return []Manifest{}
	}
	return slices.Clone(r.manifests)
}
