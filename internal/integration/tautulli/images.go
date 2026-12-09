package tautulli

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// imageTarget is what an image target looks like: `rk-<id>` for a poster
// (2:3), `rks-<id>` for a square cover, the id a rating key (ADR 0064).
var imageTarget = regexp.MustCompile(`^rks?-[1-9][0-9]{0,9}$`)

var errBadTarget = errors.New("bad image target")

// ImageTargets implements integration.Imager: the covers of an activity or
// recently added card are the targets its last value references, each
// checked again. History has none.
func (Tautulli) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type != typeActivity && card.Type != typeAdded || last == nil {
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

// ImageURL implements integration.Imager: pms_image_proxy for one rating
// key, resized by Tautulli, under the connection's address (sub-path kept).
// The address is built from the checked target alone: the `img` parameter is
// never sent, so Tautulli never fetches an address chosen from a response.
func (Tautulli) ImageURL(card integration.Card, target string) (*url.URL, error) {
	if !imageTarget.MatchString(target) {
		return nil, errBadTarget
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	kind, id, _ := strings.Cut(target, "-")
	q := url.Values{
		"cmd": {"pms_image_proxy"}, "rating_key": {id}, "img_format": {"jpg"},
		"width": {"240"}, "height": {"360"}, "fallback": {"poster"},
	}
	if kind == "rks" {
		q.Set("width", "300")
		q.Set("height", "300")
		q.Set("fallback", "cover")
	}
	u := base.JoinPath("api", "v2")
	u.RawQuery = q.Encode()
	return u, nil
}

// ArtworkTarget implements integration.ArtworkImager: every cover is artwork,
// kept for an hour (ADR 0064 Decision 6).
func (Tautulli) ArtworkTarget(integration.Card, string) bool { return true }
