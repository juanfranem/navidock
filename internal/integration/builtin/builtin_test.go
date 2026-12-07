package builtin

import (
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// Every built-in manifest must pass the registry checks; this test guards
// each one added later.
func TestBuiltinManifestsAreValid(t *testing.T) {
	if _, err := integration.NewRegistry(All()...); err != nil {
		t.Fatal(err)
	}
}
