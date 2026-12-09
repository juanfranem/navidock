// Package docker is the built-in "Docker" integration (M14f): the containers
// of a Docker host, read through a Docker socket proxy the user runs (ADR 0061
// Q12). NaviDock never mounts or opens the Docker socket: the connection is an
// http(s) URL with no secret, and the only request this package ever sends is
// `GET /containers/json`. The container list is read by
// internal/integration/dockerapi.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dockerapi"
)

const (
	maxBodyBytes = 4 << 20
	// permContainers is the section of a socket proxy that allows
	// `GET /containers/json` (Tecnativa's `CONTAINERS=1`).
	permContainers = "CONTAINERS"
)

// Docker implements integration.Integration and ConnectionTester.
type Docker struct{}

// New returns the Docker integration.
func New() Docker { return Docker{} }

// Manifest implements integration.Integration.
func (Docker) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "docker", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			// No Secret: ADR 0061 Q12 = B, "no key".
		},
		Cards: []integration.CardSpec{{
			Type: "docker.containers", LabelKey: "containers", View: "status", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "proxy", HelpKey: "containersHelp", Required: true},
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show",
					Default: json.RawMessage(`"all"`),
					Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "running", LabelKey: "showRunning"}}},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Docker socket proxy",
				"url":        "Proxy address",
				"urlHelp": "The address of a Docker socket proxy you run, with only containers allowed and POST off " +
					"(for example Tecnativa's docker-socket-proxy with CONTAINERS=1). " +
					"Never the Docker socket or the Docker daemon's own port. " +
					"To start, stop and restart containers from the board keep POST=0 and add ALLOW_START=1, ALLOW_STOP=1 and ALLOW_RESTARTS=1 (the last also allows kill), in a proxy used by NaviDock alone. POST=1 also works but lets anything that reaches the proxy create and change containers.",
				"proxy":      "Proxy",
				"containers": "Docker: containers",
				"containersHelp": "Shows the Docker containers of a host with their state, running ones counted in the stat (running/total). " +
					"With login on, Allow actions ticked on the connection and the start/stop/restart permissions enabled on the proxy, signed-in users can also start, stop and restart them.",
				"show":        "Show",
				"showAll":     "All containers",
				"showRunning": "Only running",
			},
			"es": {
				"connection": "Proxy del socket de Docker",
				"url":        "Dirección del proxy",
				"urlHelp": "La dirección de un proxy del socket de Docker que ejecutas tú, con solo los contenedores permitidos y POST desactivado " +
					"(por ejemplo docker-socket-proxy de Tecnativa con CONTAINERS=1). " +
					"Nunca el socket de Docker ni el puerto propio del demonio de Docker. " +
					"Para iniciar, parar y reiniciar contenedores desde el tablero deja POST=0 y añade ALLOW_START=1, ALLOW_STOP=1 y ALLOW_RESTARTS=1 (el último también permite kill), en un proxy que use solo NaviDock. POST=1 también sirve, pero deja que cualquiera que llegue al proxy cree y modifique contenedores.",
				"proxy":      "Proxy",
				"containers": "Docker: contenedores",
				"containersHelp": "Muestra los contenedores Docker de un equipo con su estado; la estadística cuenta los que están en marcha (en marcha/total). " +
					"Con el acceso activado, «Permitir acciones» marcado en la conexión y los permisos de iniciar, parar y reiniciar activados en el proxy, los usuarios con sesión también pueden iniciarlos, pararlos y reiniciarlos.",
				"show":        "Mostrar",
				"showAll":     "Todos los contenedores",
				"showRunning": "Solo en marcha",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path is kept. Only http and https with a host are
// accepted, so a Unix socket (`unix://`, `/var/run/docker.sock`) can never be
// reached, and credentials in the address are refused so no Authorization
// header is ever sent.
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
	if u.User != nil {
		return nil, errors.New("credentials in the address are not accepted")
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

type containersOptions struct {
	Show string `json:"show"`
}

// Fetch implements integration.Integration.
func (Docker) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "docker.containers" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var o containersOptions
	if len(card.Options) > 0 {
		if err := json.Unmarshal(card.Options, &o); err != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
		}
	}
	q := url.Values{"all": {"true"}}
	if o.Show == dockerapi.ShowRunning {
		q.Set("all", "false")
	}
	body, err := list(ctx, env, base, q)
	if err != nil {
		return integration.Value{}, err
	}
	return containersValue(body, base.Hostname(), o.Show)
}

// TestConnection implements integration.ConnectionTester: one container
// listing cut to one entry. A proxy that refuses containers answers 403.
func (Docker) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := list(ctx, env, base, url.Values{"all": {"true"}, "limit": {"1"}})
	if err != nil {
		return err
	}
	if _, _, _, err := dockerapi.Rows(body, ""); err != nil {
		return invalid(err)
	}
	return nil
}

// list sends the one request this integration makes, `GET {base}/containers/json`,
// and returns the body. A 403 is a proxy that does not allow containers.
func list(ctx context.Context, env integration.Env, base *url.URL, q url.Values) ([]byte, error) {
	u := base.JoinPath("containers", "json")
	u.RawQuery = q.Encode()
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
	if resp.StatusCode == http.StatusForbidden {
		return nil, &integration.Error{
			Code: integration.CodeMissingPermission, Permission: permContainers, Status: resp.StatusCode,
			Err: errors.New("the proxy refused the containers section"),
		}
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// containersValue maps the answer onto the `status` view: rows from
// dockerapi, no links (a proxy has no web UI); each row keeps its container id
// as the target of start/stop/restart. The
// summary row is the proxy's host name, `error` when containers exist and
// none is running.
func containersValue(body []byte, host, show string) (integration.Value, error) {
	rows, running, total, err := dockerapi.Rows(body, show)
	if err != nil {
		return integration.Value{}, invalid(err)
	}
	for i := range rows {
		rows[i].URL = "" // the id stays: it is the action target (M17e), never shown
	}
	state := "ok"
	if total > 0 && running == 0 {
		state = "error"
	}
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: host, State: state}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(running) + "/" + strconv.Itoa(total), Label: host}}, nil
}
