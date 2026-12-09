// Package portainer is the built-in "Portainer" integration (M14e1): the
// Docker environments of a Portainer server and the containers of one of
// them, read with GET requests. The access token is a connection secret the
// host injects as the `X-API-Key` header (ADR 0023); this package never sees
// it. Container lists come through Portainer's Docker proxy and are read by
// internal/integration/dockerapi.
package portainer

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dockerapi"
)

const (
	maxBodyBytes = 4 << 20
	maxRows      = 50
	maxEnvID     = 1<<31 - 1
)

// Portainer implements integration.Integration and ConnectionTester.
type Portainer struct{}

// New returns the Portainer integration.
func New() Portainer { return Portainer{} }

// Manifest implements integration.Integration.
func (Portainer) Manifest() integration.Manifest {
	one, most := 1, maxEnvID
	return integration.Manifest{
		ID: "portainer", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "X-API-Key",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "portainer.environments", LabelKey: "environments", View: "status", Stat: true,
				TTL: time.Minute, W: 2, H: 2,
				Fields: []integration.Field{
					{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "environmentsHelp", Required: true},
				},
			},
			{
				Type: "portainer.containers", LabelKey: "containers", View: "status", Stat: true,
				TTL: time.Minute, W: 2, H: 3,
				Fields: []integration.Field{
					{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "containersHelp", Required: true},
					{Key: "environment", Type: integration.FieldNumber, LabelKey: "environment", HelpKey: "environmentHelp", Required: true, Min: &one, Max: &most},
					{Key: "show", Type: integration.FieldSelect, LabelKey: "show",
						Default: json.RawMessage(`"all"`),
						Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "running", LabelKey: "showRunning"}}},
				},
			},
		},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Portainer server",
				"url":        "Server address",
				"urlHelp":    "The address you open Portainer at, e.g. https://portainer.lan:9443. Keep the path if Portainer runs under one.",
				"key":        "Access token",
				"keyHelp": "In Portainer: My account → Access tokens → Add access token, and copy it when it is shown (it appears once). " +
					"The token acts with the rights of the user who created it, and Portainer CE has no read-only role: NaviDock only reads, but a token with more rights can do more if it leaks, so create it for a user that can only see what you want on the board. " +
					"Portainer uses a self-signed certificate by default: allow it in this connection.",
				"server":           "Server",
				"environments":     "Portainer: environments",
				"environmentsHelp": "Shows every Docker environment with its state and a link to it in Portainer; the stat is up/total.",
				"containers":       "Portainer: containers",
				"containersHelp": "Shows the Docker containers of one environment with their state, running ones counted in the stat (running/total), each linked to its page in Portainer. " +
					"With login on and Allow actions ticked on the connection, signed-in users can also start, stop and restart them.",
				"environment":     "Environment number",
				"environmentHelp": "The number of the environment: open it in Portainer and read it from the address bar (…/#!/2/docker/dashboard is environment 2).",
				"show":            "Show",
				"showAll":         "All containers",
				"showRunning":     "Only running",
			},
			"es": {
				"connection": "Servidor Portainer",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección con la que abres Portainer, p. ej. https://portainer.lan:9443. Conserva la ruta si Portainer funciona bajo una.",
				"key":        "Token de acceso",
				"keyHelp": "En Portainer: My account → Access tokens → Add access token, y cópialo cuando se muestre (aparece una sola vez). " +
					"El token actúa con los permisos del usuario que lo creó, y Portainer CE no tiene un rol de solo lectura: NaviDock solo lee, pero un token con más permisos puede hacer más si se filtra, así que créalo con un usuario que solo vea lo que quieres en el tablero. " +
					"Portainer usa un certificado autofirmado por defecto: permítelo en esta conexión.",
				"server":           "Servidor",
				"environments":     "Portainer: entornos",
				"environmentsHelp": "Muestra cada entorno Docker con su estado y un enlace a él en Portainer; la estadística es activos/total.",
				"containers":       "Portainer: contenedores",
				"containersHelp": "Muestra los contenedores Docker de un entorno con su estado; la estadística cuenta los que están en marcha (en marcha/total) y cada uno enlaza a su página en Portainer. " +
					"Con el acceso activado y «Permitir acciones» marcado en la conexión, los usuarios con sesión también pueden iniciarlos, pararlos y reiniciarlos.",
				"environment":     "Número de entorno",
				"environmentHelp": "El número del entorno: ábrelo en Portainer y léelo en la barra de direcciones (…/#!/2/docker/dashboard es el entorno 2).",
				"show":            "Mostrar",
				"showAll":         "Todos los contenedores",
				"showRunning":     "Solo en marcha",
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

// uiLink is a Portainer web UI address: the connection URL plus the
// `#!/<environment>/docker/<rest>` route. Only integers and checked hex ids
// reach it.
func uiLink(base *url.URL, env int, rest string) string {
	u := *base
	u.Path, u.RawPath = strings.TrimRight(u.Path, "/")+"/", ""
	u.Fragment, u.RawFragment = "!/"+strconv.Itoa(env)+"/docker/"+rest, ""
	return u.String()
}

type containersOptions struct {
	Environment int    `json:"environment"`
	Show        string `json:"show"`
}

// Fetch implements integration.Integration.
func (Portainer) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "portainer.environments":
		body, err := get(ctx, env, base, endpointsQuery, []string{"api", "endpoints"})
		if err != nil {
			return integration.Value{}, err
		}
		return environmentsValue(body, base)
	case "portainer.containers":
		var o containersOptions
		if err := json.Unmarshal(card.Options, &o); err != nil || o.Environment < 1 || o.Environment > maxEnvID {
			if err == nil {
				err = errors.New("environment out of range")
			}
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
		}
		q := url.Values{"all": {"true"}}
		if o.Show == dockerapi.ShowRunning {
			q.Set("all", "false")
		}
		body, err := get(ctx, env, base, q, []string{"api", "endpoints", strconv.Itoa(o.Environment), "docker", "containers", "json"})
		if err != nil {
			return integration.Value{}, err
		}
		return containersValue(body, base, o)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: the environment
// list, refused without a valid token.
func (Portainer) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base, endpointsQuery, []string{"api", "endpoints"})
	if err != nil {
		return err
	}
	_, err = parseEnvironments(body)
	return err
}

