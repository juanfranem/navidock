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

func TestCalendarIsBuiltin(t *testing.T) {
	reg, err := integration.NewRegistry(All()...)
	if err != nil {
		t.Fatal(err)
	}
	m, _, ok := reg.Integration("calendar")
	if !ok || !m.Private || len(m.Cards) != 1 || m.Cards[0].Type != "calendar.events" {
		t.Errorf("calendar: %+v, %v", m, ok)
	}
}
