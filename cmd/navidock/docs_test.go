package main

import (
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The configuration reference must name every flag and every NAVIDOCK_*
// variable (M9a AC5), so a new one cannot ship undocumented.

var envVar = regexp.MustCompile(`NAVIDOCK_[A-Z0-9_]*[A-Z0-9]`)

// envVarsInSource returns the NAVIDOCK_* names in the non-test Go files under
// the given directories.
func envVarsInSource(t *testing.T, dirs ...string) []string {
	t.Helper()
	seen := map[string]bool{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, name := range envVar.FindAllString(string(b), -1) {
				seen[name] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestConfigurationDocsCoverFlagsAndVariables(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "user", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)

	fs, _ := newFlagSet(func(string) string { return "" }, io.Discard)
	n := 0
	fs.VisitAll(func(f *flag.Flag) {
		n++
		if !strings.Contains(page, "`-"+f.Name+"`") {
			t.Errorf("docs/user/configuration.md does not mention the flag `-%s`", f.Name)
		}
	})
	if n < 10 {
		t.Fatalf("only %d flags visited", n)
	}

	vars := envVarsInSource(t, ".", filepath.Join("..", "..", "internal"))
	if !slices.Contains(vars, "NAVIDOCK_DATA_DIR") || !slices.Contains(vars, "NAVIDOCK_OIDC_CLIENT_SECRET") {
		t.Fatalf("variable scan missed known names: %q", vars)
	}
	for _, name := range vars {
		if !strings.Contains(page, "`"+name+"`") {
			t.Errorf("docs/user/configuration.md does not mention the variable `%s`", name)
		}
	}
}
