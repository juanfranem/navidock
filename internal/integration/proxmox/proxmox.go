// Package proxmox is the built-in "Proxmox VE" integration (M14e1): the
// nodes and the virtual machines and containers of a Proxmox VE server, read
// with GET requests to its REST API (`/api2/json`). The API token is a
// connection secret the host injects as the whole `Authorization:
// PVEAPIToken=…` header value (ADR 0023); this package never sees it.
package proxmox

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
)

const maxBodyBytes = 2 << 20

// Privileges a card names when the token lacks them (ADR 0066); constants,
// never taken from the upstream's text.
const (
	permNodes  = "Sys.Audit"
	permGuests = "VM.Audit"
)

// Proxmox implements integration.Integration and ConnectionTester.
type Proxmox struct{}

// New returns the Proxmox integration.
func New() Proxmox { return Proxmox{} }

// Manifest implements integration.Integration.
func (Proxmox) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "proxmox", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "PVEAPIToken=",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "proxmox.nodes", LabelKey: "nodes", View: "status", Stat: true,
				TTL: time.Minute, W: 2, H: 2,
				// Node names are LAN host names: signed-in users only (ADR 0050, 0065).
				Private: true,
				Fields: []integration.Field{
					{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "nodesHelp", Required: true},
				},
			},
			{
				Type: "proxmox.guests", LabelKey: "guests", View: "status", Stat: true,
				TTL: time.Minute, W: 2, H: 3,
				Fields: []integration.Field{
					{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "guestsHelp", Required: true},
					{Key: "show", Type: integration.FieldSelect, LabelKey: "show",
						Default: json.RawMessage(`"all"`),
						Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "running", LabelKey: "showRunning"}}},
					{Key: "kind", Type: integration.FieldSelect, LabelKey: "kind",
						Default: json.RawMessage(`"all"`),
						Choices: []integration.Choice{{Value: "all", LabelKey: "kindAll"}, {Value: "qemu", LabelKey: "kindQemu"}, {Value: "lxc", LabelKey: "kindLxc"}}},
					{Key: "node", Type: integration.FieldText, LabelKey: "node", HelpKey: "nodeHelp", MaxLength: 100},
				},
			},
		},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Proxmox VE server",
				"url":        "Server address",
				"urlHelp":    "The address you open the Proxmox web interface at, without the path, e.g. https://pve.lan:8006. A node of a cluster is enough: it answers for the whole cluster.",
				"key":        "API token",
				"keyHelp": "The whole token, written user@realm!tokenid=secret-uuid, e.g. root@pam!navidock=0f1e2d3c-…. Create it under Datacenter → Permissions → API Tokens and copy the secret when it is shown: Proxmox shows it once. " +
					"NaviDock only reads, so give the user (or the token, if you keep Privilege Separation on) the PVEAuditor role on the path / . " +
					"A card whose token lacks a privilege says which one (Sys.Audit for nodes, VM.Audit for virtual machines). Servers use a self-signed certificate by default: allow it in this connection.",
				"server":      "Server",
				"nodes":       "Proxmox: nodes",
				"nodesHelp":   "Shows every node with its state and memory in use; the stat is online/total. Needs the Sys.Audit privilege.",
				"guests":      "Proxmox: virtual machines and containers",
				"guestsHelp":  "Shows every virtual machine and LXC container (not templates) with its state and memory in use, running ones first; the stat is running/total. Needs the VM.Audit privilege.",
				"show":        "Show",
				"showAll":     "All",
				"showRunning": "Only running",
				"kind":        "Kind",
				"kindAll":     "Virtual machines and containers",
				"kindQemu":    "Virtual machines (QEMU)",
				"kindLxc":     "Containers (LXC)",
				"node":        "Node",
				"nodeHelp":    "Optional: only the guests of the node with exactly this name, e.g. pve1. Empty shows every node.",
			},
			"es": {
				"connection": "Servidor Proxmox VE",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección con la que abres la interfaz web de Proxmox, sin la ruta, p. ej. https://pve.lan:8006. Basta con un nodo de un clúster: responde por todo el clúster.",
				"key":        "Token de la API",
				"keyHelp": "El token completo, escrito usuario@dominio!idtoken=secreto-uuid, p. ej. root@pam!navidock=0f1e2d3c-…. Créalo en Datacenter → Permissions → API Tokens y copia el secreto cuando se muestre: Proxmox lo enseña una sola vez. " +
					"NaviDock solo lee, así que da al usuario (o al token, si mantienes Privilege Separation activado) el rol PVEAuditor en la ruta / . " +
					"Si al token le falta un privilegio, la tarjeta dice cuál (Sys.Audit para los nodos, VM.Audit para las máquinas virtuales). Los servidores usan un certificado autofirmado por defecto: permítelo en esta conexión.",
				"server":      "Servidor",
				"nodes":       "Proxmox: nodos",
				"nodesHelp":   "Muestra cada nodo con su estado y la memoria en uso; la estadística es en línea/total. Necesita el privilegio Sys.Audit.",
				"guests":      "Proxmox: máquinas virtuales y contenedores",
				"guestsHelp":  "Muestra cada máquina virtual y contenedor LXC (no las plantillas) con su estado y la memoria en uso, primero las que están en marcha; la estadística es en marcha/total. Necesita el privilegio VM.Audit.",
				"show":        "Mostrar",
				"showAll":     "Todas",
				"showRunning": "Solo en marcha",
				"kind":        "Tipo",
				"kindAll":     "Máquinas virtuales y contenedores",
				"kindQemu":    "Máquinas virtuales (QEMU)",
				"kindLxc":     "Contenedores (LXC)",
				"node":        "Nodo",
				"nodeHelp":    "Opcional: solo los invitados del nodo con exactamente este nombre, p. ej. pve1. Vacío muestra todos los nodos.",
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

type guestOptions struct {
	Show string `json:"show"`
	Kind string `json:"kind"`
	Node string `json:"node"`
}

// Fetch implements integration.Integration.
func (Proxmox) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "proxmox.nodes":
		data, err := get(ctx, env, base, "nodes", nil)
		if err != nil {
			return integration.Value{}, err
		}
		return nodesValue(data, base.Hostname())
	case "proxmox.guests":
		var o guestOptions
		if len(card.Options) > 0 {
			if err := json.Unmarshal(card.Options, &o); err != nil {
				return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
			}
		}
		data, err := get(ctx, env, base, "cluster/resources", url.Values{"type": {"vm"}})
		if err != nil {
			var ie *integration.Error
			if errors.As(err, &ie) && ie.Status == http.StatusForbidden {
				return integration.Value{}, &integration.Error{Code: integration.CodeMissingPermission, Permission: permGuests, Status: ie.Status, Err: err}
			}
			return integration.Value{}, err
		}
		return guestsValue(data, base.Hostname(), o)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: the version
// request, refused without a valid token.
func (Proxmox) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	data, err := get(ctx, env, base, "version", nil)
	if err != nil {
		return err
	}
	var v struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &v) != nil {
		return invalid(errors.New("version is not an object"))
	}
	return nil
}

// get requests {base}/api2/json/{path} and returns the answer's `data`.
func get(ctx context.Context, env integration.Env, base *url.URL, path string, q url.Values) (json.RawMessage, error) {
	u := base.JoinPath(append([]string{"api2", "json"}, strings.Split(path, "/")...)...)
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
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return nil, invalid(errors.New("no data in the answer"))
	}
	return r.Data, nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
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
