package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	cameraType = "homeassistant.camera"
	// maxCameraEntity is the longest entity id a camera card takes (bytes); it
	// is also what an image target may be (integration.ImageTargetPattern).
	maxCameraEntity = 64
	// Snapshot size asked from Home Assistant: HA scales a JPEG when it gets
	// both (best effort); 854x480 matches ADR 0047/0048's height of 480.
	snapshotWidth, snapshotHeight = "854", "480"
)

// cameraEntity is a camera entity id; it is always a valid image target.
var cameraEntity = regexp.MustCompile(`^camera\.[a-z0-9_]+$`)

var errBadTarget = errors.New("bad image target")

// cameraSpec is the "Home Assistant camera" card type (M13a1, ADR 0065): one
// camera entity's snapshot, for signed-in users only (ADR 0061 Q6 = A).
func cameraSpec() integration.CardSpec {
	return integration.CardSpec{
		// The value only names the camera; the picture is the live part.
		Type: cameraType, LabelKey: "cameraCard", View: "image", Private: true,
		TTL: 10 * time.Minute, W: 2, H: 2,
		Fields: []integration.Field{
			{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
			{Key: "entity", Type: integration.FieldText, MaxLength: maxCameraEntity, LabelKey: "camera", HelpKey: "cameraHelp", Required: true},
		},
	}
}

type cameraOptions struct {
	Entity string `json:"entity"`
}

// savedCamera returns the card's saved camera entity, if it is one.
func savedCamera(card integration.Card) (string, bool) {
	var o cameraOptions
	if card.Type != cameraType || json.Unmarshal(card.Options, &o) != nil || !validCamera(o.Entity) {
		return "", false
	}
	return o.Entity, true
}

func validCamera(id string) bool { return len(id) <= maxCameraEntity && cameraEntity.MatchString(id) }

// validateCamera checks the saved entity of a camera card.
func validateCamera(raw json.RawMessage, path string) []integration.Problem {
	var o cameraOptions
	if json.Unmarshal(raw, &o) != nil || !validCamera(o.Entity) {
		return []integration.Problem{{Path: path + ".entity", Code: "invalid_format"}}
	}
	return nil
}

// fetchCamera reads the camera's state object, one request, and returns the
// image value: the target and its alternative text (ADR 0047). An
// unavailable camera still gives the value; the picture then fails.
func fetchCamera(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	entity, ok := savedCamera(card)
	base, err := baseURL(card.Connection)
	if !ok || err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, errors.New("camera card"))}
	}
	status, body, err := get(ctx, env, base.JoinPath("api", "states", entity).String())
	if err != nil {
		return integration.Value{}, err
	}
	if serr := integration.StatusError(status); serr != nil {
		return integration.Value{}, serr
	}
	so, err := parseState(body)
	if err != nil {
		return integration.Value{}, err
	}
	alt := so.Name
	if alt == "" {
		alt = entity
	}
	data, err := json.Marshal(struct {
		Target string `json:"target"`
		Alt    string `json:"alt"`
	}{entity, alt})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

// ImageTargets implements integration.Imager: a camera card has its saved
// camera entity and nothing else; no other card type has images (ADR 0061
// Q6). The last value is ignored.
func (HomeAssistant) ImageTargets(card integration.Card, _ *integration.Value) []string {
	if entity, ok := savedCamera(card); ok {
		return []string{entity}
	}
	return nil
}

// ImageURL implements integration.Imager: Home Assistant's
// GET /api/camera_proxy/<entity>, a snapshot and not the stream, scaled to
// 854x480 (HA does it for JPEG when both sizes are given), under the
// connection's address (sub-path kept).
func (HomeAssistant) ImageURL(card integration.Card, target string) (*url.URL, error) {
	entity, ok := savedCamera(card)
	if !ok || target != entity || !integration.ImageTargetPattern.MatchString(target) {
		return nil, fmt.Errorf("%w: %q", errBadTarget, target)
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return nil, err
	}
	u := base.JoinPath("api", "camera_proxy", entity)
	u.RawQuery = "width=" + snapshotWidth + "&height=" + snapshotHeight
	return u, nil
}
