// Package unraid is the built-in "Unraid" integration (M7b): the array and
// its disks of an Unraid server, read through the Unraid GraphQL API with
// constant read-only queries (ADR 0041). The API key is a connection secret
// the host injects as the `x-api-key` header (ADR 0023); this package never
// sees it.
package unraid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const maxBodyBytes = 1 << 20

// The only requests this package sends: constant read queries, no user text
// and no variables (ADR 0041).
const (
	arrayQuery = `query { array { state capacity { kilobytes { free used total } } ` +
		`parities { name status temp fsSize fsUsed } ` +
		`disks { name status temp fsSize fsUsed } ` +
		`caches { name status temp fsSize fsUsed } } ` +
		`info { os { hostname } } }`
	testQuery = `query { info { os { hostname } } }`
)

// Unraid implements integration.Integration and ConnectionTester.
type Unraid struct{}

// New returns the Unraid integration.
func New() Unraid { return Unraid{} }

// keyCommand creates the least-privilege key the help text recommends
// (M7 Q3 = A); NaviDock accepts any key and does not check its rights.
const keyCommand = `unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"`

// Manifest implements integration.Integration.
func (Unraid) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "unraid", Version: "1.0.0", Contract: integration.ContractVersion,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "x-api-key",
			},
		},
		Cards: []integration.CardSpec{{
			// 60 s (ADR 0041); the registry raises it to its floor (ADR 0026).
			Type: "unraid.array", LabelKey: "array", View: "status", Stat: true,
			TTL: time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "cardHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Unraid server",
				"url":        "Server address",
				"urlHelp":    "The address your browser ends at when you open the Unraid web UI, e.g. https://tower.local or https://192-168-1-10.<hash>.myunraid.net. Needs Unraid 7.2 or later (or the Unraid Connect plugin).",
				"key":        "API key",
				"keyHelp": "Create a read-only key: in the Unraid terminal run " + keyCommand +
					" — or in the web UI: Settings → Management Access → API Keys → Create, name it navidock and give it read access (READ_ANY) to Array, Disk, Docker, VMs and Info only. NaviDock only reads, but it accepts any key: a key with more rights can do more if it leaks.",
				"array":    "Unraid: array",
				"server":   "Unraid server",
				"cardHelp": "Shows the array state, its used space and every parity, data and cache disk with its state, used space and temperature.",
			},
			"es": {
				"connection": "Servidor Unraid",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección en la que acaba tu navegador al abrir la interfaz web de Unraid, p. ej. https://tower.local o https://192-168-1-10.<hash>.myunraid.net. Necesita Unraid 7.2 o posterior (o el plugin Unraid Connect).",
				"key":        "Clave de la API",
				"keyHelp": "Crea una clave de solo lectura: en el terminal de Unraid ejecuta " + keyCommand +
					" — o en la interfaz web: Settings → Management Access → API Keys → Create, llámala navidock y dale solo lectura (READ_ANY) de Array, Disk, Docker, VMs e Info. NaviDock solo lee, pero acepta cualquier clave: una clave con más permisos puede hacer más si se filtra.",
				"array":    "Unraid: array",
				"server":   "Servidor Unraid",
				"cardHelp": "Muestra el estado del array, su espacio usado y cada disco de paridad, datos y caché con su estado, espacio usado y temperatura.",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path is kept.
func baseURL(c *integration.Connection) (*url.URL, error) {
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

// Fetch implements integration.Integration: the array and its disks.
func (Unraid) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var data arrayData
	if err := query(ctx, env, base, arrayQuery, &data, func() bool { return data.Array != nil }); err != nil {
		return integration.Value{}, err
	}
	host := base.Hostname()
	if data.Info != nil && data.Info.OS != nil && strings.TrimSpace(data.Info.OS.Hostname) != "" {
		host = data.Info.OS.Hostname
	}
	return arrayValue(*data.Array, host)
}

// TestConnection implements integration.ConnectionTester: the cheapest
// query, refused without a valid key.
func (Unraid) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var data struct {
		Info *json.RawMessage `json:"info"`
	}
	return query(ctx, env, base, testQuery, &data, func() bool { return data.Info != nil && string(*data.Info) != "null" })
}

type gqlError struct {
	Message    string `json:"message"`
	Extensions struct {
		Code string `json:"code"`
	} `json:"extensions"`
}

// unauthorized reports a GraphQL error that means the key was refused.
func (e gqlError) unauthorized() bool {
	switch e.Extensions.Code {
	case "UNAUTHENTICATED", "FORBIDDEN":
		return true
	}
	m := strings.ToLower(e.Message)
	return strings.Contains(m, "unauthorized") || strings.Contains(m, "forbidden")
}

// query POSTs q to {base}/graphql and decodes the answer's data into out.
// usable says whether out holds what the caller needs: when it does,
// GraphQL errors next to it (a part refused or disabled) are ignored;
// when it does not, they decide the error code (ADR 0041).
func query(ctx context.Context, env integration.Env, base *url.URL, q string, out any, usable func() bool) error {
	body, err := json.Marshal(map[string]string{"query": q})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("graphql").String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return serr
	}
	raw, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return err
	}
	var r struct {
		Data   json.RawMessage `json:"data"`
		Errors []gqlError      `json:"errors"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return invalid(err)
	}
	if len(r.Data) > 0 && string(r.Data) != "null" {
		if err := json.Unmarshal(r.Data, out); err != nil {
			return invalid(err)
		}
	}
	if usable() {
		return nil
	}
	for _, e := range r.Errors {
		if e.unauthorized() {
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Err: errors.New(e.Message)}
		}
	}
	if len(r.Errors) > 0 {
		return invalid(errors.New(r.Errors[0].Message))
	}
	return invalid(errors.New("no data in the answer"))
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
