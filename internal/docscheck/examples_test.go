package docscheck_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/builtin"
)

// The example dashboards (M10d): examples/dashboards/<name>.json, importable
// from Import config, each shown on docs/user/examples.md.

var exampleNames = []string{"home", "media", "server"}

const rawExampleURL = "https://raw.githubusercontent.com/juanfranem/navidock/main/examples/dashboards/"

// examplePlaceholderHost reports whether host is one an example may use: the
// .example.lan placeholder for the user's own services, or a name reserved for
// documentation (RFC 2606) for public ones.
func examplePlaceholderHost(host string) bool {
	for _, suffix := range []string{".example.lan", ".example.com", ".example.org"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return host == "example.com" || host == "example.org"
}

// exampleProblems lists what is wrong with the raw bytes of one example
// document: a URL of a real host, or a key that looks like a secret.
func exampleProblems(data []byte) []string {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return []string{"not JSON: " + err.Error()}
	}
	var problems []string
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, child := range x {
				switch strings.ToLower(k) {
				case "secret", "apikey", "key", "token", "password", "accesstoken":
					problems = append(problems, path+"."+k+": looks like a secret")
				}
				walk(path+"."+k, child)
			}
		case []any:
			for i, child := range x {
				walk(fmt.Sprintf("%s[%d]", path, i), child)
			}
		case string:
			if !strings.HasPrefix(x, "http://") && !strings.HasPrefix(x, "https://") {
				return
			}
			u, err := url.Parse(x)
			if err != nil || !examplePlaceholderHost(u.Hostname()) {
				problems = append(problems, path+": "+x+" is not a placeholder address")
			}
		}
	}
	walk("$", v)
	slices.Sort(problems)
	return problems
}

func TestExampleProblems(t *testing.T) {
	good := `{"connections":[{"options":{"url":"http://jellyfin.example.lan:8096"}}],"x":["https://news.example.com/feed.xml"]}`
	if got := exampleProblems([]byte(good)); len(got) != 0 {
		t.Errorf("placeholders reported: %v", got)
	}
	bad := `{"a":{"url":"http://192.168.1.10:8096"},"b":["https://jellyfin.example.lan.evil.io/x"],"c":{"apiKey":"abc"}}`
	want := []string{
		"$.a.url: http://192.168.1.10:8096 is not a placeholder address",
		"$.b[0]: https://jellyfin.example.lan.evil.io/x is not a placeholder address",
		"$.c.apiKey: looks like a secret",
	}
	if got := exampleProblems([]byte(bad)); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("exampleProblems =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func readExample(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "examples", "dashboards", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestExampleDashboards (AC1, AC2): every example is a document of the
// current schema version that the real validator accepts with the built-in
// integrations, and holds no secret and no real address.
func TestExampleDashboards(t *testing.T) {
	root := repoRoot(t)
	reg, err := integration.NewRegistry(builtin.All()...)
	if err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(root, "examples", "dashboards", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range files {
		found = append(found, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	slices.Sort(found)
	if !slices.Equal(found, exampleNames) {
		t.Fatalf("examples/dashboards holds %v, want %v", found, exampleNames)
	}

	for _, name := range exampleNames {
		t.Run(name, func(t *testing.T) {
			data := readExample(t, root, name)

			var head struct {
				Version int `json:"version"`
			}
			if err := json.Unmarshal(data, &head); err != nil {
				t.Fatal(err)
			}
			if head.Version != config.CurrentVersion {
				t.Errorf("version %d, want config.CurrentVersion (%d): update the example", head.Version, config.CurrentVersion)
			}
			doc, err := config.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			for _, p := range config.ValidateWith(doc, reg) {
				t.Errorf("invalid: %s", p)
			}
			if len(doc.Connections) == 0 {
				t.Error("no connections: an example should show how to fill one in")
			}
			for _, p := range exampleProblems(data) {
				t.Error(p)
			}
		})
	}
}

// TestExamplesPage (AC5): docs/user/examples.md shows each example's image,
// links to its file, and the page is listed in the user guide index and the
// site navigation.
func TestExamplesPage(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	page := read("docs/user/examples.md")
	for _, name := range exampleNames {
		rel := "docs/images/examples/" + name + ".png"
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			t.Errorf("%s is missing (run the screenshots)", rel)
		case info.Size() > maxImageBytes:
			t.Errorf("%s is larger than %d KB", rel, maxImageBytes/1024)
		}
		if !strings.Contains(page, "](../images/examples/"+name+".png)") {
			t.Errorf("docs/user/examples.md does not show ../images/examples/%s.png", name)
		}
		if !strings.Contains(page, "]("+rawExampleURL+name+".json)") {
			t.Errorf("docs/user/examples.md does not link to %s%s.json", rawExampleURL, name)
		}
	}
	if !strings.Contains(read("docs/user/README.md"), "](examples.md)") {
		t.Error("docs/user/README.md does not link to examples.md")
	}
	if !strings.Contains(read("zensical.toml"), `"user/examples.md"`) {
		t.Error("zensical.toml nav does not list user/examples.md")
	}
}