// get requests {base}/{path} and returns the body.
func get(ctx context.Context, env integration.Env, base *url.URL, q url.Values, path []string) ([]byte, error) {
	u := base.JoinPath(path...)
	if q != nil {
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

type environment struct {
	ID     int    `json:"Id"`
	Name   string `json:"Name"`
	Type   int    `json:"Type"`
	Status int    `json:"Status"`
}

// parseEnvironments reads the `GET /api/endpoints` array.
func parseEnvironments(body []byte) ([]environment, error) {
	var list []environment
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, invalid(err)
	}
	if list == nil {
		return nil, invalid(errors.New("not an array"))
	}
	return list, nil
}

// dockerType says whether an environment type is one the Docker proxy
// serves: 1 Docker, 2 Agent, 4 Edge agent. Kubernetes and Azure ones are
// left out (M14e1 scope).
func dockerType(t int) bool { return t == 1 || t == 2 || t == 4 }

// environmentState maps Portainer's status: 1 up, 2 down; anything else
// is not known to be documented and shows as unknown.
func environmentState(s int) string {
	switch s {
	case 1:
		return "ok"
	case 2:
		return "error"
	}
	return "unknown"
}

// endpointsQuery leaves the (large) Docker snapshots out of the environment
// list; the cards do not read them.
var endpointsQuery = url.Values{"excludeSnapshots": {"true"}}

func environmentsValue(body []byte, base *url.URL) (integration.Value, error) {
	list, err := parseEnvironments(body)
	if err != nil {
		return integration.Value{}, err
	}
	rows := []integration.StatusRow{}
	up := 0
	for _, e := range list {
		name := strings.TrimSpace(e.Name)
		if !dockerType(e.Type) || e.ID < 1 || name == "" {
			continue
		}
		state := environmentState(e.Status)
		if state == "ok" {
			up++
		}
		rows = append(rows, integration.StatusRow{Name: name, State: state, URL: uiLink(base, e.ID, "dashboard")})
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	total := len(rows)
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	return statusValue(base.Hostname(), rows, countStat(up, total, base.Hostname()))
}

func containersValue(body []byte, base *url.URL, o containersOptions) (integration.Value, error) {
	rows, running, total, err := dockerapi.Rows(body, o.Show)
	if err != nil {
		return integration.Value{}, invalid(err)
	}
	for i := range rows {
		rows[i].URL = uiLink(base, o.Environment, "containers/"+rows[i].ID) // the id stays: the action target (M17e)
	}
	return statusValue(base.Hostname(), rows, countStat(running, total, base.Hostname()))
}

func countStat(a, b int, host string) *integration.Stat {
	return &integration.Stat{Value: strconv.Itoa(a) + "/" + strconv.Itoa(b), Label: host}
}

// statusValue wraps rows in the card's data with its summary row: the
// server's host name, `error` when rows exist and none is ok or running.
func statusValue(host string, rows []integration.StatusRow, stat *integration.Stat) (integration.Value, error) {
	state := "ok"
	if len(rows) > 0 {
		state = "error"
		for _, r := range rows {
			if r.State == "ok" || r.State == "running" {
				state = "ok"
				break
			}
		}
	}
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: host, State: state}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: stat}, nil
}
