// Package transmission is the built-in "Transmission" integration (M14a2):
// what a Transmission daemon is downloading, read through its RPC
// (https://github.com/transmission/transmission/blob/main/docs/rpc-spec.md,
// the 4.0.6 request format, which every released version accepts).
//
// Transmission signs in with HTTP Basic, and only when the user turned it on.
// The user name is an ordinary field, the password the secret the host builds
// the header from (ADR 0062): this package never sees either. It does handle
// the X-Transmission-Session-Id handshake, which is a CSRF token anyone who
// can reach the port gets, not a credential (ADR 0062 Decision 6): a request
// without it is answered 409 with the token in a header, and sent again once.
// The RPC is a POST by design; only torrent-get and session-get are sent.
package transmission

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

const sessionHeader = "X-Transmission-Session-Id"

// Transmission implements integration.Integration and ConnectionTester.
type Transmission struct{}

// New returns the Transmission integration.
func New() Transmission { return Transmission{} }

// Manifest implements integration.Integration.
func (Transmission) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "torrentsHelp", Required: true}
	i18n := downloads.Texts()
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Transmission server",
		"server":       "Transmission server",
		"url":          "Server address",
		"urlHelp":      "The address of Transmission's web interface, e.g. http://192.168.1.10:9091, including the sub-path if it sits behind a reverse proxy (e.g. https://example.com/transmission). NaviDock adds /transmission/rpc itself, unless the address already ends in /rpc.",
		"username":     "User name",
		"usernameHelp": "The RPC user. Leave it empty if Transmission lets this address in without a password.",
		"password":     "Password",
		"passwordHelp": "The RPC password. NaviDock sends it as HTTP Basic to this address only, and reads; it only pauses or resumes torrents if you turn on Allow actions for this connection. After a refusal nothing more is sent until you fix the password and press Test (a few requests already on their way may still be refused). Leave it empty if Transmission lets this address in without a password.",
		"torrents":     "Transmission: torrents",
		"torrentsHelp": "Shows the torrents being downloaded with their progress, state, speed and time left; the stat is the current download speed.",
	} {
		i18n["en"][k] = v
	}
	for k, v := range map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Servidor Transmission",
		"server":       "Servidor Transmission",
		"url":          "Dirección del servidor",
		"urlHelp":      "La dirección de la interfaz web de Transmission, p. ej. http://192.168.1.10:9091, con su subruta si está detrás de un proxy inverso (p. ej. https://example.com/transmission). NaviDock añade /transmission/rpc por su cuenta, salvo que la dirección ya termine en /rpc.",
		"username":     "Usuario",
		"usernameHelp": "El usuario del RPC. Déjalo vacío si Transmission deja entrar a esta dirección sin contraseña.",
		"password":     "Contraseña",
		"passwordHelp": "La contraseña del RPC. NaviDock la envía como HTTP Basic solo a esta dirección, y lee; solo pausa o reanuda torrents si activas Permitir acciones en esta conexión. Tras un rechazo no se envía nada más hasta que corrijas la contraseña y pulses Probar (unas pocas peticiones que ya iban de camino aún pueden ser rechazadas). Déjala vacía si Transmission deja entrar a esta dirección sin contraseña.",
		"torrents":     "Transmission: torrents",
		"torrentsHelp": "Muestra los torrents que se están descargando con su progreso, estado, velocidad y tiempo restante; la estadística es la velocidad de descarga actual.",
	} {
		i18n["es"][k] = v
	}
	return integration.Manifest{
		ID: "transmission", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		Connection: connection(),
		// The titles are raw torrent names: guests see nothing (ADR 0062, M14a).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0032): downloads move within seconds.
			Type: "transmission.torrents", LabelKey: "torrents", View: "progress", Stat: true,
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

// torrentFields are the fields torrent-get asks for.
var torrentFields = []string{"hashString", "name", "percentDone", "status", "eta", "rateDownload", "rateUpload", "error", "errorString", "leftUntilDone"}

// Fetch implements integration.Integration: Read, ranked and cut to limit.
func (Transmission) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, show, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" || card.Type != "transmission.torrents" {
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

// Read sends one torrent-get. The items come in the daemon's order; the
// speeds are the sums of rateDownload and rateUpload over every torrent,
// shown or not (a negative or missing upload counts as 0). q.Show is
// "downloading" or "all".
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
	args, err := call(ctx, env, rpc, "torrent-get", map[string]any{"fields": torrentFields})
	if err != nil {
		return downloads.Snapshot{}, err
	}
	items, down, up, err := parseTorrents(args, show == "downloading", q.Now)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	return downloads.Snapshot{Items: items, Down: down, Up: up}, nil
}

