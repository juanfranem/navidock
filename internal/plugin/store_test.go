package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// weatherVersion is the valid weather package at version v and its bytes.
func weatherVersion(t *testing.T, v string) (Package, []byte) {
	t.Helper()
	d := validDoc(t)
	d.manifest()["version"] = v
	data := d.bytes(t)
	expect := expectFor(&fakeRuntime{})
	expect.Source, expect.Version = weatherSource, v
	pkg, err := Parse(data, expect)
	if err != nil {
		t.Fatal(err)
	}
	return pkg, data
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{
		DataDir: t.TempDir(),
		Expect:  expectFor(&fakeRuntime{}),
		now:     func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) },
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var perr *Error
	if !errors.As(err, &perr) || perr.Code() != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

func readState(t *testing.T, s *Store) State {
	t.Helper()
	st, err := ReadState(s.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestStoreInstall(t *testing.T) {
	s := newStore(t)
	pkg, data := weatherVersion(t, "1.2.0")
	set, err := s.Install(pkg, data)
	if err != nil {
		t.Fatal(err)
	}
	want := Installed{ID: "weather", Source: weatherSource, Version: "1.2.0", SHA256: pkg.SHA256, InstalledAt: "2026-12-07T10:00:00Z"}
	if st := readState(t, s); len(st.Plugins) != 1 || st.Plugins[0] != want {
		t.Fatalf("state = %+v", st)
	}
	if len(set.State.Plugins) != 1 || len(set.Registry.Manifests()) != 1 || len(set.Broken) != 0 {
		t.Fatalf("set = %+v", set)
	}
	if _, _, ok := set.Registry.Lookup("weather.now"); !ok {
		t.Fatal("catalog lacks the plugin's cards")
	}
	file := filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")
	if got, err := os.ReadFile(file); err != nil || string(got) != string(data) {
		t.Fatalf("package file: %v", err)
	}
	if runtime.GOOS != "windows" {
		for path, mode := range map[string]os.FileMode{
			filepath.Join(s.DataDir, "plugins"):            0o700,
			filepath.Join(s.DataDir, "plugins", "weather"): 0o700,
			file: 0o600,
			filepath.Join(s.DataDir, "plugins", "state.json"): 0o600,
		} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
				t.Errorf("%s: mode %v, want %v (%v)", path, info.Mode().Perm(), mode, err)
			}
		}
	}

	again := pkg
	again.Source = "github.com/ACME/Navidock-Weather"
	_, err = s.Install(again, data)
	wantCode(t, err, CodeAlreadyInstalled)
	other := pkg
	other.Source = "github.com/someone/weather"
	_, err = s.Install(other, data)
	wantCode(t, err, CodeIDTaken)
	if st := readState(t, s); len(st.Plugins) != 1 {
		t.Fatalf("state changed: %+v", st)
	}
}

func TestStoreInstallTooMany(t *testing.T) {
	s := newStore(t)
	entries := make([]stateEntry, MaxInstalled)
	for i := range entries {
		entries[i] = stateEntry{ID: "p" + strings.Repeat("x", i+1), Source: "a/b" + strings.Repeat("x", i), Version: "1.0.0"}
	}
	writeState(t, s.DataDir, entries...)
	pkg, data := weatherVersion(t, "1.2.0")
	_, err := s.Install(pkg, data)
	wantCode(t, err, CodeTooMany)
}

