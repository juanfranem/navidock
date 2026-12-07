package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// installed is a loaded fake plugin: its package as the runtime saw it.
type installed struct{ pkg Package }

func (i installed) Manifest() integration.Manifest { return i.pkg.Manifest }
func (installed) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, nil
}

// stateEntry is one plugin of a test state.json.
type stateEntry struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// install writes a package and its state entry into dataDir; sum "" means
// the package's real digest.
func install(t *testing.T, dataDir string, e stateEntry, pkg []byte) stateEntry {
	t.Helper()
	if e.SHA256 == "" {
		s := sha256.Sum256(pkg)
		e.SHA256 = hex.EncodeToString(s[:])
	}
	if pkg != nil {
		dir := filepath.Join(dataDir, "plugins", e.ID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Version+".json"), pkg, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func writeState(t *testing.T, dataDir string, entries ...stateEntry) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"plugins": entries})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "plugins", "state.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadInstalledWithoutState(t *testing.T) {
	got, broken, err := LoadInstalled(t.TempDir(), expectFor(&fakeRuntime{}))
	if err != nil || len(got) != 0 || len(broken) != 0 {
		t.Fatalf("LoadInstalled = %v %v %v, want nothing", got, broken, err)
	}
}

func TestLoadInstalled(t *testing.T) {
	valid := readPackage(t, "valid.json")
	tampered := append([]byte(nil), valid...)
	tampered[len(tampered)-2] = ' '
	other := validDoc(t)
	other.manifest()["id"] = "other"
	for i := range 2 {
		card := other.card(i)
		card["type"] = "other." + card["type"].(string)[len("weather."):]
	}
	src := "github.com/acme/navidock-weather"

	dir := t.TempDir()
	good := install(t, dir, stateEntry{ID: "weather", Source: src, Version: "1.2.0"}, valid)
	modified := install(t, dir, stateEntry{ID: "modified", Source: src, Version: "1.2.0"}, valid)
	if err := os.WriteFile(filepath.Join(dir, "plugins", "modified", "1.2.0.json"), tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := stateEntry{ID: "missing", Source: src, Version: "1.2.0", SHA256: modified.SHA256}
	wrongVersion := install(t, dir, stateEntry{ID: "wrongver", Source: src, Version: "1.3.0"}, valid)
	mismatch := install(t, dir, stateEntry{ID: "renamed", Source: src, Version: "1.2.0"}, valid)
	taken := install(t, dir, stateEntry{ID: "other", Source: src, Version: "1.2.0"}, other.bytes(t))
	writeState(t, dir, good, modified, missing, wrongVersion, mismatch, taken)
	before, _ := os.ReadFile(filepath.Join(dir, "plugins", "state.json"))

	rt := &fakeRuntime{}
	expect := expectFor(rt)
	expect.BuiltinIDs = []string{"other"}
	got, broken, err := LoadInstalled(dir, expect)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Manifest().ID != "weather" {
		t.Fatalf("loaded %v, want only weather", got)
	}
	if pkg := got[0].(installed).pkg; pkg.Source != src || pkg.SHA256 != good.SHA256 {
		t.Fatalf("package = %+v", pkg)
	}
	want := map[string]string{
		"modified": CodeChecksumMismatch,
		"missing":  CodeMissingPackage,
		"wrongver": CodeVersionMismatch,
		"renamed":  CodeIDMismatch,
		"other":    CodeIDTaken,
	}
	if !reflect.DeepEqual(broken, want) {
		t.Fatalf("broken = %v, want %v", broken, want)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "plugins", "state.json")); string(after) != string(before) {
		t.Fatal("state.json was changed")
	}
}

func TestLoadInstalledUpperCaseDigest(t *testing.T) {
	dir := t.TempDir()
	e := install(t, dir, stateEntry{ID: "weather", Source: "acme/navidock-weather", Version: "1.2.0"}, readPackage(t, "valid.json"))
	e.SHA256 = strings.ToUpper(e.SHA256)
	writeState(t, dir, e)
	got, broken, err := LoadInstalled(dir, expectFor(&fakeRuntime{}))
	if err != nil || len(got) != 1 || len(broken) != 0 {
		t.Fatalf("LoadInstalled = %v %v %v, want weather loaded", got, broken, err)
	}
}

func TestLoadInstalledRuntimeRefusal(t *testing.T) {
	dir := t.TempDir()
	writeState(t, dir, install(t, dir, stateEntry{ID: "weather", Source: "acme/navidock-weather", Version: "1.2.0"}, readPackage(t, "valid.json")))
	rt := &fakeRuntime{newErr: &Error{Problems: []Problem{{Path: "x", Code: "bad_fetch"}}}}
	got, broken, err := LoadInstalled(dir, expectFor(rt))
	if err != nil || len(got) != 0 || broken["weather"] != "bad_fetch" {
		t.Fatalf("LoadInstalled = %v %v %v", got, broken, err)
	}
}

func TestLoadInstalledBadState(t *testing.T) {
	for name, state := range map[string]string{
		"not json":     `{"plugins":`,
		"path in id":   `{"plugins":[{"id":"../x","source":"a/b","version":"1.0.0","sha256":""}]}`,
		"bad version":  `{"plugins":[{"id":"x1","source":"a/b","version":"../1","sha256":""}]}`,
		"duplicate id": `{"plugins":[{"id":"x1","source":"a/b","version":"1.0.0"},{"id":"x1","source":"a/b","version":"1.0.0"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "plugins", "state.json"), []byte(state), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := LoadInstalled(dir, expectFor(&fakeRuntime{})); err == nil || errors.Is(err, os.ErrNotExist) {
				t.Fatalf("err = %v, want a state error", err)
			}
		})
	}
}
