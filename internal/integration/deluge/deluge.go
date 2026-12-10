// Package deluge is the built-in "Deluge" integration (M19b): what a Deluge
// server is downloading, read through the JSON-RPC of its Web UI
// (https://deluge.readthedocs.io/en/latest/reference/webapi.html).
//
// The Web UI signs in with a password only: POST /json auth.login with
// params [password], answered with a _session_id cookie (a wrong password is
// "result": false, an expired session an error with code 1, both HTTP 200).
// The password is the connection's secret and the host signs in and renews the
// session (ADR 0082): this package never sees the password or the session.
// Only web.update_ui is sent by this package.
package deluge

import (
	"bytes"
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
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// maxETA caps the estimate Deluge reports (seconds) so a huge value cannot
// overflow the duration; beyond it there is no ETA.
const maxETA = 10 * 365 * 24 * time.Hour

// keys are the torrent fields web.update_ui is asked for.
var keys = []string{"name", "progress", "state", "eta", "download_payload_rate"}

// Deluge implements integration.Integration and ConnectionTester.
type Deluge struct{}

// New returns the Deluge integration.
func New() Deluge { return Deluge{} }

// Manifest implements integration.Integration.
func (Deluge) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "torrentsHelp", Required: true}
	i18n := downloads.Texts()
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Deluge server",
		"server":       "Deluge server",
		"url":          "Server address",
		"urlHelp":      "The address you open Deluge's Web UI at, e.g. http://192.168.1.10:8112, including the sub-path if it sits behind a reverse proxy (e.g. https://example.com/deluge). NaviDock adds /json itself.",
		"password":     "Password",
		"passwordHelp": "The Web UI password (Deluge has no user name; the default is deluge, change it). NaviDock signs in with it, sends it to this address only, and only reads. A refused password is never retried: fix it and press Test. The Web UI must be connected to its daemon (Deluge's Connection Manager).",
		"torrents":     "Deluge: torrents",
		"torrentsHelp": "Shows the torrents being downloaded with their progress, state, speed and time left; the stat is the current download speed.",
	} {
		i18n["en"][k] = v
	}
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Servidor Deluge",
		"server":       "Servidor Deluge",
		"url":          "Dirección del servidor",
		"urlHelp":      "La dirección con la que abres la interfaz web de Deluge, p. ej. http://192.168.1.10:8112, con su subruta si está detrás de un proxy inverso (p. ej. https://example.com/deluge). NaviDock añade /json por su cuenta.",
		"password":     "Contraseña",
		"passwordHelp": "La contraseña de la interfaz web (Deluge no tiene usuario; la de fábrica es deluge, cámbiala). NaviDock inicia sesión con ella, la envía solo a esta dirección y solo lee. Una contraseña rechazada no se reintenta: corrígela y pulsa Probar. La interfaz web debe estar conectada a su demonio (Gestor de conexiones de Deluge).",
		"torrents":     "Deluge: torrents",
		"torrentsHelp": "Muestra los torrents que se están descargando con su progreso, estado, velocidad y tiempo restante; la estadística es la velocidad de descarga actual.",
	} {
		i18n["es"][k] = v
	}
	return integration.Manifest{
		ID: "deluge", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		Connection: connection(),
		// The titles are raw torrent names: guests see nothing (ADR 0062, M14a).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0032): downloads move within seconds.
			Type: "deluge.torrents", LabelKey: "torrents", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				server,
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"downloading"`),
					Choices: []integration.Choice{{Value: "downloading", LabelKey: "showDownloading"}, {Value: "all", LabelKey: "showAll"}}},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(downloads.DefaultLimit))},
			},
		}},
		I18n: i18n,
	}
}

// connection is the address and the password the host signs in with (ADR 0082):
// POST <address>/json {"method":"auth.login","params":[password]}, accepted only
// with "result": true, the _session_id cookie sent on every request and
// "error.code" 1 meaning "sign in again".
func connection() *integration.ConnectionSpec {
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "password", HelpKey: "passwordHelp", In: integration.SecretInSession,
			Session: &integration.SessionSpec{
				Login: integration.SessionLogin{
					Path: "/json", Body: "json", Password: "password", Nest: "params", Array: true,
					Constants: map[string]string{"method": "auth.login", "id": "1"},
					Success:   &integration.SessionMatch{Pointer: "/result", Equals: "true"},
				},
				Value:       integration.SessionValue{From: "cookie", Names: []string{"_session_id"}},
				Send:        integration.SessionSend{In: "cookie"},
				ExpiredBody: &integration.SessionExpiredBody{Pointer: "/error/code", Codes: []int{1}},
			},
		},
	}
}

// Fetch implements integration.Integration: Read, ranked and cut to limit.
func (Deluge) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, show, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" || card.Type != "deluge.torrents" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown option")}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	snap, err := Read(ctx, card.Connection, env, downloads.Query{Show: show, Limit: limit, Now: now()})
	if err != nil {
		return integration.Value{}, err
	}
	return downloads.Value(downloads.Rank(snap.Items, limit), snap.Down)
}

// Read asks the server for its torrents and speeds with one web.update_ui. The
// items come ordered by name; q.Show "downloading" hides finished ones ("all"
// keeps them).
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, q downloads.Query) (downloads.Snapshot, error) {
	show := q.Show
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" {
		return downloads.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown option")}
	}
	rpc, err := rpcURL(conn)
	if err != nil {
		return downloads.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	result, err := call(ctx, env, rpc)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	var ui struct {
		Connected bool               `json:"connected"`
		Torrents  map[string]torrent `json:"torrents"`
		Stats     *struct {
			Down *float64 `json:"download_rate"`
			Up   float64  `json:"upload_rate"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(result, &ui); err != nil {
		return downloads.Snapshot{}, downloads.Invalid(errors.Join(err, errors.New("web.update_ui is not an object")))
	}
	if !ui.Connected {
		return downloads.Snapshot{}, downloads.Invalid(errors.New("the Web UI is not connected to a daemon"))
	}
	if ui.Torrents == nil || ui.Stats == nil || ui.Stats.Down == nil {
		return downloads.Snapshot{}, downloads.Invalid(errors.New("web.update_ui has no torrents or download rate"))
	}
	items := make([]downloads.Item, 0, len(ui.Torrents))
	for _, t := range ui.Torrents {
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		state := State(t.State)
		if state == "done" && show != "all" {
			continue
		}
		it := downloads.Item{Title: t.Name, State: state}
		if t.Progress != nil {
			it.Progress = downloads.Percent(*t.Progress / 100)
		}
		if state == "active" {
			if t.Rate > 0 {
				it.Subtitle = downloads.SpeedText(t.Rate)
			}
			if t.ETA > 0 && float64(t.ETA) <= maxETA.Seconds() {
				it.ETA = q.Now.Add(time.Duration(t.ETA) * time.Second).UTC().Format(time.RFC3339)
			}
		}
		items = append(items, it)
	}
	slices.SortFunc(items, func(a, b downloads.Item) int { return strings.Compare(a.Title, b.Title) })
	return downloads.Snapshot{Items: items, Down: max(*ui.Stats.Down, 0), Up: max(ui.Stats.Up, 0)}, nil
}

