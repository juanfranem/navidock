// Package frigate is the built-in "Frigate" integration: the latest
// detections of a Frigate NVR (M6c, ADR 0045) with their thumbnails, and the
// latest snapshot of a camera (M6d, ADR 0047), images served by the host's
// card image route, and the frame rate of each camera and the inference speed
// of each detector (M13d2). Frigate's
// port 5000 needs no login; on port 8971 or behind a proxy an optional
// bearer token is a connection secret the host injects (ADR 0033 Q4 = B).
// The integration is private: guests never see its cards (Q7 = B).
package frigate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxFilters   = 10
	maxNameBytes = 64
	maxBodyBytes = 1 << 20
	// eventCap is how many events one fetch asks for; the stat shows
	// "100+" when Frigate returns that many.
	eventCap     = 100
	defaultLimit = 10
	maxLimit     = 20
	window       = 24 * time.Hour
)

var (
	// cameraName is what Frigate accepts as a camera name in its config.
	cameraName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// labelName is a model label: words of letters, digits, "_" and "-"
	// separated by single spaces ("traffic light"); never a comma.
	labelName = regexp.MustCompile(`^[A-Za-z0-9_-]+( [A-Za-z0-9_-]+)*$`)
)

// Frigate implements integration.Integration, OptionsValidator,
// ConnectionTester and Imager.
type Frigate struct{}

// New returns the Frigate integration.
func New() Frigate { return Frigate{} }

// Manifest implements integration.Integration.
func (Frigate) Manifest() integration.Manifest {
	one, twenty := 1, maxLimit
	return integration.Manifest{
		ID: "frigate", Version: "1.2.0", Contract: integration.ContractVersion, Category: integration.CategoryHome,
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "access", HelpKey: "accessHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			// LAN service without quotas (ADR 0032); events are not by the second.
			Type: "frigate.events", LabelKey: "events", View: "list", Stat: true,
			TTL: time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
				{Key: "cameras", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxFilters,
					MaxLength: maxNameBytes, LabelKey: "cameras", HelpKey: "camerasHelp"},
				{Key: "labels", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxFilters,
					MaxLength: maxNameBytes, LabelKey: "labels", HelpKey: "labelsHelp"},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &twenty,
					Default: json.RawMessage(fmt.Sprint(defaultLimit))},
			},
		}, {
			// The value only names the camera; the image is fetched by the
			// image route on every refresh (ADR 0047).
			Type: cameraType, LabelKey: "cameraCard", View: "image",
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
				{Key: "camera", Type: integration.FieldText, LabelKey: "camera", HelpKey: "cameraHelp",
					Required: true, MaxLength: maxNameBytes},
			},
		}, {
			// One GET /api/stats per refresh; frame rates move, but not by the second.
			Type: statsType, LabelKey: "statsCard", View: "entities", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "instance", Required: true},
			},
		}},
		I18n: texts(),
	}
}

type options struct {
	Camera  string   `json:"camera"`
	Cameras []string `json:"cameras"`
	Labels  []string `json:"labels"`
	Limit   int      `json:"limit"`
}

// ValidateOptions implements integration.OptionsValidator: cameras and
// labels must be names Frigate could use, so they go into the query as is.
func (Frigate) ValidateOptions(cardType string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	if cardType == statsType {
		return nil // only the connection
	}
	if cardType == cameraType {
		// The camera is also the image target (ADR 0047), which must start
		// with a letter or digit.
		if !cameraName.MatchString(o.Camera) || !integration.ImageTargetPattern.MatchString(o.Camera) {
			return []integration.Problem{{Path: path + ".camera", Code: "invalid_format"}}
		}
		return nil
	}
	var problems []integration.Problem
	for i, c := range o.Cameras {
		if !cameraName.MatchString(c) {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.cameras[%d]", path, i), Code: "invalid_format"})
		}
	}
	for i, l := range o.Labels {
		if len(l) > maxNameBytes || !labelName.MatchString(l) {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.labels[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (Frigate behind a reverse proxy) is kept.
func baseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, errors.New("no connection")
	}
	var o struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, err
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("not an http(s) URL")
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration: one GET /api/events for the
// last 24 hours (ADR 0045). The list shows the newest `limit` events, the
// stat how many there were.
func (f Frigate) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if err != nil || berr != nil || len(f.ValidateOptions(card.Type, card.Options, "options")) > 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	switch card.Type {
	case cameraType:
		return cameraValue(o.Camera)
	case statsType:
		return fetchStats(ctx, base, env)
	}
	limit := o.Limit
	if limit < 1 || limit > maxLimit {
		limit = defaultLimit
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	q := url.Values{}
	q.Set("after", fmt.Sprint(now().Add(-window).Unix()))
	q.Set("include_thumbnails", "0")
	q.Set("limit", fmt.Sprint(eventCap))
	if len(o.Cameras) > 0 {
		q.Set("cameras", strings.Join(o.Cameras, ","))
	}
	if len(o.Labels) > 0 {
		q.Set("labels", strings.Join(o.Labels, ","))
	}
	u := base.JoinPath("api", "events")
	u.RawQuery = q.Encode()
	events, err := getEvents(ctx, env, u.String())
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(listData(events, limit))
	if err != nil {
		return integration.Value{}, err
	}
	n := fmt.Sprint(len(events))
	if len(events) >= eventCap {
		n = fmt.Sprintf("%d+", eventCap)
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: n}}, nil
}

// TestConnection implements integration.ConnectionTester: GET
// /api/events?limit=1, which needs a login on port 8971 (unlike the public
// /api/version), and must answer a JSON array.
func (Frigate) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	u := base.JoinPath("api", "events")
	u.RawQuery = url.Values{"limit": {"1"}, "include_thumbnails": {"0"}}.Encode()
	_, err = getEvents(ctx, env, u.String())
	return err
}

// getEvents asks for u and decodes the event array.
func getEvents(ctx context.Context, env integration.Env, u string) ([]event, error) {
	body, err := getJSON(ctx, env, u)
	if err != nil {
		return nil, err
	}
	return parseEvents(body)
}

// getJSON GETs u and returns the body (at most maxBodyBytes) of a 2xx answer.
func getJSON(ctx context.Context, env integration.Env, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}
