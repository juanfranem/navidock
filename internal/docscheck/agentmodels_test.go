package docscheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// allowedModels are the model names the tooling rule (docs/agents/models.md) uses.
var allowedModels = map[string]bool{"fable": true, "opus": true, "sonnet": true, "haiku": true}

var (
	frontmatterModel = regexp.MustCompile(`(?m)^model:\s*(\S+)\s*$`)
	modelTableRow    = regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\| (skill|agent) \\| `([a-z]+)` \\|")
)

// frontmatterModelOf returns the `model` value of a Markdown file's front matter.
func frontmatterModelOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	parts := strings.SplitN(text, "\n---", 2)
	if !strings.HasPrefix(text, "---\n") || len(parts) < 2 {
		t.Fatalf("%s: no front matter", path)
	}
	m := frontmatterModel.FindStringSubmatch(parts[0])
	if m == nil {
		return ""
	}
	return m[1]
}

// TestAgentModelsTable keeps the one table of docs/agents/models.md equal to
// the `model` setting of every project skill and agent (M15).
func TestAgentModelsTable(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs", "agents", "models.md"))
	if err != nil {
		t.Fatal(err)
	}
	table := map[string]string{}
	for _, m := range modelTableRow.FindAllStringSubmatch(string(b), -1) {
		table[m[2]+" "+m[1]] = m[3]
	}

	files := map[string]string{}
	agents, err := filepath.Glob(filepath.Join(root, ".claude", "agents", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range agents {
		files["agent "+strings.TrimSuffix(filepath.Base(f), ".md")] = f
	}
	skills, err := filepath.Glob(filepath.Join(root, ".claude", "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range skills {
		files["skill "+filepath.Base(filepath.Dir(f))] = f
	}
	if len(files) == 0 {
		t.Fatal("no skills or agents found")
	}

	for key, path := range files {
		got := frontmatterModelOf(t, path)
		if !allowedModels[got] {
			t.Errorf("%s: model %q is not one of fable, opus, sonnet, haiku", key, got)
		}
		if want, ok := table[key]; !ok {
			t.Errorf("%s is missing from docs/agents/models.md", key)
		} else if want != got {
			t.Errorf("%s: front matter says %q, docs/agents/models.md says %q", key, got, want)
		}
	}
	for key := range table {
		if _, ok := files[key]; !ok {
			t.Errorf("docs/agents/models.md lists %s, which does not exist", key)
		}
	}
}
