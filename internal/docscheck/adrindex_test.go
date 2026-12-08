package docscheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var adrFile = regexp.MustCompile(`^\d{4}-.+\.md$`)

// TestADRIndexListsEveryADR: docs/adr/README.md, the ADR page of the docs
// site (ADR 0055), links every ADR file, so a new ADR cannot be left out.
func TestADRIndexListsEveryADR(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "docs", "adr")
	index, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if adrFile.MatchString(e.Name()) && !strings.Contains(string(index), "]("+e.Name()+")") {
			t.Errorf("docs/adr/README.md does not link %s", e.Name())
		}
	}
}
