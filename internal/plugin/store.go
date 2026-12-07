package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/atomicfile"
	"github.com/juanfranem/navidock/internal/integration"
)

// MaxInstalled is how many plugins may be installed at once.
const MaxInstalled = 20

// Codes of plugin changes the store refuses.
const (
	CodeAlreadyInstalled = "already_installed"
	CodeNotInstalled     = integration.CodeNotInstalled
	CodeNoPrevious       = "no_previous"
	CodeNotNewer         = "not_newer"
)

// Store installs, updates, rolls back and removes plugins in
// <DataDir>/plugins (ADR 0021 Decision 3). Each change writes the package
// file (if any), checks that the new set of plugins loads, writes
// state.json and only then returns the new Set for the caller to swap in;
// a failure at any step leaves the previous files and state. Callers
// serialise changes.
type Store struct {
	DataDir string
	// Expect is HostVersion, BuiltinIDs and Runtimes, as at start-up; Source
	// and Version are set per plugin.
	Expect   Expect
	Builtins []integration.Integration
	// NoLoad (-no-plugins) keeps the catalog to the built-ins: changes are
	// checked and written but no plugin is loaded until a restart.
	NoLoad bool

	writeFile func(path string, data []byte) error // nil: atomicfile.WriteFile
	now       func() time.Time
}

// Set is the installed plugins after a change and the catalog to swap in.
type Set struct {
	State    State
	Registry *integration.Registry
	Broken   map[string]string
}

// Load reads state.json and loads every plugin in it, as at start-up.
func (s *Store) Load() (State, Loaded, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return State{}, Loaded{}, err
	}
	return st, loadState(s.DataDir, st, s.Expect), nil
}

// Find returns the installed plugin id.
func (s *Store) Find(id string) (Installed, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return Installed{}, err
	}
	i := index(st, id)
	if i < 0 {
		return Installed{}, fail("", CodeNotInstalled)
	}
	return st.Plugins[i], nil
}

// Install adds a package Parse accepted; data are its exact bytes.
func (s *Store) Install(pkg Package, data []byte) (Set, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return Set{}, err
	}
	if len(st.Plugins) >= MaxInstalled {
		return Set{}, fail("", CodeTooMany)
	}
	id := pkg.Manifest.ID
	for _, p := range st.Plugins {
		switch {
		case SameSource(p.Source, pkg.Source):
			return Set{}, fail("", CodeAlreadyInstalled)
		case p.ID == id:
			return Set{}, fail("manifest.id", CodeIDTaken)
		}
	}
	next := State{Plugins: append(slices.Clone(st.Plugins), Installed{
		ID: id, Source: pkg.Source, Version: pkg.Version, SHA256: pkg.SHA256, InstalledAt: s.stamp(),
	})}
	return s.commit(next, id, &pending{version: pkg.Version, data: data}, nil)
}

// Update replaces plugin id's version with a newer package from the same
// source and keeps the replaced one as previous (dropping the older one).
func (s *Store) Update(id string, pkg Package, data []byte) (Set, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return Set{}, err
	}
	i := index(st, id)
	if i < 0 {
		return Set{}, fail("", CodeNotInstalled)
	}
	cur := st.Plugins[i]
	if pkg.Manifest.ID != id {
		return Set{}, fail("manifest.id", CodeIDMismatch)
	}
	if !SameSource(cur.Source, pkg.Source) {
		return Set{}, fail("source", CodeInvalidSource)
	}
	if newer, _ := ParseVersion(pkg.Version); !isNewer(newer, cur.Version) {
		return Set{}, fail("version", CodeNotNewer)
	}
	next := State{Plugins: slices.Clone(st.Plugins)}
	next.Plugins[i] = Installed{
		ID: id, Source: cur.Source, Version: pkg.Version, SHA256: pkg.SHA256, InstalledAt: s.stamp(),
		Previous: &Previous{Version: cur.Version, SHA256: cur.SHA256},
	}
	var cleanup func()
	if old := cur.Previous; old != nil && old.Version != pkg.Version {
		cleanup = func() { _ = os.Remove(packagePath(s.DataDir, id, old.Version)) }
	}
	return s.commit(next, id, &pending{version: pkg.Version, data: data}, cleanup)
}

