// Package nzbget is the built-in "NZBGet" integration (M19b): what an NZBGet
// server is downloading, read through its JSON-RPC API
// (https://nzbget.com/documentation/api/).
//
// NZBGet signs in with HTTP Basic (ControlUsername and ControlPassword). The
// user name is an ordinary field, the password the secret the host builds the
// header from (ADR 0062): this package never sees either. Only the read-only
// methods status and listgroups are sent, as POST /jsonrpc.
package nzbget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

const mib = 1 << 20

// maxETA caps the estimate so a huge size over a tiny rate cannot overflow
// the duration.
const maxETA = 10 * 365 * 24 * time.Hour

// NZBGet implements integration.Integration and ConnectionTester.
type NZBGet struct{}

// New returns the NZBGet integration.
func New() NZBGet { return NZBGet{} }

// Manifest implements integration.Integration.
func (NZBGet) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "queueHelp", Required: true}
	i18n := downloads.Texts()
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "NZBGet server",
		"server":       "NZBGet server",
		"url":          "Server address",
		"urlHelp":      "The address you open NZBGet's web interface at, e.g. http://192.168.1.10:6789, including the sub-path if it sits behind a reverse proxy (e.g. https://example.com/nzbget). NaviDock adds /jsonrpc itself.",
		"username":     "User name",
		"usernameHelp": "The ControlUsername of NZBGet (Settings, Security). Leave it empty if NZBGet lets this address in without a password.",
		"password":     "Password",
		"passwordHelp": "The ControlPassword of NZBGet. NaviDock sends it as HTTP Basic to this address only, and only reads. After a refusal nothing more is sent until you fix the password and press Test (a few requests already on their way may still be refused). Change NZBGet's default password. Leave it empty if NZBGet lets this address in without a password.",
		"queue":        "NZBGet: queue",
		"queueHelp":    "Shows the downloads in NZBGet's queue with their progress, state and time left; the stat is the current download speed.",
	} {
		i18n["en"][k] = v
	}
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Servidor NZBGet",
		"server":       "Servidor NZBGet",
		"url":          "Dirección del servidor",
		"urlHelp":      "La dirección con la que abres la interfaz web de NZBGet, p. ej. http://192.168.1.10:6789, con su subruta si está detrás de un proxy inverso (p. ej. https://example.com/nzbget). NaviDock añade /jsonrpc por su cuenta.",
		"username":     "Usuario",
		"usernameHelp": "El ControlUsername de NZBGet (Ajustes, Seguridad). Déjalo vacío si NZBGet deja entrar a esta dirección sin contraseña.",
		"password":     "Contraseña",
		"passwordHelp": "El ControlPassword de NZBGet. NaviDock lo envía como HTTP Basic solo a esta dirección, y solo lee. Tras un rechazo no se envía nada más hasta que corrijas la contraseña y pulses Probar (unas pocas peticiones que ya iban de camino aún pueden ser rechazadas). Cambia la contraseña por defecto de NZBGet. Déjala vacía si NZBGet deja entrar a esta dirección sin contraseña.",
		"queue":        "NZBGet: cola",
		"queueHelp":    "Muestra las descargas de la cola de NZBGet con su progreso, estado y tiempo restante; la estadística es la velocidad de descarga actual.",
	} {
		i18n["es"][k] = v
	}
	return integration.Manifest{
		ID: "nzbget", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		Connection: connection(),
		// The titles are raw release names: guests see nothing (ADR 0062, M14a).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0032): downloads move within seconds.
			Type: "nzbget.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				server,
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(downloads.DefaultLimit))},
			},
		}},
		I18n: i18n,
	}
}

// connection is the address, the user name and the password the host sends as
// HTTP Basic (ADR 0062).
func connection() *integration.ConnectionSpec {
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", MaxLength: 100},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "password", HelpKey: "passwordHelp",
			In: integration.SecretInBasic, UserField: "username", Optional: true,
		},
	}
}

// Fetch implements integration.Integration: Read, ranked and cut to limit.
func (NZBGet) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, _, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if card.Type != "nzbget.queue" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	snap, err := Read(ctx, card.Connection, env, downloads.Query{Show: "downloading", Limit: limit, Now: now()})
	if err != nil {
		return integration.Value{}, err
	}
	return downloads.Value(downloads.Rank(snap.Items, limit), snap.Down)
}

