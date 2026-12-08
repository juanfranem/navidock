// Package unraid is the built-in "Unraid" integration (M7b, M7c, M7d): the
// array and its disks, the Docker containers and the VMs of an Unraid server,
// read through the Unraid GraphQL API with constant read-only queries (ADR
// 0041); containers and VMs can be started and stopped by signed-in users
// through constant mutations (ADR 0043). The API key is a connection secret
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

// The read requests: constant queries, no user text and no variables (ADR
// 0041). The only other requests are the mutations of actions.go.
const (
	arrayQuery = `query { array { state capacity { kilobytes { free used total } } ` +
		`parities { name status temp fsSize fsUsed } ` +
		`disks { name status temp fsSize fsUsed } ` +
		`caches { name status temp fsSize fsUsed } } ` +
		`info { os { hostname } } }`
	testQuery = `query { info { os { hostname } } }`
)

// Unraid implements integration.Integration, ConnectionTester and Actor.
type Unraid struct{}

// New returns the Unraid integration.
func New() Unraid { return Unraid{} }

// keyCommand creates the least-privilege read-only key the help text
// recommends (M7 Q3 = A); actions also need DOCKER/VMS UPDATE_ANY (M7 Q4).
// NaviDock accepts any key and does not check its rights.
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
		Cards: []integration.CardSpec{
			statusCard("unraid.array", "array", "cardHelp"),
			statusCard("unraid.docker", "docker", "dockerHelp"),
			statusCard("unraid.vms", "vms", "vmsHelp"),
		},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Unraid server",
				"url":        "Server address",
				"urlHelp":    "The address your browser ends at when you open the Unraid web UI, e.g. https://tower.local or https://192-168-1-10.<hash>.myunraid.net. Needs Unraid 7.2 or later (or the Unraid Connect plugin).",
				"key":        "API key",
				"keyHelp": "Create a read-only key: in the Unraid terminal run " + keyCommand +
					" — or in the web UI: Settings → Management Access → API Keys → Create, name it navidock and give it read access (READ_ANY) to Array, Disk, Docker, VMs and Info only. DOCKER:UPDATE_ANY and VMS:UPDATE_ANY (update access to Docker and VMs) are only needed for the Start and Stop buttons on containers and VMs, which only appear for signed-in users while login is on; keep the key read-only if you do not want them. NaviDock accepts any key: a key with more rights can do more if it leaks.",
				"array":      "Unraid: array",
				"server":     "Unraid server",
				"cardHelp":   "Shows the array state, its used space and every parity, data and cache disk with its state, used space and temperature.",
				"docker":     "Unraid: Docker containers",
				"dockerHelp": "Shows every Docker container with its state and a link to its web UI when it has one; the stat is running/total.",
				"vms":        "Unraid: virtual machines",
				"vmsHelp":    "Shows every virtual machine with its state; the stat is running/total.",
				// Shown under the stop confirmation (M7d).
				"unraid.docker.confirm.stop": "Docker gives the container 10 seconds to stop, then kills it.",
				"unraid.vms.confirm.stop":    "Unraid asks the VM to shut down and forces it off if it is still running after about 10 seconds.",
			},
			"es": {
				"connection": "Servidor Unraid",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección en la que acaba tu navegador al abrir la interfaz web de Unraid, p. ej. https://tower.local o https://192-168-1-10.<hash>.myunraid.net. Necesita Unraid 7.2 o posterior (o el plugin Unraid Connect).",
				"key":        "Clave de la API",
				"keyHelp": "Crea una clave de solo lectura: en el terminal de Unraid ejecuta " + keyCommand +
					" — o en la interfaz web: Settings → Management Access → API Keys → Create, llámala navidock y dale solo lectura (READ_ANY) de Array, Disk, Docker, VMs e Info. DOCKER:UPDATE_ANY y VMS:UPDATE_ANY (acceso de actualización a Docker y VMs) solo hacen falta para los botones Iniciar y Detener de contenedores y máquinas virtuales, que solo aparecen a usuarios con la sesión iniciada y con el inicio de sesión activado; deja la clave de solo lectura si no los quieres. NaviDock acepta cualquier clave: una clave con más permisos puede hacer más si se filtra.",
				"array":                      "Unraid: array",
				"server":                     "Servidor Unraid",
				"cardHelp":                   "Muestra el estado del array, su espacio usado y cada disco de paridad, datos y caché con su estado, espacio usado y temperatura.",
				"docker":                     "Unraid: contenedores Docker",
				"dockerHelp":                 "Muestra cada contenedor Docker con su estado y un enlace a su interfaz web si la tiene; la estadística es en marcha/total.",
				"vms":                        "Unraid: máquinas virtuales",
				"vmsHelp":                    "Muestra cada máquina virtual con su estado; la estadística es en marcha/total.",
				"unraid.docker.confirm.stop": "Docker da al contenedor 10 segundos para detenerse y después lo mata.",
				"unraid.vms.confirm.stop":    "Unraid pide a la máquina virtual que se apague y la fuerza a apagarse si sigue en marcha tras unos 10 segundos.",
			},
		},
	}
}

// statusCard is a `status` card reading one connection.
func statusCard(typ, label, help string) integration.CardSpec {
	return integration.CardSpec{
		// 60 s (ADR 0041); the registry raises it to its floor (ADR 0026).
		Type: typ, LabelKey: label, View: "status", Stat: true,
		TTL: time.Minute, W: 2, H: 3,
		Fields: []integration.Field{
			{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true},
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

// Fetch implements integration.Integration: the array and its disks, the
// Docker containers or the VMs, by card type.
func (Unraid) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "unraid.docker":
		return fetchDocker(ctx, env, base)
	case "unraid.vms":
		return fetchVMs(ctx, env, base)
	}
	var data arrayData
	if err := query(ctx, env, base, arrayQuery, &data, func() bool { return data.Array != nil }); err != nil {
		return integration.Value{}, err
	}
	return arrayValue(*data.Array, hostname(data.Info, base))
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
	errs, err := post(ctx, env, base, q, out)
	if err != nil {
		return err
	}
	if usable() {
		return nil
	}
	if err := keyRefused(errs); err != nil {
		return err
	}
	return noData(errs)
}

// post sends q to {base}/graphql, decodes the answer's data into out and
// returns its GraphQL errors; the error is for HTTP and decoding failures.
func post(ctx context.Context, env integration.Env, base *url.URL, q string, out any) ([]gqlError, error) {
	return postVars(ctx, env, base, q, nil, out)
}

// postVars is post with GraphQL variables (M7d mutations): values travel
// JSON-encoded next to the constant document, never inside it.
func postVars(ctx context.Context, env integration.Env, base *url.URL, q string, vars map[string]string, out any) ([]gqlError, error) {
	body, err := json.Marshal(struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables,omitempty"`
	}{q, vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("graphql").String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	raw, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data   json.RawMessage `json:"data"`
		Errors []gqlError      `json:"errors"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, invalid(err)
	}
	if len(r.Data) > 0 && string(r.Data) != "null" {
		if err := json.Unmarshal(r.Data, out); err != nil {
			return nil, invalid(err)
		}
	}
	return r.Errors, nil
}

// keyRefused is upstream_unauthorized when an error says the key was
// refused, else nil.
func keyRefused(errs []gqlError) error {
	for _, e := range errs {
		if e.unauthorized() {
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Err: errors.New(e.Message)}
		}
	}
	return nil
}

// noData is the invalid_response of an answer without the data asked for.
func noData(errs []gqlError) error {
	if len(errs) > 0 {
		return invalid(errors.New(errs[0].Message))
	}
	return invalid(errors.New("no data in the answer"))
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
