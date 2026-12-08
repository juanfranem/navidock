package frigate

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	cameraType = "frigate.camera"
	eventsType = "frigate.events"
	// imageRef starts an item's card image reference (ADR 0047).
	imageRef = "card-image:"
	// snapshotHeight downscales snapshots (ADR 0033 Q6: height ≤ 720).
	snapshotHeight = "480"
)

var errBadTarget = errors.New("bad image target")

// cameraValue is the `image` value of a camera card: the camera names the
// image target and is its alternative text.
func cameraValue(camera string) (integration.Value, error) {
	data, err := json.Marshal(map[string]string{"target": camera, "alt": camera})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

// ImageTargets implements integration.Imager: a camera card has its saved
// camera; an events card the event ids referenced in its last value.
func (Frigate) ImageTargets(card integration.Card, last *integration.Value) []string {
	switch card.Type {
	case cameraType:
		var o options
		if json.Unmarshal(card.Options, &o) != nil || !cameraName.MatchString(o.Camera) {
			return nil
		}
		return []string{o.Camera}
	case eventsType:
		if last == nil {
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
		for _, it := range d.Items {
			if id, ok := strings.CutPrefix(it.Image, imageRef); ok && integration.ImageTargetPattern.MatchString(id) {
				out = append(out, id)
			}
		}
		return out
	}
	return nil
}

// LiveTarget implements integration.LiveImager (ADR 0048): only a camera
// card's snapshot changes; event thumbnails never do.
func (Frigate) LiveTarget(card integration.Card, _ string) bool {
	return card.Type == cameraType
}

// ImageURL implements integration.Imager, with Frigate's endpoints (OpenAPI
// docs/static/frigate-api.yaml): GET /api/{camera}/latest.jpg?height= for a
// camera, GET /api/events/{id}/thumbnail.jpg for an event, under the
// connection's address (sub-path kept).
func (Frigate) ImageURL(card integration.Card, target string) (*url.URL, error) {
	if !integration.ImageTargetPattern.MatchString(target) {
		return nil, errBadTarget
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	switch card.Type {
	case cameraType:
		if !cameraName.MatchString(target) {
			return nil, errBadTarget
		}
		u := base.JoinPath("api", target, "latest.jpg")
		u.RawQuery = url.Values{"height": {snapshotHeight}}.Encode()
		return u, nil
	case eventsType:
		return base.JoinPath("api", "events", target, "thumbnail.jpg"), nil
	}
	return nil, errBadTarget
}
