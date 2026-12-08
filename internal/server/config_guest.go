package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
)

// emptyOptions replaces the options a guest may not see.
var emptyOptions = json.RawMessage(`{}`)

// guestConfig is the document served to callers without write access
// (#81 = A, ADR 0049): connections keep id, integration and name but lose
// their options (the service URL) and insecureTls, and cards of private
// integrations (ADR 0045) lose their options. Layout, titles, links and the
// options of other cards are kept. Its ETag never equals the stored one, so
// the redacted document can never be saved over it (PUT answers 412).
func guestConfig(body []byte, reg *integration.Registry) ([]byte, string, error) {
	var doc config.Document
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", err
	}
	for i := range doc.Connections {
		doc.Connections[i].Options = emptyOptions
		doc.Connections[i].InsecureTLS = false
	}
	for _, b := range doc.Boards {
		for _, s := range b.Sections {
			for i, c := range s.Cards {
				if privateCard(reg, c.Type) {
					s.Cards[i].Options = emptyOptions
				}
			}
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(out)
	return out, `"guest-` + hex.EncodeToString(sum[:])[:16] + `"`, nil
}

// privateCard reports whether a card type belongs to an installed private
// integration.
func privateCard(reg *integration.Registry, cardType string) bool {
	id, _, ok := integration.SplitType(cardType)
	if !ok || reg == nil {
		return false
	}
	m, _, found := reg.Integration(id)
	return found && m.Private
}
