// Package dnsstats is the small piece Pi-hole and AdGuard Home share with the
// merged DNS card (M18b, ADR 0072): what one DNS server answered today. It is
// a helper, not an integration.
package dnsstats

import "math"

// Snapshot is the totals of one DNS server.
type Snapshot struct {
	Queries, Blocked int64
	// Share is the blocked share in percent with one decimal; 0 with no queries.
	Share float64
	// URL is the server's own web interface, for the card row's link.
	URL string
}

// ShareOf is blocked over queries in percent with one decimal; 0 with no
// queries.
func ShareOf(queries, blocked int64) float64 {
	if queries <= 0 {
		return 0
	}
	return math.Round(float64(blocked)/float64(queries)*1000) / 10
}
