// Package secrets keeps the secrets of integration connections (API keys,
// tokens) in <data>/secrets.json, apart from the config document: written
// atomically with mode 0600, never exported, served or logged (ADR 0019
// Q1 = A, ADR 0023). Each secret is bound to the integration, its source and
// the origin it was saved for, and carries a random revision that takes part in the
// value cache key instead of anything derived from the value.
package secrets

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/juanfranem/navidock/internal/atomicfile"
	"github.com/juanfranem/navidock/internal/integration"
)

// FileName is the store's file inside the data directory.
const FileName = "secrets.json"

const fileVersion = 1

// Info is what may be said about a stored secret: never its value.
type Info struct {
	Integration string
	Origin      string
	UpdatedAt   time.Time
}

type entry struct {
	Integration string `json:"integration"`
	// Source is integration.Secret.Source: absent for a built-in and for a
	// secret saved before #75, which no plugin then gets.
	Source string `json:"source,omitempty"`
	// In and Name are where the integration sent the secret when it was
	// saved (Placement): absent for a secret saved before, whose place is
	// unknown.
	In          string    `json:"in,omitempty"`
	Name        string    `json:"name,omitempty"`
	Origin      string    `json:"origin"`
	InsecureTLS bool      `json:"insecureTls,omitempty"`
	Value       string    `json:"value"`
	Rev         string    `json:"rev"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type file struct {
	Version int              `json:"version"`
	Secrets map[string]entry `json:"secrets"`
}

// Store holds the secrets by connection id. The zero value is not usable;
// use Open or NewMemory.
type Store struct {
	path    string // "" keeps secrets in memory only
	mu      sync.RWMutex
	entries map[string]entry
	gen     atomic.Uint64
	now     func() time.Time
}

// Open loads path; a missing file is an empty store. A file that cannot be
// read or parsed is an error naming it, so start-up stops instead of
// dropping secrets.
func Open(path string) (*Store, error) {
	s := &Store{path: path, entries: map[string]entry{}, now: time.Now}
	data, err := os.ReadFile(path) //nolint:gosec // path is the data directory's secrets file
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if f.Version != fileVersion {
		return nil, fmt.Errorf("parsing %s: unsupported version %d", path, f.Version)
	}
	for id, e := range f.Secrets {
		if e.Integration == "" || e.Origin == "" || e.Value == "" || e.Rev == "" {
			return nil, fmt.Errorf("parsing %s: secret %q is incomplete", path, id)
		}
		s.entries[id] = e
	}
	// A file restored from a backup may have lost its mode: make it
	// readable by NaviDock's user only again.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		if info.Mode().Perm() != 0o600 {
			if err := os.Chmod(path, 0o600); err != nil {
				return nil, fmt.Errorf("restricting %s: %w", path, err)
			}
		}
	}
	return s, nil
}

// NewMemory returns a store that never touches the disk (tests, and servers
// started without one).
func NewMemory() *Store {
	return &Store{entries: map[string]entry{}, now: time.Now}
}

// Secret implements integration.SecretSource.
func (s *Store) Secret(id string) (integration.Secret, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[id]
	if !ok {
		return integration.Secret{}, false
	}
	return integration.Secret{Integration: e.Integration, Source: e.Source, Origin: e.Origin, InsecureTLS: e.InsecureTLS, Value: e.Value, Rev: e.Rev}, true
}

// Info returns what may be shown about id's secret.
func (s *Store) Info(id string) (Info, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[id]
	return Info{Integration: e.Integration, Origin: e.Origin, UpdatedAt: e.UpdatedAt}, ok
}

// Generation changes on every write, so callers can tell their derived
// state (the values card index) is out of date.
func (s *Store) Generation() uint64 { return s.gen.Load() }

// Placement is where an integration puts a secret (integration.SecretSpec
// In and Name) as recorded when it was saved, so a plugin preview can warn
// when another version would send it elsewhere (ADR 0023, #75). Header names
// are lower-case (they are case-insensitive); the zero value is unknown.
type Placement struct {
	In   string `json:"in,omitempty"`
	Name string `json:"name,omitempty"`
}

// PlacementOf is the Placement of spec; the zero value for nil.
func PlacementOf(spec *integration.SecretSpec) Placement {
	if spec == nil {
		return Placement{}
	}
	if spec.In == integration.SecretInHeader {
		return Placement{In: spec.In, Name: strings.ToLower(spec.Name)}
	}
	return Placement{In: spec.In, Name: spec.Name}
}

// Set stores value for connection id of a built-in integration: SetFrom
// with no source and no placement.
func (s *Store) Set(id, integrationID, origin string, insecureTLS bool, value string) error {
	return s.SetFrom(id, integrationID, "", origin, insecureTLS, Placement{}, value)
}

// SetFrom stores value for connection id, bound to integration, its source
// (integration.Registry.SecretSource), origin and whether the connection
// skips certificate checks, with a new revision. place records where the
// integration sends it now; it is not part of the binding.
func (s *Store) SetFrom(id, integrationID, source, origin string, insecureTLS bool, place Placement, value string) error {
	rev := make([]byte, 8)
	if _, err := rand.Read(rev); err != nil {
		return err
	}
	return s.update(func(m map[string]entry) bool {
		m[id] = entry{Integration: integrationID, Source: source, In: place.In, Name: place.Name, Origin: origin, InsecureTLS: insecureTLS, Value: value, Rev: hex.EncodeToString(rev), UpdatedAt: s.now().UTC()}
		return true
	})
}

// Placements returns where the saved secrets of integration integrationID
// from source were sent when they were saved, each place once, sorted; an
// unknown place (a secret saved before placements were recorded) is the zero
// Placement. Empty when none is saved.
func (s *Store) Placements(integrationID, source string) []Placement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[Placement]bool{}
	for _, e := range s.entries {
		if e.Integration == integrationID && e.Source == source {
			seen[Placement{In: e.In, Name: e.Name}] = true
		}
	}
	out := make([]Placement, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Placement) int {
		return cmp.Or(cmp.Compare(a.In, b.In), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// Delete removes id's secret; an id without one is not an error.
func (s *Store) Delete(id string) error {
	return s.update(func(m map[string]entry) bool {
		_, ok := m[id]
		delete(m, id)
		return ok
	})
}

// Retain deletes the secrets of every connection id not in keep.
func (s *Store) Retain(keep map[string]bool) error {
	return s.update(func(m map[string]entry) bool {
		changed := false
		for id := range m {
			if !keep[id] {
				delete(m, id)
				changed = true
			}
		}
		return changed
	})
}

// update applies change to a copy of the entries and, if it changed
// anything, writes the copy and only then makes it current: a failed write
// leaves the store as it was.
func (s *Store) update(change func(map[string]entry) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]entry, len(s.entries)+1)
	for id, e := range s.entries {
		next[id] = e
	}
	if !change(next) {
		return nil
	}
	if s.path != "" {
		data, err := json.MarshalIndent(file{Version: fileVersion, Secrets: next}, "", "  ")
		if err != nil {
			return err
		}
		if err := atomicfile.WriteFile(s.path, append(data, '\n')); err != nil {
			return fmt.Errorf("writing %s: %w", s.path, err)
		}
	}
	s.entries = next
	s.gen.Add(1)
	return nil
}
