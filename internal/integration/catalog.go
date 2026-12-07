package integration

import (
	"maps"
	"strings"
	"sync"
	"sync/atomic"
)

// Catalog is the registry in use, which can be replaced at run time when
// plugins are installed or removed (ADR 0021). Registry stays immutable: a
// change builds a new one and swaps it in. A nil *Catalog is empty.
type Catalog struct {
	mu    sync.Mutex // serialises writers
	state atomic.Pointer[catalogState]
}

type catalogState struct {
	reg *Registry
	// broken maps the ids of plugins that failed to load to a stable code.
	broken map[string]string
	gen    uint64
}

// NewCatalog returns a catalog serving reg (which may be nil: empty).
func NewCatalog(reg *Registry) *Catalog {
	c := &Catalog{}
	c.state.Store(&catalogState{reg: reg})
	return c
}

func (c *Catalog) load() *catalogState {
	if c == nil {
		return &catalogState{}
	}
	return c.state.Load()
}

// Current returns the registry in use; nil is an empty registry.
func (c *Catalog) Current() *Registry { return c.load().reg }

// Snapshot returns the registry in use and its generation, read together.
func (c *Catalog) Snapshot() (*Registry, uint64) {
	st := c.load()
	return st.reg, st.gen
}

// Generation counts the swaps, so readers can tell the catalog changed.
func (c *Catalog) Generation() uint64 { return c.load().gen }

// Broken returns the code of a plugin id that failed to load.
func (c *Catalog) Broken(id string) (string, bool) {
	code, ok := c.load().broken[id]
	return code, ok
}

// Swap replaces the registry; no plugin is reported broken afterwards.
func (c *Catalog) Swap(reg *Registry) { c.SwapBroken(reg, nil) }

// SwapBroken replaces the registry and the plugins that failed to load
// (id → code).
func (c *Catalog) SwapBroken(reg *Registry, broken map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Store(&catalogState{reg: reg, broken: maps.Clone(broken), gen: c.state.Load().gen + 1})
}

// SplitType returns the integration id and card name of a card type of the
// form "<id>.<name>" (ADR 0014 patterns).
func SplitType(cardType string) (id, name string, ok bool) {
	id, name, ok = strings.Cut(cardType, ".")
	if !ok || !manifestIDPattern.MatchString(id) || !cardNamePattern.MatchString(name) {
		return "", "", false
	}
	return id, name, true
}
