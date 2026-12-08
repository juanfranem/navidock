package secrets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestMissingFileIsEmpty(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Secret("c1"); ok {
		t.Fatal("secret in an empty store")
	}
}

func TestInvalidFileIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"not json":        `{`,
		"unknown field":   `{"version":1,"secrets":{},"extra":1}`,
		"other version":   `{"version":2,"secrets":{}}`,
		"incomplete item": `{"version":1,"secrets":{"c1":{"integration":"x","origin":"https://a","value":"","rev":"1"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Open(path)
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v, want one naming %s", err, path)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	gen := s.Generation()
	if err := s.Set("c1", "aemet", "https://opendata.aemet.es", false, "k-1"); err != nil {
		t.Fatal(err)
	}
	first, _ := s.Secret("c1")
	if s.Generation() == gen {
		t.Fatal("generation unchanged by Set")
	}
	if err := s.Set("c1", "aemet", "https://opendata.aemet.es", false, "k-1"); err != nil {
		t.Fatal(err)
	}
	second, _ := s.Secret("c1")
	if first.Rev == "" || first.Rev == second.Rev {
		t.Fatalf("revisions %q, %q: want a new one per Set", first.Rev, second.Rev)
	}

	var f struct {
		Version int `json:"version"`
		Secrets map[string]map[string]string
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	got := f.Secrets["c1"]
	if f.Version != 1 || got["integration"] != "aemet" || got["origin"] != "https://opendata.aemet.es" ||
		got["value"] != "k-1" || got["rev"] != second.Rev || got["updatedAt"] != "2026-12-07T10:00:00Z" {
		t.Fatalf("file = %s", data)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("mode = %o, want 600", mode)
		}
	}

	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if sec, ok := again.Secret("c1"); !ok || sec.Value != "k-1" || sec.Rev != second.Rev || sec.Integration != "aemet" {
		t.Fatalf("reloaded %+v", sec)
	}
	if info, ok := again.Info("c1"); !ok || !info.UpdatedAt.Equal(at) || info.Origin != "https://opendata.aemet.es" {
		t.Fatalf("info %+v", info)
	}
}

func TestDeleteAndRetain(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	s, _ := Open(path)
	for _, id := range []string{"a", "b", "c"} {
		if err := s.Set(id, "x", "https://x.example", false, "v-"+id); err != nil {
			t.Fatal(err)
		}
	}
	gen := s.Generation()
	if err := s.Delete("missing"); err != nil || s.Generation() != gen {
		t.Fatalf("deleting nothing: %v, generation moved: %v", err, s.Generation() != gen)
	}
	if err := s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Retain(map[string]bool{"b": true}); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := Open(path)
	for id, want := range map[string]bool{"a": false, "b": true, "c": false} {
		if _, ok := reloaded.Secret(id); ok != want {
			t.Errorf("%s present = %v, want %v", id, ok, want)
		}
	}
}

// A write that fails leaves the store as it was.
func TestFailedWriteKeepsState(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "missing-dir", FileName))
	if err := s.Set("c1", "x", "https://x.example", false, "v"); err == nil {
		t.Fatal("write into a missing directory succeeded")
	}
	if _, ok := s.Secret("c1"); ok || s.Generation() != 0 {
		t.Fatal("state changed after a failed write")
	}
}

func TestMemoryStore(t *testing.T) {
	s := NewMemory()
	if err := s.Set("c1", "x", "https://x.example", false, "v"); err != nil {
		t.Fatal(err)
	}
	if sec, ok := s.Secret("c1"); !ok || sec.Value != "v" {
		t.Fatal("memory store lost the secret")
	}
}

// Opening a file readable by others makes it 0600 again.
func TestOpenRestrictsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"version":1,"secrets":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode = %o, want 600", mode)
	}
}

// #75: a plugin secret keeps the source it was saved for; a file from before
// has none, so no plugin gets its secrets, and a built-in's needs none.
func TestSourceBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	legacy := `{"version":1,"secrets":{"old":{"integration":"homebox","origin":"https://a.lan","value":"v","rev":"r","updatedAt":"2026-01-01T00:00:00Z"}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if sec, ok := s.Secret("old"); !ok || sec.Source != "" {
		t.Fatalf("legacy secret = %+v", sec)
	}
	if err := s.SetFrom("new", "homebox", "plugin:github.com/acme/homebox", "https://a.lan", false, Placement{}, "v2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("aemet", "aemet", "https://opendata.aemet.es", false, "v3"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"source": "plugin:github.com/acme/homebox"`) || strings.Count(string(data), `"source"`) != 1 {
		t.Fatalf("file = %s, want a source on the plugin secret only", data)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"old": "", "new": "plugin:github.com/acme/homebox", "aemet": ""} {
		if sec, ok := again.Secret(id); !ok || sec.Source != want {
			t.Errorf("%s = %+v, want source %q", id, sec, want)
		}
	}
}

// #75 (D's warning): where a secret was sent when saved, for previews.
func TestPlacements(t *testing.T) {
	if got := PlacementOf(&integration.SecretSpec{In: integration.SecretInHeader, Name: "X-Api-Key"}); got != (Placement{In: "header", Name: "x-api-key"}) {
		t.Errorf("header placement = %+v", got)
	}
	if got := PlacementOf(&integration.SecretSpec{In: integration.SecretInQuery, Name: "ApiKey"}); got != (Placement{In: "query", Name: "ApiKey"}) {
		t.Errorf("query placement = %+v", got)
	}
	if got := PlacementOf(nil); got != (Placement{}) {
		t.Errorf("nil placement = %+v", got)
	}
	path := filepath.Join(t.TempDir(), FileName)
	s, _ := Open(path)
	q := Placement{In: "query", Name: "k"}
	for id, p := range map[string]Placement{"a": q, "b": q, "c": {}} {
		if err := s.SetFrom(id, "homebox", "plugin:x", "https://a.lan", false, p, "v"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetFrom("d", "homebox", "plugin:y", "https://a.lan", false, Placement{In: "header", Name: "h"}, "v"); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Placements("homebox", "plugin:x"); !slices.Equal(got, []Placement{{}, q}) {
		t.Errorf("placements = %+v", got)
	}
	if got := again.Placements("homebox", "plugin:z"); len(got) != 0 || got == nil {
		t.Errorf("placements of nothing = %#v, want empty", got)
	}
}
