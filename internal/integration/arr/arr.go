// Package arr is the shared helper of the Servarr integrations (Sonarr M5d,
// Radarr and Lidarr M5e; ADR 0027): the connection spec with its texts, the
// connection test, and the health, queue and calendar requests mapped onto
// the `list` and `progress` views (ADR 0024). It is not an integration of
// its own: each app is a small package that builds on it.
//
// The API key is a connection secret the host injects as the `X-Api-Key`
// header (ADR 0023); this package never sees it. Only GET requests are sent.
package arr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// MaxBodyBytes caps every response: a queue page of 50 or a 30-day calendar
// with the embedded series stays well below it.
const MaxBodyBytes = 4 << 20

// API roots of the apps (ADR 0027).
const (
	APIv3 = "api/v3" // Sonarr, Radarr
	APIv1 = "api/v1" // Lidarr, Prowlarr
)

// Connection is the connection spec every Servarr app uses: the address
// (with its optional URL Base sub-path) and the API key in `X-Api-Key`. Its
// label keys are the ones ConnectionI18n fills.
func Connection() *integration.ConnectionSpec {
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "key", HelpKey: "keyHelp",
			In: integration.SecretInHeader, Name: "X-Api-Key",
		},
	}
}

// ConnectionI18n returns the en and es texts of Connection's keys plus
// "server" (the card's connection field) for app (e.g. "Sonarr"); example
// is an address to show, e.g. "http://192.168.1.10:8989". The app adds its
// card texts to the returned maps.
func ConnectionI18n(app, example string) map[string]map[string]string {
	return map[string]map[string]string{
		"en": {
			"connection": app + " server",
			"server":     app + " server",
			"url":        "Server address",
			"urlHelp":    "The address you open " + app + " at, e.g. " + example + ", including its URL Base if you set one (e.g. https://example.com/" + strings.ToLower(app) + ").",
			"key":        "API key",
			"keyHelp":    "In " + app + ": Settings → General → Security → API Key. It does not expire; it has full rights in " + app + ", but NaviDock only reads.",
		},
		"es": {
			"connection": "Servidor " + app,
			"server":     "Servidor " + app,
			"url":        "Dirección del servidor",
			"urlHelp":    "La dirección con la que abres " + app + ", p. ej. " + example + ", con su URL Base si la configuraste (p. ej. https://example.com/" + strings.ToLower(app) + ").",
			"key":        "Clave de la API",
			"keyHelp":    "En " + app + ": Settings → General → Security → API Key. No caduca; tiene todos los permisos en " + app + ", pero NaviDock solo lee.",
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// BaseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (the app's URL Base) is kept.
func BaseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, errors.New("no connection")
	}
	var o connOptions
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

// Client reads one app: Base from BaseURL, API one of APIv3 and APIv1.
type Client struct {
	Env  integration.Env
	Base *url.URL
	API  string
}

// NewClient builds the client of a card's connection; a connection that
// cannot be read is not_configured.
func NewClient(conn *integration.Connection, env integration.Env, api string) (Client, error) {
	base, err := BaseURL(conn)
	if err != nil {
		return Client{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	return Client{Env: env, Base: base, API: api}, nil
}

// Get asks for <base>/<api>/<path>?<query> as JSON and returns the body of
// a 2xx answer, read with at most MaxBodyBytes.
func (c Client) Get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	u := c.Base.JoinPath(append(strings.Split(c.API, "/"), strings.Split(path, "/")...)...)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	return integration.ReadBody(resp, MaxBodyBytes)
}

// TestStatus implements a ConnectionTester for an app: GET <api>/system/status,
// cheap and refused without a valid key. Only a JSON object is accepted, so
// a login page or another service answering 200 fails.
func TestStatus(ctx context.Context, conn integration.Connection, env integration.Env, api string) error {
	c, err := NewClient(&conn, env, api)
	if err != nil {
		return err
	}
	body, err := c.Get(ctx, "system/status", nil)
	if err != nil {
		return err
	}
	var status map[string]json.RawMessage
	if err := json.Unmarshal(body, &status); err != nil || status == nil {
		return Invalid(errors.Join(err, errors.New("system status is not an object")))
	}
	return nil
}

// Invalid wraps err as an invalid_response error.
func Invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// Value marshals data into a Value with an optional stat; for apps that
// parse their own answers (Bazarr).
func Value(data any, stat *integration.Stat) (integration.Value, error) {
	return value(data, stat)
}

// value marshals data into a Value with an optional count stat.
func value(data any, stat *integration.Stat) (integration.Value, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw, Stat: stat}, nil
}