// TestConnection implements integration.ConnectionTester: one web.update_ui,
// which needs the session and answers a result.
func (Deluge) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	rpc, err := rpcURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = call(ctx, env, rpc)
	return err
}

// rpcURL is <address>/json; a sub-path is kept.
func rpcURL(c *integration.Connection) (*url.URL, error) {
	u, err := downloads.BaseURL(c)
	if err != nil {
		return nil, err
	}
	return u.JoinPath("json"), nil
}

// call sends web.update_ui and returns its result. An error member (the host
// already handled "Not authenticated"), or no result, is an invalid answer; the
// message is never passed on.
func call(ctx context.Context, env integration.Env, rpc *url.URL) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"method": "web.update_ui", "params": []any{keys, map[string]any{}}, "id": 1})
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

// torrent holds the web.update_ui fields the card uses (progress is 0 to 100,
// eta seconds, 0 when unknown).
type torrent struct {
	Name     string   `json:"name"`
	Progress *float64 `json:"progress"`
	State    string   `json:"state"`
	ETA      int64    `json:"eta"`
	Rate     float64  `json:"download_payload_rate"`
}

// State maps a Deluge torrent state onto the `progress` states (ADR 0024);
// anything else has none.
func State(s string) string {
	switch s {
	case "Error":
		return "error"
	case "Paused":
		return "paused"
	case "Queued":
		return "queued"
	case "Downloading", "Allocating", "Checking", "Moving":
		return "active"
	case "Seeding":
		return "done"
	}
	return ""
}
