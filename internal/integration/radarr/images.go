package radarr

import (
	"errors"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the posters of a queue or
// calendar card are the `movie-<id>` targets its last value references, each
// checked again. Other cards have none (ADR 0064 Decision 5).
func (Radarr) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != "radarr.queue" && card.Type != "radarr.calendar" {
		return nil
	}
	return arr.ImageTargets(last, "movie")
}

// ImageURL implements integration.Imager: Radarr's own resized poster under
// the connection's address (sub-path kept). The address is built from the
// checked id alone; no `url` or `remoteUrl` Radarr reports is used (ADR 0061
// Q5 = A).
func (Radarr) ImageURL(card integration.Card, target string) (*url.URL, error) {
	id, ok := arr.TargetID(target, "movie")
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
func (Radarr) ArtworkTarget(integration.Card, string) bool { return true }
