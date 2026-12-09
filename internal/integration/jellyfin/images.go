package jellyfin

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxCoverHeight and coverQuality ask Jellyfin for covers sized for a tile,
// never the original (ADR 0064 Decision 5).
const (
	maxCoverHeight = "360"
	coverQuality   = "85"
)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the covers of a "recently added
// (covers)" or "now playing" card are the targets its last value references,
// each checked again. Other cards have none (ADR 0064 Decision 5).
func (Jellyfin) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != "jellyfin.latest-posters" && card.Type != "jellyfin.now-playing" || last == nil {
		return nil
	}
	var d struct {
		Items []struct {
			Image string `json:"image"`
		} `json:"items"`
	}
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, it := range d.Items {
		if id, ok := strings.CutPrefix(it.Image, imageRef); ok && imageTarget.MatchString(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ImageURL implements integration.Imager: GET /Items/{id}/Images/Primary,
// resized by Jellyfin, under the connection's address (sub-path kept). The
// address is built from the checked target alone; no URL Jellyfin reports is
// used.
func (Jellyfin) ImageURL(card integration.Card, target string) (*url.URL, error) {
	if !imageTarget.MatchString(target) {
		return nil, errBadTarget
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	u := base.JoinPath("Items", target, "Images", "Primary")
	u.RawQuery = url.Values{"maxHeight": {maxCoverHeight}, "quality": {coverQuality}}.Encode()
	return u, nil
}

// ArtworkTarget implements integration.ArtworkImager: every cover is artwork,
// kept for an hour (ADR 0064 Decision 6).
func (Jellyfin) ArtworkTarget(integration.Card, string) bool { return true }