// Rollback swaps plugin id's current and previous versions.
func (s *Store) Rollback(id string) (Set, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return Set{}, err
	}
	i := index(st, id)
	if i < 0 {
		return Set{}, fail("", CodeNotInstalled)
	}
	cur := st.Plugins[i]
	if cur.Previous == nil {
		return Set{}, fail("", CodeNoPrevious)
	}
	next := State{Plugins: slices.Clone(st.Plugins)}
	next.Plugins[i] = Installed{
		ID: id, Source: cur.Source, Version: cur.Previous.Version, SHA256: cur.Previous.SHA256, InstalledAt: s.stamp(),
		Previous: &Previous{Version: cur.Version, SHA256: cur.SHA256},
	}
	return s.commit(next, id, nil, nil)
}

// Remove deletes plugin id's state entry, then its files.
func (s *Store) Remove(id string) (Set, error) {
	st, err := ReadState(s.DataDir)
	if err != nil {
		return Set{}, err
	}
	i := index(st, id)
	if i < 0 {
		return Set{}, fail("", CodeNotInstalled)
	}
	next := State{Plugins: slices.Delete(slices.Clone(st.Plugins), i, i+1)}
	return s.commit(next, id, nil, func() { _ = os.RemoveAll(filepath.Join(s.DataDir, Dir, id)) })
}

// pending is a package file to write before the state.
type pending struct {
	version string
	data    []byte
}

// commit writes file (if any), loads next (target must load), writes
// state.json and runs cleanup. On failure it puts back what was at the
// file's path: the old state may still list that version (as previous,
// after a rollback), so its bytes are restored rather than deleted.
func (s *Store) commit(next State, target string, file *pending, cleanup func()) (Set, error) {
	undo := func() {}
	if file != nil {
		path := packagePath(s.DataDir, target, file.version)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return Set{}, err
		}
		old, readErr := os.ReadFile(path) //nolint:gosec // id and version are checked
		if err := s.write(path, file.data); err != nil {
			return Set{}, err
		}
		undo = func() { _ = os.Remove(path) }
		if readErr == nil {
			undo = func() { _ = atomicfile.WriteFile(path, old) }
		}
	}
	set, err := s.load(next, target)
	if err != nil {
		undo()
		return Set{}, err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = s.write(filepath.Join(s.DataDir, Dir, StateFile), append(data, '\n'))
	}
	if err != nil {
		undo()
		return Set{}, err
	}
	if cleanup != nil {
		cleanup()
	}
	return set, nil
}

// load builds the catalog of next; target, if still installed, must load.
func (s *Store) load(next State, target string) (Set, error) {
	l := loadState(s.DataDir, next, s.Expect)
	if code, ok := l.Broken[target]; ok {
		return Set{}, fail("", code)
	}
	plugins, broken := l.Plugins, l.Broken
	if s.NoLoad {
		plugins, broken = nil, nil
	}
	reg, err := integration.NewRegistryWithPlugins(s.Builtins, plugins)
	if err != nil {
		return Set{}, err
	}
	return Set{State: next, Registry: reg, Broken: broken}, nil
}

func (s *Store) write(path string, data []byte) error {
	if s.writeFile != nil {
		return s.writeFile(path, data)
	}
	return atomicfile.WriteFile(path, data)
}

func (s *Store) stamp() string {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	return now().UTC().Format(time.RFC3339)
}

func index(st State, id string) int {
	return slices.IndexFunc(st.Plugins, func(p Installed) bool { return p.ID == id })
}

// SameSource reports whether two sources name the same GitHub repository:
// owner and repository names are case-insensitive.
func SameSource(a, b string) bool {
	ca, errA := ParseSource(a)
	cb, errB := ParseSource(b)
	return errA == nil && errB == nil && strings.EqualFold(ca, cb)
}

func isNewer(v Version, current string) bool {
	cur, err := ParseVersion(current)
	return err == nil && Compare(v, cur) > 0
}
