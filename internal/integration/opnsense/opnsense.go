// Package opnsense is the built-in "OPNsense" integration (M19f3, ADR 0080):
// the state of the firewall's gateways and the traffic of one interface, read
// with GET requests to OPNsense's API (https://docs.opnsense.org/development/how-tos/api.html).
//
// OPNsense signs API calls with a key and a secret sent as HTTP Basic. The key
// is an ordinary connection field (the Basic user), the secret the write-only
// secret the host builds the header from (ADR 0062): this package never sees
// either.
package opnsense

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
	maxBodyBytes = 1 << 20
	// Names of the privileges a 403 lacks (ADR 0066): constants, never upstream text.
	permGateways = "System: Gateways"
	permTraffic  = "Diagnostics: Traffic"

	maxInterfaceLen  = 32
	defaultInterface = "wan"
	maxKeyLen        = 128
)

var interfaceKey = regexp.MustCompile(`^[a-z0-9_]+$`)

// OPNsense implements integration.Integration and ConnectionTester.
type OPNsense struct{}

// New returns the OPNsense integration.
func New() OPNsense { return OPNsense{} }

// Manifest implements integration.Integration.
func (OPNsense) Manifest() integration.Manifest {
	conn := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "opnsense", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		// Gateway names describe the network: signed-in users only.
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "key", Type: integration.FieldText, LabelKey: "key", HelpKey: "keyHelp", Required: true, MaxLength: maxKeyLen},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "secret", HelpKey: "secretHelp",
				In: integration.SecretInBasic, UserField: "key",
			},
		},
		Cards: []integration.CardSpec{
			{
				Type: "opnsense.gateways", LabelKey: "gateways", View: "list", Stat: true, TTL: 30 * time.Second, W: 2, H: 2,
				Fields: []integration.Field{conn("gatewaysHelp")},
			},
			{
				Type: "opnsense.traffic", LabelKey: "traffic", View: "chart", Stat: true, TTL: 30 * time.Second, W: 2, H: 2,
				Fields: []integration.Field{
					conn("trafficHelp"),
					{Key: "interface", Type: integration.FieldText, LabelKey: "interface", HelpKey: "interfaceHelp", MaxLength: maxInterfaceLen,
						Default: json.RawMessage(`"` + defaultInterface + `"`)},
				},
			},
		},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "OPNsense firewall",
				"server":        "Firewall",
				"url":           "Firewall address",
				"urlHelp":       "The address you open OPNsense's web interface at, without the path, e.g. https://opnsense.lan. The API is on the same address and port.",
				"key":           "API key",
				"keyHelp":       "Create a dedicated user in System → Access → Users, give it only the privileges of the Gateways and Traffic pages (System: Gateways, Diagnostics: Traffic), then use its API keys button to download a key and secret. The key is the long text in the first line of the file.",
				"secret":        "API secret",
				"secretHelp":    "The second long text of the file OPNsense gives you. OPNsense shows it only once: create a new key if you lost it. It is stored on the server and sent only to this address as HTTP Basic, together with the key; NaviDock only reads. Delete the key in OPNsense to revoke it. OPNsense uses a self-signed certificate by default: allow it in this connection.",
				"gateways":      "OPNsense: gateways",
				"gatewaysHelp":  "Shows each gateway with its state, delay and packet loss, the ones that need attention first; the stat is online/total.",
				"traffic":       "OPNsense: traffic",
				"trafficHelp":   "Shows the download and upload of one interface over time. The chart starts empty and a restart of NaviDock empties it.",
				"interface":     "Interface",
				"interfaceHelp": "The lowercase identifier of the interface as shown in Interfaces → Overview, e.g. wan, lan or opt1. Default: wan.",
				"down":          "Download",
				"up":            "Upload",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":    "Cortafuegos OPNsense",
				"server":        "Cortafuegos",
				"url":           "Dirección del cortafuegos",
				"urlHelp":       "La dirección con la que abres la interfaz web de OPNsense, sin la ruta, p. ej. https://opnsense.lan. La API está en la misma dirección y puerto.",
				"key":           "Clave de la API",
				"keyHelp":       "Crea un usuario propio en System → Access → Users, dale solo los privilegios de las páginas Gateways y Traffic (System: Gateways, Diagnostics: Traffic) y usa su botón de claves de API para descargar una clave y un secreto. La clave es el texto largo de la primera línea del archivo.",
				"secret":        "Secreto de la API",
				"secretHelp":    "El segundo texto largo del archivo que te da OPNsense. OPNsense lo muestra una sola vez: crea otra clave si lo perdiste. Se guarda en el servidor y solo se envía a esta dirección como HTTP Basic, junto con la clave; NaviDock solo lee. Borra la clave en OPNsense para revocarla. OPNsense usa un certificado autofirmado por defecto: permítelo en esta conexión.",
				"gateways":      "OPNsense: puertas de enlace",
				"gatewaysHelp":  "Muestra cada puerta de enlace con su estado, retardo y pérdida de paquetes, primero las que necesitan atención; la estadística es en línea/total.",
				"traffic":       "OPNsense: tráfico",
				"trafficHelp":   "Muestra la descarga y la subida de una interfaz a lo largo del tiempo. La gráfica empieza vacía y reiniciar NaviDock la vacía.",
				"interface":     "Interfaz",
				"interfaceHelp": "El identificador en minúsculas de la interfaz tal como aparece en Interfaces → Overview, p. ej. wan, lan u opt1. Por defecto: wan.",
				"down":          "Descarga",
				"up":            "Subida",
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
	u.User = nil
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// get requests {base}/api/{segments...} and returns the JSON body. A 403 is
// missing_permission naming perm; the rest follows integration.StatusError. A
// body that is not JSON (the web interface's login page) is invalid_response.
func get(ctx context.Context, env integration.Env, base *url.URL, perm string, segments ...string) ([]byte, error) {
	u := base.JoinPath(append([]string{"api"}, segments...)...)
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
		return nil, &integration.Error{Code: integration.CodeMissingPermission, Permission: perm, Status: resp.StatusCode}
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
	Interface string `json:"interface"`
}

// Fetch implements integration.Integration.
func (OPNsense) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "opnsense.gateways":
		return gatewaysValue(ctx, env, base)
	case "opnsense.traffic":
		var o cardOptions
		if len(card.Options) > 0 {
			if err := json.Unmarshal(card.Options, &o); err != nil {
				return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
			}
		}
		if o.Interface == "" {
			o.Interface = defaultInterface
		}
		if len(o.Interface) > maxInterfaceLen || !interfaceKey.MatchString(o.Interface) {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("the interface key is not a lowercase identifier")}
		}
		return trafficValue(ctx, env, base, o.Interface)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: the gateway status,
// which needs the key and secret and passes only with status "ok".
func (OPNsense) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, failed, err := readGateways(ctx, env, base)
	if err == nil && failed {
		return invalid(errors.New("OPNsense answered status failed"))
	}
	return err
}
