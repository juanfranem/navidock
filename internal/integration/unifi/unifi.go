// Package unifi is the built-in "UniFi Network" integration (M19f2, ADR 0078):
// the adopted devices, the client counts, the gateway's load and the WAN rate
// of a UniFi Network 9.0+ console, read with GET requests to the official
// Integration API (`/proxy/network/integration/v1`). The API key is a
// connection secret the host injects as the `X-API-KEY` header (ADR 0023);
// this package never sees it.
package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 2 << 20
	apiPath      = "proxy/network/integration/v1"
	// permAPI names what a 403 lacks (ADR 0066): a constant, never upstream text.
	permAPI      = "Network-API"
	maxSiteName  = 64
	defaultLimit = 20
	maxLimit     = 50
)

// UniFi implements integration.Integration and ConnectionTester.
type UniFi struct{}

// New returns the UniFi integration.
func New() UniFi { return UniFi{} }

// Manifest implements integration.Integration.
func (UniFi) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	conn := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	site := integration.Field{Key: "site", Type: integration.FieldText, LabelKey: "site", HelpKey: "siteHelp", MaxLength: maxSiteName}
	return integration.Manifest{
		ID: "unifi", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		// Device names and models are LAN details: signed-in users only.
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "X-API-KEY",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "unifi.devices", LabelKey: "devices", View: "status", Stat: true, TTL: time.Minute, W: 2, H: 2,
				Fields: []integration.Field{conn("devicesHelp"), site,
					{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", HelpKey: "limitHelp", Min: &one, Max: &most,
						Default: json.RawMessage("20")}},
			},
			{
				Type: "unifi.clients", LabelKey: "clients", View: "counts", Stat: true, TTL: time.Minute, W: 2, H: 1,
				Fields: []integration.Field{conn("clientsHelp"), site},
			},
			{
				Type: "unifi.gateway", LabelKey: "gateway", View: "gauge", TTL: 30 * time.Second, W: 2, H: 1,
				Fields: []integration.Field{conn("gatewayHelp"), site},
			},
			{
				Type: "unifi.wan", LabelKey: "wan", View: "chart", Stat: true, TTL: 30 * time.Second, W: 2, H: 2,
				Fields: []integration.Field{conn("wanHelp"), site},
			},
		},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "UniFi Network console",
				"url":        "Console address",
				"urlHelp":    "The address you open UniFi Network at, without the path, e.g. https://unifi.lan. Network 9.0 or newer is needed. On a self-hosted Network Application it is the address that answers /proxy/network/integration/v1/info.",
				"key":        "API key",
				"keyHelp": "Create it in UniFi Network under Settings → Control Plane → Integrations → Create API Key and copy it when it is shown. Network 9.0 or newer is needed. " +
					"The key has the rights of the administrator who creates it (it is not read-only), is stored on the server and is sent only to this address. NaviDock only reads. Delete the key in UniFi to revoke it. " +
					"Consoles use a self-signed certificate by default: allow it in this connection.",
				"server":      "Console",
				"site":        "Site",
				"siteHelp":    "Optional: the site's name or internal reference, e.g. default. Empty uses the only site, or the one called default.",
				"limit":       "Most devices",
				"limitHelp":   "How many devices to show, the ones that need attention first.",
				"devices":     "UniFi: devices",
				"devicesHelp": "Shows the adopted devices with their state, the ones that need attention first; the stat is online/total.",
				"clients":     "UniFi: clients",
				"clientsHelp": "Shows how many clients are connected: all, wired, wireless and VPN. Names and addresses are never read.",
				"gateway":     "UniFi: gateway",
				"gatewayHelp": "Shows the gateway's CPU and memory use and how long it has been up.",
				"wan":         "UniFi: WAN traffic",
				"wanHelp":     "Shows the gateway's current download and upload over time. The chart starts empty and a restart of NaviDock empties it.",
				"total":       "Clients",
				"wired":       "Wired",
				"wireless":    "Wireless",
				"vpn":         "VPN",
				"cpu":         "CPU",
				"memory":      "Memory",
				"down":        "Download",
				"up":          "Upload",
			},
			"es": {
				"connection": "Consola UniFi Network",
				"url":        "Dirección de la consola",
				"urlHelp":    "La dirección con la que abres UniFi Network, sin la ruta, p. ej. https://unifi.lan. Hace falta Network 9.0 o más reciente. En una Network Application autoalojada es la dirección que responde en /proxy/network/integration/v1/info.",
				"key":        "Clave de la API",
				"keyHelp": "Créala en UniFi Network en Settings → Control Plane → Integrations → Create API Key y cópiala cuando se muestre. Hace falta Network 9.0 o más reciente. " +
					"La clave tiene los permisos del administrador que la crea (no es de solo lectura), se guarda en el servidor y solo se envía a esta dirección. NaviDock solo lee. Borra la clave en UniFi para revocarla. " +
					"Las consolas usan un certificado autofirmado por defecto: permítelo en esta conexión.",
				"server":      "Consola",
				"site":        "Sitio",
				"siteHelp":    "Opcional: el nombre del sitio o su referencia interna, p. ej. default. Vacío usa el único sitio, o el llamado default.",
				"limit":       "Máximo de dispositivos",
				"limitHelp":   "Cuántos dispositivos mostrar, primero los que necesitan atención.",
				"devices":     "UniFi: dispositivos",
				"devicesHelp": "Muestra los dispositivos adoptados con su estado, primero los que necesitan atención; la estadística es en línea/total.",
				"clients":     "UniFi: clientes",                                                                                                      //nolint:misspell // Spanish text
				"clientsHelp": "Muestra cuántos clientes hay conectados: todos, por cable, inalámbricos y VPN. Nunca se leen nombres ni direcciones.", //nolint:misspell // Spanish text
				"gateway":     "UniFi: puerta de enlace",
				"gatewayHelp": "Muestra el uso de CPU y memoria de la puerta de enlace y cuánto lleva encendida.", //nolint:misspell // Spanish text
				"wan":         "UniFi: tráfico WAN",
				"wanHelp":     "Muestra la descarga y la subida actuales de la puerta de enlace a lo largo del tiempo. La gráfica empieza vacía y reiniciar NaviDock la vacía.",
				"total":       "Clientes", //nolint:misspell // Spanish text
				"wired":       "Por cable",
				"wireless":    "Inalámbricos",
				"vpn":         "VPN",
				"cpu":         "CPU",
				"memory":      "Memoria",
				"down":        "Descarga",
				"up":          "Subida",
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

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// get requests {base}/proxy/network/integration/v1/{segments...} and returns
// the body. A 403 is missing_permission; everything else follows
// integration.StatusError. A body that is not JSON (a classic controller's
// login page) is invalid_response.
func get(ctx context.Context, env integration.Env, base *url.URL, q url.Values, segments ...string) ([]byte, error) {
	u := base.JoinPath(append(strings.Split(apiPath, "/"), segments...)...)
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
	if resp.StatusCode == http.StatusForbidden {
		_ = resp.Body.Close()
		return nil, &integration.Error{Code: integration.CodeMissingPermission, Permission: permAPI, Status: resp.StatusCode}
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		return nil, invalid(errors.New("the answer is not JSON"))
	}
	return body, nil
}

type cardOptions struct {
	Site  string `json:"site"`
	Limit int    `json:"limit"`
}

// Fetch implements integration.Integration.
func (UniFi) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var o cardOptions
	if len(card.Options) > 0 {
		if err := json.Unmarshal(card.Options, &o); err != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
		}
	}
	switch card.Type {
	case "unifi.devices", "unifi.clients", "unifi.gateway", "unifi.wan":
	default:
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
	}
	siteID, err := resolveSite(ctx, env, base, o.Site)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "unifi.devices":
		return devicesValue(ctx, env, base, siteID, o.Limit)
	case "unifi.clients":
		return clientsValue(ctx, env, base, siteID)
	case "unifi.gateway":
		return gaugeValue(ctx, env, base, siteID)
	case "unifi.wan":
		return wanValue(ctx, env, base, siteID)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: the application
// info, refused without a valid key and passing only with a version.
func (UniFi) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base, nil, "info")
	if err != nil {
		return err
	}
	var info struct {
		ApplicationVersion string `json:"applicationVersion"`
	}
	if json.Unmarshal(body, &info) != nil || strings.TrimSpace(info.ApplicationVersion) == "" {
		return invalid(errors.New("no applicationVersion in the answer"))
	}
	return nil
}
