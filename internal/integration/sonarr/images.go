package sonarr

import (
	"errors"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the posters of a queue or
// calendar card are the `series-<id>` targets its last value references, each
// checked again. Other cards have none (ADR 0064 Decision 5).
func (Sonarr) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != "sonarr.queue" && card.Type != "sonarr.calendar" {
		return nil
	}
	return arr.ImageTargets(last, "series")
}

// ImageURL implements integration.Imager: Sonarr's own resized poster under
// the connection's address (sub-path kept). The address is built from the
// checked id alone; no `url` or `remoteUrl` Sonarr reports is used (ADR 0061
// Q5 = A).
func (Sonarr) ImageURL(card integration.Card, target string) (*url.URL, error) {
	id, ok := arr.TargetID(target, "series")
	if !ok {
		return nil, errBadTarget
	}
	base, err := arr.BaseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	return arr.MediaCoverURL(base, arr.APIv3, "mediacover", id, "poster-500.jpg"), nil
}

// ArtworkTarget implements integration.ArtworkImager: every poster is artwork,
// kept for an hour (ADR 0064 Decision 6).
func (Sonarr) ArtworkTarget(integration.Card, string) bool { return true }
