package frigate

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	statsType = "frigate.stats"

	maxStatCameras   = 40
	maxStatDetectors = 10
	// maxStatNumber keeps a made-up figure from filling the row (ADR 0068
	// uses the same bound for numbers).
	maxStatNumber = 1e15
)

// fetchStats reads GET /api/stats (M13d2): for each camera its frame rate, for
// each detector its inference speed. For a role limited to some cameras Frigate
// answers with those cameras only; nothing else of the answer is used.
func fetchStats(ctx context.Context, base *url.URL, env integration.Env) (integration.Value, error) {
	body, err := getJSON(ctx, env, base.JoinPath("api", "stats").String())
	if err != nil {
		return integration.Value{}, err
	}
	return statsValue(body)
}

var errNoCameras = errors.New("stats: no cameras object, or nothing to show")

// statsBody is the part of Frigate's /api/stats the card reads. Values stay
// raw so that one odd field only costs its own row.
type statsBody struct {
	Cameras   map[string]json.RawMessage `json:"cameras"`
	Detectors map[string]json.RawMessage `json:"detectors"`
}

// number reads the member key of the JSON object raw as a finite, non-negative
// number below maxStatNumber; anything else (text, null, a missing key, raw
// not an object) is not a number.
func number(raw json.RawMessage, key string) (float64, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return 0, false
	}
	var v *float64
	if json.Unmarshal(obj[key], &v) != nil || v == nil || *v < 0 || *v >= maxStatNumber {
		return 0, false
	}
	return *v, true
}

func formatNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// statsValue maps the answer of /api/stats onto `entities` rows.
func statsValue(body []byte) (integration.Value, error) {
	var s statsBody
	if err := json.Unmarshal(body, &s); err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
	}
	if s.Cameras == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidResponse, Err: errNoCameras}
	}
	var rows []integration.Entity
	live := 0
	for _, name := range slices.Sorted(maps.Keys(s.Cameras)) {
		fps, ok := number(s.Cameras[name], "camera_fps")
		if ok && fps > 0 {
			live++
		}
		if n := strings.TrimSpace(name); n == "" || len(rows) >= maxStatCameras {
			continue
		}
		row := integration.Entity{ID: "camera." + name, Name: name, Status: "unavailable", Kind: "sensor", Icon: "camera"}
		if ok && fps > 0 {
			row.Status, row.State, row.Unit = "ok", formatNumber(fps), "fps"
		}
		rows = append(rows, row)
	}
	detectors := 0
	for _, name := range slices.Sorted(maps.Keys(s.Detectors)) {
		if strings.TrimSpace(name) == "" || detectors >= maxStatDetectors {
			continue
		}
		detectors++
		row := integration.Entity{ID: "detector." + name, Name: name, Status: "ok", Kind: "sensor", Icon: "generic"}
		if ms, ok := number(s.Detectors[name], "inference_speed"); ok {
			row.State, row.Unit = formatNumber(ms), "ms"
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidResponse, Err: errNoCameras}
	}
	data, err := json.Marshal(integration.EntitiesData{Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(live) + "/" + strconv.Itoa(len(s.Cameras))}}, nil
}