// TestConnection implements integration.ConnectionTester: session-get, which
// needs the password and answers "success".
func (Transmission) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	rpc, err := rpcURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = call(ctx, env, rpc, "session-get", map[string]any{"fields": []string{"version"}})
	return err
}

// rpcURL is <address>/transmission/rpc, or the address itself when its path
// already ends in /rpc. A sub-path is kept.
func rpcURL(c *integration.Connection) (*url.URL, error) {
	u, err := downloads.BaseURL(c)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(u.Path, "/rpc") {
		return u, nil
	}
	return u.JoinPath("transmission", "rpc"), nil
}

// call sends one RPC method and returns its arguments. A 409 carries the
// session token: the request is sent again once with it, and a second 409 is
// an invalid answer. Only the methods the card needs are ever sent.
func call(ctx context.Context, env integration.Env, rpc *url.URL, method string, arguments map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"method": method, "arguments": arguments})
	if err != nil {
		return nil, err
	}
	token := ""
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rpc.String(), bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set(sessionHeader, token)
		}
		resp, err := env.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusConflict {
			next := resp.Header.Get(sessionHeader)
			_ = resp.Body.Close()
			if attempt > 0 || !validToken(next) {
				return nil, downloads.Invalid(errors.New("the session id handshake did not settle"))
			}
			token = next
			continue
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
			Result    *string         `json:"result"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(data, &out); err != nil || out.Result == nil {
			return nil, downloads.Invalid(errors.Join(err, errors.New("not an RPC answer")))
		}
		if *out.Result != "success" {
			return nil, downloads.Invalid(errors.New("the RPC did not succeed"))
		}
		return out.Arguments, nil
	}
	return nil, downloads.Invalid(errors.New("the session id handshake did not settle"))
}

// validToken accepts the session id Transmission gives: visible ASCII, short.
func validToken(s string) bool {
	return s != "" && len(s) <= 256 && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// torrent holds the fields of torrent-get the card uses; others are ignored.
type torrent struct {
	HashString    string   `json:"hashString"`
	Name          string   `json:"name"`
	PercentDone   *float64 `json:"percentDone"`
	Status        int      `json:"status"`
	ETA           int64    `json:"eta"`
	RateDownload  float64  `json:"rateDownload"`
	RateUpload    float64  `json:"rateUpload"`
	Error         int      `json:"error"`
	ErrorString   string   `json:"errorString"`
	LeftUntilDone *int64   `json:"leftUntilDone"`
}

func parseTorrents(args json.RawMessage, hideDone bool, now time.Time) ([]downloads.Item, float64, float64, error) {
	var a struct {
		Torrents *[]torrent `json:"torrents"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Torrents == nil {
		return nil, 0, 0, downloads.Invalid(errors.Join(err, errors.New("torrent-get has no torrents")))
	}
	var speed, up float64
	items := make([]downloads.Item, 0, len(*a.Torrents))
	for _, t := range *a.Torrents {
		speed += max(t.RateDownload, 0)
		up += max(t.RateUpload, 0)
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		state := stateOf(t)
		if hideDone && state == "done" {
			continue
		}
		it := downloads.Item{ID: t.HashString, Title: t.Name, State: state}
		if t.PercentDone != nil {
			it.Progress = downloads.Percent(*t.PercentDone)
		}
		if t.Error != 0 {
			it.Summary = t.ErrorString
		}
		if state == "active" {
			if t.RateDownload > 0 {
				it.Subtitle = downloads.SpeedText(t.RateDownload)
			}
			// -1 is "not available" and -2 "unknown".
			if t.ETA >= 0 {
				it.ETA = now.Add(time.Duration(t.ETA) * time.Second).UTC().Format(time.RFC3339)
			}
		}
		items = append(items, it)
	}
	return items, speed, up, nil
}

// stateOf maps a torrent onto the `progress` states (ADR 0024): first match
// wins; anything else has none. error 1 and 2 are a tracker warning and a
// tracker error, 3 a local error (libtransmission); status is 0 stopped,
// 1 and 3 waiting to check or download, 2 checking, 4 downloading, 5 and 6
// seeding or waiting to seed.
func stateOf(t torrent) string {
	switch {
	case t.Error == 3:
		return "error"
	case t.Error == 1 || t.Error == 2:
		return "warning"
	case t.LeftUntilDone != nil && *t.LeftUntilDone == 0, t.Status == 5, t.Status == 6:
		return "done"
	}
	switch t.Status {
	case 0:
		return "paused"
	case 1, 3:
		return "queued"
	case 2, 4:
		return "active"
	}
	return ""
}
