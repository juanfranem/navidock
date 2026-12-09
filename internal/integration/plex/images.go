package plex

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the covers of a "recently
// added" or "now playing" card are the targets its last value references, each
// checked again. Other cards have none (ADR 0064 Decision 5).
func (Plex) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != "plex.latest" && card.Type != "plex.now-playing" || last == nil {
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
		if t, ok := strings.CutPrefix(it.Image, imageRef); ok && imageTarget.MatchString(t) && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// ImageURL implements integration.Imager: the server's own transcoder, under
// the connection's address (sub-path kept), resized for a tile. The address is
// built from the two numbers of the checked target alone; no path or address
// Plex reports is used. A plex.tv connection is blocked_address.
func (Plex) ImageURL(card integration.Card, target string) (*url.URL, error) {
	if !imageTarget.MatchString(target) {
		return nil, errBadTarget
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(target, "-")
	w, h := "240", "360"
	if parts[0] == "s" {
		w, h = "300", "300"
	}
	u := base.JoinPath("photo", ":", "transcode")
	u.RawQuery = url.Values{
		"url":     {"/library/metadata/" + parts[1] + "/thumb/" + parts[2]},
		"width":   {w},
		"height":  {h},
		"minSize": {"1"},
		"upscale": {"1"},
	}.Encode()
	return u, nil
}

// ArtworkTarget implements integration.ArtworkImager: every cover is artwork,
// kept for an hour (ADR 0064 Decision 6).
func (Plex) ArtworkTarget(integration.Card, string) bool { return true }
