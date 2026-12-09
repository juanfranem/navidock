package lidarr

import (
	"errors"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the covers of a queue or
// calendar card are the `album-<id>` targets its last value references, each
// checked again. Other cards have none (ADR 0064 Decision 5).
func (Lidarr) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != "lidarr.queue" && card.Type != "lidarr.calendar" {
		return nil
	}
	return arr.ImageTargets(last, "album")
}

// ImageURL implements integration.Imager: Lidarr's own resized album cover
// under the connection's address (sub-path kept). The address is built from
// the checked id alone; no `url` or `remoteUrl` Lidarr reports is used (ADR
// 0061 Q5 = A).
func (Lidarr) ImageURL(card integration.Card, target string) (*url.URL, error) {
	id, ok := arr.TargetID(target, "album")
	if !ok {
		return nil, errBadTarget
	}
	base, err := arr.BaseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	return arr.MediaCoverURL(base, arr.APIv1, "mediacover", "album", id, "cover-500.jpg"), nil
}

// ArtworkTarget implements integration.ArtworkImager: every cover is artwork,
// kept for an hour (ADR 0064 Decision 6).
func (Lidarr) ArtworkTarget(integration.Card, string) bool { return true }