// Read asks the server for its speed (status) and its queue (listgroups). The
// items come in the server's order; q.Show "downloading" hides finished ones
// ("all" keeps them). The upload is always 0: NZBGet does not upload.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, q downloads.Query) (downloads.Snapshot, error) {
	rpc, err := rpcURL(conn)
	if err != nil {
		return downloads.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	result, err := call(ctx, env, rpc, "status", nil)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	var st struct {
		DownloadRate   *float64 `json:"DownloadRate"`
		DownloadPaused bool     `json:"DownloadPaused"`
	}
	if err := json.Unmarshal(result, &st); err != nil || st.DownloadRate == nil {
		return downloads.Snapshot{}, downloads.Invalid(errors.Join(err, errors.New("status has no DownloadRate")))
	}
	result, err = call(ctx, env, rpc, "listgroups", []any{0})
	if err != nil {
		return downloads.Snapshot{}, err
	}
	var groups *[]group
	if err := json.Unmarshal(result, &groups); err != nil || groups == nil {
		return downloads.Snapshot{}, downloads.Invalid(errors.Join(err, errors.New("listgroups is not an array")))
	}
	rate := max(*st.DownloadRate, 0)
	items := make([]downloads.Item, 0, len(*groups))
	for _, g := range *groups {
		if strings.TrimSpace(g.NZBName) == "" {
			continue
		}
		state := stateOf(st.DownloadPaused, g.Status)
		if state == "done" && q.Show != "all" {
			continue
		}
		it := downloads.Item{Title: g.NZBName, State: state}
		// Held-back par2 files are counted in both sizes by NZBGet but are
		// not downloaded unless needed; its web UI leaves them out.
		total := g.FileSizeMB - g.PausedSizeMB
		remaining := max(g.RemainingSizeMB-g.PausedSizeMB, 0)
		if total > 0 {
			it.Progress = downloads.Percent((total - remaining) / total)
		}
		if g.Status == "DOWNLOADING" && state == "active" && rate > 0 && remaining > 0 {
			secs := int64(min(remaining*mib/rate, maxETA.Seconds()))
			it.ETA = q.Now.Add(time.Duration(secs) * time.Second).UTC().Format(time.RFC3339)
		}
		items = append(items, it)
	}
	return downloads.Snapshot{Items: items, Down: rate}, nil
}

// TestConnection implements integration.ConnectionTester: one status, which
// needs the password and answers a result.
func (NZBGet) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	rpc, err := rpcURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = call(ctx, env, rpc, "status", nil)
	return err
}

// rpcURL is <address>/jsonrpc; a sub-path is kept.
func rpcURL(c *integration.Connection) (*url.URL, error) {
	u, err := downloads.BaseURL(c)
	if err != nil {
		return nil, err
	}
	return u.JoinPath("jsonrpc"), nil
}

// call sends one JSON-RPC method and returns its result. Only the methods the
// card needs are ever sent. An error member, or no result, is an invalid
// answer; the message is never passed on.
func call(ctx context.Context, env integration.Env, rpc *url.URL, method string, params []any) (json.RawMessage, error) {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(map[string]any{"method": method, "params": params, "id": 1})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rpc.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	data, err := integration.ReadBody(resp, downloads.MaxBodyBytes)
	if err != nil {
		return nil, err
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, downloads.Invalid(errors.Join(err, errors.New("not a JSON-RPC answer")))
	}
	if len(out.Error) > 0 && string(out.Error) != "null" {
		return nil, downloads.Invalid(errors.New("the RPC answered an error"))
	}
	if len(out.Result) == 0 || string(out.Result) == "null" {
		return nil, downloads.Invalid(errors.New("the RPC answered no result"))
	}
	return out.Result, nil
}

// group holds the listgroups fields the card uses; others are ignored.
type group struct {
	NZBName         string  `json:"NZBName"`
	Status          string  `json:"Status"`
	FileSizeMB      float64 `json:"FileSizeMB"`
	RemainingSizeMB float64 `json:"RemainingSizeMB"`
	PausedSizeMB    float64 `json:"PausedSizeMB"`
}

// stateOf maps a group's status onto the `progress` states (ADR 0024);
// anything else has none. While the whole download is paused, groups waiting
// or downloading are paused; post-processing goes on.
func stateOf(downloadPaused bool, status string) string {
	switch status {
	case "PAUSED":
		return "paused"
	case "QUEUED", "DOWNLOADING", "FETCHING":
		if downloadPaused {
			return "paused"
		}
		if status == "QUEUED" {
			return "queued"
		}
		return "active"
	case "PP_QUEUED":
		return "queued"
	case "LOADING_PARS", "VERIFYING_SOURCES", "REPAIRING", "VERIFYING_REPAIRED", "RENAMING", "UNPACKING", "MOVING", "EXECUTING_SCRIPT":
		return "active"
	case "PP_FINISHED":
		return "done"
	}
	return ""
}