func TestStoreWriteFailure(t *testing.T) {
	for _, failOn := range []string{"1.2.0.json", "state.json"} {
		t.Run(failOn, func(t *testing.T) {
			s := newStore(t)
			s.writeFile = func(path string, _ []byte) error {
				if filepath.Base(path) == failOn {
					return errors.New("disk full")
				}
				return os.WriteFile(path, []byte{}, 0o600)
			}
			pkg, data := weatherVersion(t, "1.2.0")
			if _, err := s.Install(pkg, data); err == nil {
				t.Fatal("install succeeded")
			}
			if exists(filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")) || exists(filepath.Join(s.DataDir, "plugins", "state.json")) {
				t.Fatal("files left behind")
			}
		})
	}

	// A failed update keeps the installed version and its files.
	s := newStore(t)
	v1, d1 := weatherVersion(t, "1.0.0")
	if _, err := s.Install(v1, d1); err != nil {
		t.Fatal(err)
	}
	before := readState(t, s)
	s.writeFile = func(path string, data []byte) error {
		if filepath.Base(path) == StateFile {
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, 0o600)
	}
	v2, d2 := weatherVersion(t, "1.2.0")
	if _, err := s.Update("weather", v2, d2); err == nil {
		t.Fatal("update succeeded")
	}
	if after := readState(t, s); after.Plugins[0] != before.Plugins[0] {
		t.Fatalf("state = %+v", after)
	}
	if exists(filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")) || !exists(filepath.Join(s.DataDir, "plugins", "weather", "1.0.0.json")) {
		t.Fatal("package files changed")
	}
}

func TestStoreRefusesAPluginThatDoesNotLoad(t *testing.T) {
	s := newStore(t)
	s.Expect = expectFor(&fakeRuntime{newErr: fail("manifest.cards[0].fetch", "bad_fetch")})
	pkg, data := weatherVersion(t, "1.2.0")
	_, err := s.Install(pkg, data)
	wantCode(t, err, "bad_fetch")
	if exists(filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")) || exists(filepath.Join(s.DataDir, "plugins", "state.json")) {
		t.Fatal("files left behind")
	}
}

func TestStoreUpdateAndRollback(t *testing.T) {
	s := newStore(t)
	file := func(v string) string { return filepath.Join(s.DataDir, "plugins", "weather", v+".json") }
	v1, d1 := weatherVersion(t, "1.0.0")
	v2, d2 := weatherVersion(t, "1.2.0")
	v3, d3 := weatherVersion(t, "1.3.0")

	_, err := s.Update("weather", v2, d2)
	wantCode(t, err, CodeNotInstalled)
	_, err = s.Rollback("weather")
	wantCode(t, err, CodeNotInstalled)
	if _, err := s.Install(v1, d1); err != nil {
		t.Fatal(err)
	}
	_, err = s.Rollback("weather")
	wantCode(t, err, CodeNoPrevious)
	_, err = s.Update("weather", v1, d1)
	wantCode(t, err, CodeNotNewer)
	moved := v2
	moved.Source = "github.com/someone/weather"
	_, err = s.Update("weather", moved, d2)
	wantCode(t, err, CodeInvalidSource)

	set, err := s.Update("weather", v2, d2)
	if err != nil {
		t.Fatal(err)
	}
	got := set.State.Plugins[0]
	if got.Version != "1.2.0" || got.SHA256 != v2.SHA256 || got.Previous == nil || *got.Previous != (Previous{Version: "1.0.0", SHA256: v1.SHA256}) {
		t.Fatalf("after update: %+v", got)
	}
	if m := set.Registry.Manifests(); len(m) != 1 || m[0].Version != "1.2.0" {
		t.Fatalf("catalog = %+v", m)
	}
	if _, err := s.Update("weather", v3, d3); err != nil {
		t.Fatal(err)
	}
	if exists(file("1.0.0")) || !exists(file("1.2.0")) || !exists(file("1.3.0")) {
		t.Fatal("update keeps only the current and the previous package")
	}

	set, err = s.Rollback("weather")
	if err != nil {
		t.Fatal(err)
	}
	got = set.State.Plugins[0]
	if got.Version != "1.2.0" || got.Previous == nil || got.Previous.Version != "1.3.0" || set.Registry.Manifests()[0].Version != "1.2.0" {
		t.Fatalf("after rollback: %+v", got)
	}
	if st := readState(t, s); st.Plugins[0].Version != "1.2.0" || *st.Plugins[0].Previous != *got.Previous {
		t.Fatalf("state = %+v", st)
	}
	if set, err = s.Rollback("weather"); err != nil || set.State.Plugins[0].Version != "1.3.0" {
		t.Fatalf("rollback again: %+v %v", set, err)
	}
}

