package plugin

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// Codes of installed plugins that are not loaded (besides Parse's codes).
const (
	CodeChecksumMismatch = "checksum_mismatch"
	CodeMissingPackage   = "missing_package"
	CodeIDMismatch       = "id_mismatch"
)

// Dir is the plugins directory inside the data dir, and StateFile the list
// of installed plugins in it (ADR 0021 Decision 3).
const (
	Dir       = "plugins"
	StateFile = "state.json"
)

// idPattern is the manifest id pattern (ADR 0014); ids name directories.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// State is plugins/state.json, written by the installer (M8d).
type State struct {
	Plugins []Installed `json:"plugins"`
}

// Installed is one installed plugin; its package is
// plugins/<id>/<version>.json and must hash to SHA256.
type Installed struct {
	ID          string    `json:"id"`
	Source      string    `json:"source"`
	Version     string    `json:"version"`
	SHA256      string    `json:"sha256"`
	InstalledAt string    `json:"installedAt,omitempty"`
	Previous    *Previous `json:"previous,omitempty"`
}

// Previous is the version kept for rollback.
type Previous struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// ReadState reads dataDir/plugins/state.json; a missing file is no plugins.
// Ids and versions are checked, as they name files.
func ReadState(dataDir string) (State, error) {
	var st State
	data, err := os.ReadFile(filepath.Join(dataDir, Dir, StateFile)) //nolint:gosec // a fixed name in the data dir
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("%s: %w", StateFile, err)
	}
	seen := map[string]bool{}
	for i, p := range st.Plugins {
		if !idPattern.MatchString(p.ID) || seen[p.ID] {
			return State{}, fmt.Errorf("%s: plugins[%d]: invalid or duplicate id", StateFile, i)
		}
		seen[p.ID] = true
		if _, err := ParseVersion(p.Version); err != nil || p.Version != trimV(p.Version) {
			return State{}, fmt.Errorf("%s: plugins[%d]: invalid version", StateFile, i)
		}
		if prev := p.Previous; prev != nil {
			if _, err := ParseVersion(prev.Version); err != nil || prev.Version != trimV(prev.Version) {
				return State{}, fmt.Errorf("%s: plugins[%d]: invalid previous version", StateFile, i)
			}
		}
	}
	return st, nil
}

func trimV(v string) string {
	parsed, _ := ParseVersion(v)
	return parsed.String()
}

// LoadInstalled loads the plugins listed in dataDir/plugins/state.json
// (ADR 0021 Decision 3): each package is re-hashed and checked as at install
// time, then built by its runtime. A plugin that fails is left out and
// reported in broken (id → code), never fatal. expect.Source and
// expect.Version are taken from the state. Nothing is written. The error is
// for a state file that cannot be read.
func LoadInstalled(dataDir string, expect Expect) ([]integration.Integration, map[string]string, error) {
	st, err := ReadState(dataDir)
	if err != nil {
		return nil, nil, err
	}
	l := loadState(dataDir, st, expect)
	return l.Plugins, l.Broken, nil
}

// Loaded is what loading a state's plugins gave: the integrations and
// packages of the ones that loaded, and the codes of the ones that did not.
type Loaded struct {
	Plugins  []integration.Integration
	Packages map[string]Package // by id
	Broken   map[string]string  // id → code
}

func loadState(dataDir string, st State, expect Expect) Loaded {
	l := Loaded{Packages: map[string]Package{}, Broken: map[string]string{}}
	for _, p := range st.Plugins {
		pkg, impl, err := loadOne(dataDir, p, expect)
		if err != nil {
			code := CodeInvalidFormat
			var perr *Error
			if errors.As(err, &perr) && perr.Code() != "" {
				code = perr.Code()
			}
			l.Broken[p.ID] = code
			continue
		}
		l.Plugins = append(l.Plugins, impl)
		l.Packages[p.ID] = pkg
	}
	return l
}

func loadOne(dataDir string, p Installed, expect Expect) (Package, integration.Integration, error) {
	data, err := readPackageFile(packagePath(dataDir, p.ID, p.Version))
	if err != nil {
		return Package{}, nil, fail("", CodeMissingPackage)
	}
	sum := sha256.Sum256(data)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(strings.ToLower(p.SHA256))) != 1 {
		return Package{}, nil, fail("", CodeChecksumMismatch)
	}
	expect.Source, expect.Version = p.Source, p.Version
	pkg, err := Parse(data, expect)
	if err != nil {
		return Package{}, nil, err
	}
	if pkg.Manifest.ID != p.ID {
		return Package{}, nil, fail("manifest.id", CodeIDMismatch)
	}
	impl, err := expect.Runtimes[pkg.Runtime].New(pkg)
	return pkg, impl, err
}

// packagePath is plugins/<id>/<version>.json in dataDir.
func packagePath(dataDir, id, version string) string {
	return filepath.Join(dataDir, Dir, id, version+".json")
}

// readPackageFile reads at most MaxSize+1 bytes, so Parse can refuse a
// larger file without it being read whole.
func readPackageFile(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // id and version are checked by ReadState
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, MaxSize+1))
}
