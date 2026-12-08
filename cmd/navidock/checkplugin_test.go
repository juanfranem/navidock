package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var examplesDir = filepath.Join("..", "..", "docs", "plugins", "examples")

// brokenExample is public-api.json changed by edit and written to a temp file.
func brokenExample(t *testing.T, edit func(doc map[string]any)) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(examplesDir, "public-api.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	if b, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	return writeTemp(t, b)
}

func writeTemp(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "navidock-plugin.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func card(doc map[string]any) map[string]any {
	return doc["manifest"].(map[string]any)["cards"].([]any)[0].(map[string]any)
}

// M9c AC7: -check-plugin checks a package offline, as an install would.
func TestRunCheckPlugin(t *testing.T) {
	// A data path that is a file: opening it would fail, so exit 0 shows
	// -check-plugin never touches the data dir (nor binds an address).
	blocker := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, file string
		code       int
		out        string
	}{
		{"public example", filepath.Join(examplesDir, "public-api.json"), 0, "ok hackernews 1.0.0\n"},
		{"connection example", filepath.Join(examplesDir, "with-connection.json"), 0, "ok paperless-types 1.0.0\n"},
		{"forecast example", filepath.Join(examplesDir, "forecast.json"), 0, "ok wttr 1.0.0\n"},
		{"package problems, sorted", brokenExample(t, func(d map[string]any) {
			d["zeta"], d["alpha"] = true, 1
			m := d["manifest"].(map[string]any)
			m["id"] = "jellyfin" // a built-in's id
			card(d)["type"] = "jellyfin.stories"
		}), 1, "alpha: unknown_field\nmanifest.id: id_taken\nzeta: unknown_field\n"},
		{"runtime problems", brokenExample(t, func(d map[string]any) {
			card(d)["fetch"].(map[string]any)["url"] = "https://evil.example/{{options.list}}"
		}), 1, "manifest.cards[0].fetch.url: host_not_permitted\n"},
		// A key with terminal escape codes must not reach the terminal as is.
		{"control characters in a key", brokenExample(t, func(d map[string]any) {
			d["\x1b[2K\rok weather 1.0.0"] = true
		}), 1, "unknown_field\n"},
		{"not JSON", writeTemp(t, []byte("{")), 1, "invalid_json\n"},
		{"too large", writeTemp(t, []byte(`{"x":"`+strings.Repeat("a", 256<<10)+`"}`)), 1, "too_large\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, stderr strings.Builder
			stdout = &out
			t.Cleanup(func() { stdout = os.Stdout })
			code := run(context.Background(), []string{"-check-plugin", tt.file, "-data", blocker}, noEnv, &stderr)
			if code != tt.code || out.String() != tt.out || stderr.String() != "" {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q; want %d, %q", code, out.String(), stderr.String(), tt.code, tt.out)
			}
		})
	}
}

func TestRunCheckPluginMissingFile(t *testing.T) {
	var out, stderr strings.Builder
	stdout = &out
	t.Cleanup(func() { stdout = os.Stdout })
	code := run(context.Background(), []string{"-check-plugin", filepath.Join(t.TempDir(), "nope.json")}, noEnv, &stderr)
	if code != 1 || out.String() != "" || !strings.Contains(stderr.String(), "nope.json") {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, out.String(), stderr.String())
	}
}

// An empty value (an unset shell variable) is still check mode: exit 1,
// never a server start on the data dir.
func TestRunCheckPluginEmptyPath(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr strings.Builder
	stdout = &out
	t.Cleanup(func() { stdout = os.Stdout })
	code := run(context.Background(), []string{"-check-plugin", "", "-data", blocker, "-addr", "127.0.0.1:0"}, noEnv, &stderr)
	if code != 1 || out.String() != "" || !strings.Contains(stderr.String(), "check-plugin:") {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, out.String(), stderr.String())
	}
}
