package builtin

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// M22d (ADR 0087): the web logo guard checks file names against
// web/src/lib/logos/testdata/catalog-ids.json; that list must be exactly
// the built-in integration ids, so a new integration cannot drift past it.
func TestWebCatalogIDsMatchBuiltins(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/lib/logos/testdata/catalog-ids.json")
	if err != nil {
		t.Fatal(err)
	}
	var web []string
	if err := json.Unmarshal(raw, &web); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, in := range All() {
		ids = append(ids, in.Manifest().ID)
	}
	slices.Sort(web)
	slices.Sort(ids)
	if !slices.Equal(web, ids) {
		t.Errorf("catalog-ids.json = %v\nbuilt-in ids = %v", web, ids)
	}
}