func TestStoreRemove(t *testing.T) {
	s := newStore(t)
	v1, d1 := weatherVersion(t, "1.0.0")
	if _, err := s.Install(v1, d1); err != nil {
		t.Fatal(err)
	}
	set, err := s.Remove("weather")
	if err != nil {
		t.Fatal(err)
	}
	if len(set.State.Plugins) != 0 || len(set.Registry.Manifests()) != 0 || len(readState(t, s).Plugins) != 0 {
		t.Fatalf("set = %+v", set)
	}
	if exists(filepath.Join(s.DataDir, "plugins", "weather")) {
		t.Fatal("plugin files left")
	}
	_, err = s.Remove("weather")
	wantCode(t, err, CodeNotInstalled)
}

func TestStoreNoLoad(t *testing.T) {
	s := newStore(t)
	s.NoLoad = true
	pkg, data := weatherVersion(t, "1.2.0")
	set, err := s.Install(pkg, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Registry.Manifests()) != 0 || len(set.State.Plugins) != 1 {
		t.Fatalf("with -no-plugins the catalog keeps the built-ins only: %+v", set.Registry.Manifests())
	}
}

// failStateWrites makes every state.json write fail; package files are written.
func failStateWrites(s *Store) {
	s.writeFile = func(path string, data []byte) error {
		if filepath.Base(path) == StateFile {
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, 0o600)
	}
}

// updateAfterRollback leaves weather at 1.0.0 with 1.2.0 as previous.
func updateAfterRollback(t *testing.T, s *Store) (Package, []byte) {
	t.Helper()
	v1, d1 := weatherVersion(t, "1.0.0")
	v2, d2 := weatherVersion(t, "1.2.0")
	if _, err := s.Install(v1, d1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update("weather", v2, d2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rollback("weather"); err != nil {
		t.Fatal(err)
	}
	return v2, d2
}

func TestStoreUpdateToThePreviousVersion(t *testing.T) {
	s := newStore(t)
	v2, d2 := updateAfterRollback(t, s)
	if _, err := s.Update("weather", v2, d2); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")) {
		t.Fatal("the package in use was deleted")
	}
	if _, l, err := s.Load(); err != nil || len(l.Broken) != 0 || len(l.Plugins) != 1 {
		t.Fatalf("load = %+v %v", l, err)
	}
}

func TestStoreFailedUpdateKeepsThePrevious(t *testing.T) {
	s := newStore(t)
	v2, d2 := updateAfterRollback(t, s)
	file := filepath.Join(s.DataDir, "plugins", "weather", "1.2.0.json")
	failStateWrites(s)
	if _, err := s.Update("weather", v2, d2); err == nil {
		t.Fatal("update succeeded")
	}
	if !exists(file) {
		t.Fatal("the previous package was deleted")
	}

	// A re-published 1.2.0 (other bytes) must not replace the kept one either.
	d := validDoc(t)
	d.manifest()["version"] = "1.2.0"
	d.en()["plugin.description"] = "Re-published."
	data := d.bytes(t)
	expect := expectFor(&fakeRuntime{})
	expect.Source, expect.Version = weatherSource, "1.2.0"
	republished, err := Parse(data, expect)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update("weather", republished, data); err == nil {
		t.Fatal("update succeeded")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != string(d2) {
		t.Fatalf("previous package changed: %v", err)
	}

	s.writeFile = nil
	if set, err := s.Rollback("weather"); err != nil || set.State.Plugins[0].Version != "1.2.0" || len(set.Broken) != 0 {
		t.Fatalf("rollback = %+v %v", set, err)
	}
}

func TestReadStateChecksThePreviousVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	state := `{"plugins":[{"id":"x1","source":"a/b","version":"1.0.0","sha256":"","previous":{"version":"../../config","sha256":""}}]}`
	if err := os.WriteFile(filepath.Join(dir, "plugins", "state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadState(dir); err == nil {
		t.Fatal("a previous version naming another path was accepted")
	}
}
