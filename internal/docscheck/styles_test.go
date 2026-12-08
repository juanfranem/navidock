package docscheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStyleGallery: docs/user/cards.md shows the four style images, each at
// most 60 kB (M10b AC1, AC6, AC7).
func TestStyleGallery(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs", "user", "cards.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"compact", "tile", "stat", "list-section"} {
		rel := "docs/images/styles/" + name + ".png"
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			t.Errorf("%s is missing (run the screenshots)", rel)
		case info.Size() > maxCardImageBytes:
			t.Errorf("%s is larger than %d KB", rel, maxCardImageBytes/1024)
		}
		if !strings.Contains(string(b), "](../images/styles/"+name+".png)") {
			t.Errorf("docs/user/cards.md does not show ../images/styles/%s.png", name)
		}
	}
}
