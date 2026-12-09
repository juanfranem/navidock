// Package savedsecret is the lookup the fetcher and the server use to read a
// connection's saved secret: the store's entry plus the placement it was saved
// under (ADR 0063 Decision 3). The store itself is unchanged and does not hand
// the placement of one entry out, so it is derived here from what the store
// does say: the placements saved for the entry's integration and source.
package savedsecret

import (
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

// Source is an integration.SecretSource over a store.
type Source struct{ Store *secrets.Store }

// Secret returns the saved secret of connID with its In set: "address" when
// every secret saved for its integration and source was saved as an address,
// "" when none was, integration.SecretInAmbiguous when both kinds exist (then
// it is used as neither). A built-in address integration has no other kind, so
// the ambiguous case only follows a test or a manifest change.
func (s Source) Secret(connID string) (integration.Secret, bool) {
	sec, ok := s.Store.Secret(connID)
	if !ok {
		return sec, false
	}
	var addresses, others int
	for _, p := range s.Store.Placements(sec.Integration, sec.Source) {
		if p.In == integration.SecretInAddress {
			addresses++
		} else {
			others++
		}
	}
	switch {
	case addresses > 0 && others == 0:
		sec.In = integration.SecretInAddress
	case addresses > 0:
		sec.In = integration.SecretInAmbiguous
	}
	return sec, true
}
