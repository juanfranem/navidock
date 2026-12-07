package plugin

import (
	"encoding/json"

	"github.com/juanfranem/navidock/internal/integration"
)

// Runtime interprets the runtime-specific parts of a package: the top-level
// "permissions" and each card's "fetch" block (ADR 0021 Decision 2, ADR 0022).
// Expect.Runtimes maps a package's "runtime" value to its Runtime, keyed by
// Name.
type Runtime interface {
	Name() string
	// Check runs only on a package whose envelope and manifest are valid.
	// perms is the raw "permissions" value and cards maps each card type to
	// its raw "fetch" block; either is nil when absent or null. Problem paths are full
	// package paths, e.g. "permissions.hosts[0]" or "manifest.cards[1].fetch".
	Check(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest) []Problem
	// New builds the integration of a package Parse accepted. An error is
	// an *Error.
	New(pkg Package) (integration.Integration, error)
}
