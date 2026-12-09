// Package qbittorrent is the built-in "qBittorrent" integration (M14a1): what
// the Web UI of a qBittorrent server is downloading, read through its v2 API
// (https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0)).
//
// qBittorrent signs in with a user name and a password. Both are the
// connection's: the user name is an ordinary field, the password the secret
// the host signs in with (ADR 0062), keeping the session in memory. This
// package never sees the password or the session; it sends GET requests and, for actions, form POSTs.
// A sign-in error comes back from the host as an *integration.Error and is
// handed on unchanged.
package qbittorrent

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

// qBittorrent answers 8640000 s (100 days) as "no estimate".
const infiniteETA = 8640000

// QBittorrent implements integration.Integration and ConnectionTester.
type QBittorrent struct{}

// New returns the qBittorrent integration.
func New() QBittorrent { return QBittorrent{} }

// Manifest implements integration.Integration.
func (QBittorrent) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "torrentsHelp", Required: true}
	i18n := downloads.Texts()
	add := func(en, es map[string]string) {
		for k, v := range en {
			i18n["en"][k] = v
		}
		for k, v := range es {
			i18n["es"][k] = v
		}
	}
	add(map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "qBittorrent server",
		"server":       "qBittorrent server",
		"url":          "Server address",
		"urlHelp":      "The address you open qBittorrent's Web UI at, e.g. http://192.168.1.10:8080, including the sub-path if it sits behind a reverse proxy (e.g. https://example.com/qbittorrent).",
		"username":     "User name",
		"usernameHelp": "The Web UI user. Leave it empty if qBittorrent lets this address in without a password.",
		"password":     "Password",
		"passwordHelp": "The Web UI password. NaviDock signs in with it and reads; it only pauses or resumes torrents if you turn on Allow actions for this connection. qBittorrent bans an address after several wrong passwords, so NaviDock never retries a refused password by itself and sends at most 4 wrong ones to this server (cards and Test together) in 2 hours. If it is refused, fix the password and press Test. Leave it empty if qBittorrent lets this address in without a password.",
		"torrents":     "qBittorrent: torrents",
		"torrentsHelp": "Shows the torrents being downloaded with their progress, state, speed and time left; the stat is the current download speed.",
	}, map[string]string{ //nolint:gosec // G101: UI texts, not credentials
		"connection":   "Servidor qBittorrent",
		"server":       "Servidor qBittorrent",
		"url":          "Dirección del servidor",
		"urlHelp":      "La dirección con la que abres la interfaz web de qBittorrent, p. ej. http://192.168.1.10:8080, con su subruta si está detrás de un proxy inverso (p. ej. https://example.com/qbittorrent).",
		"username":     "Usuario",
		"usernameHelp": "El usuario de la interfaz web. Déjalo vacío si qBittorrent deja entrar a esta dirección sin contraseña.",
		"password":     "Contraseña",
		"passwordHelp": "La contraseña de la interfaz web. NaviDock inicia sesión con ella y lee; solo pausa o reanuda torrents si activas Permitir acciones en esta conexión. qBittorrent bloquea una dirección tras varias contraseñas erróneas, así que NaviDock nunca reintenta por sí solo una contraseña rechazada y envía como máximo 4 erróneas a este servidor (tarjetas y Probar juntos) en 2 horas. Si la rechaza, corrige la contraseña y pulsa Probar. Déjala vacía si qBittorrent deja entrar a esta dirección sin contraseña.",
		"torrents":     "qBittorrent: torrents",
		"torrentsHelp": "Muestra los torrents que se están descargando con su progreso, estado, velocidad y tiempo restante; la estadística es la velocidad de descarga actual.",
	})
	return integration.Manifest{
		ID: "qbittorrent", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		Connection: connection(),
		// The titles are raw torrent names: guests see nothing (ADR 0062, M14a).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0032): downloads move within seconds.
			Type: "qbittorrent.torrents", LabelKey: "torrents", View: "progress", Stat: true,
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

// connection is the address, the user name and the password the host signs
// in with: POST <address>/api/v2/auth/login with a form, the SID or
// QBT_SID_<port> cookie that comes back sent on every request, 403 meaning
// "sign in again" (ADR 0062).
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
			In: integration.SecretInSession, UserField: "username", Optional: true,
			Session: &integration.SessionSpec{
				Login:   integration.SessionLogin{Path: "/api/v2/auth/login", Body: "form", User: "username", Password: "password"},
				Value:   integration.SessionValue{From: "cookie", Names: []string{"SID", "QBT_SID_*"}},
				Send:    integration.SessionSend{In: "cookie"},
				Expired: []int{403},
				Referer: true,
			},
		},
	}
}

// Fetch implements integration.Integration: Read, ranked and cut to limit.
func (QBittorrent) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, show, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" || card.Type != "qbittorrent.torrents" {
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

// Read asks the server for its torrents (GET torrents/info, up to
// downloads.MaxLimit, fastest first) and its speeds (GET transfer/info). The
// items come in the server's order; q.Show is "downloading" or "all".
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, q downloads.Query) (downloads.Snapshot, error) {
	show := q.Show
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" {
		return downloads.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown option")}
	}
	base, err := downloads.BaseURL(conn)
	if err != nil {
		return downloads.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := downloads.Get(ctx, env, base, "api/v2/torrents/info", url.Values{
		"filter": {show}, "sort": {"dlspeed"}, "reverse": {"true"}, "limit": {strconv.Itoa(downloads.MaxLimit)},
	})
	if err != nil {
		return downloads.Snapshot{}, err
	}
	items, err := parseTorrents(body, show == "downloading", q.Now)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	body, err = downloads.Get(ctx, env, base, "api/v2/transfer/info", nil)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	down, up, err := parseSpeed(body)
	if err != nil {
		return downloads.Snapshot{}, err
	}
	return downloads.Snapshot{Items: items, Down: down, Up: up}, nil
}

// TestConnection implements integration.ConnectionTester: GET app/version,
// which needs the session and answers a short text.
func (QBittorrent) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := downloads.BaseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := downloads.Get(ctx, env, base, "api/v2/app/version", nil)
	if err != nil {
		return err
	}
	v := strings.TrimSpace(string(body))
	if v == "" || len(v) > 64 || strings.ContainsFunc(v, func(r rune) bool { return r < ' ' || r > '~' }) {
		return downloads.Invalid(errors.New("app/version is not a version text"))
	}
	return nil
}

// torrent holds the TorrentInfo fields the card uses; others are ignored.
type torrent struct {
	Hash     string   `json:"hash"`
	Name     string   `json:"name"`
	Progress *float64 `json:"progress"`
	State    string   `json:"state"`
	ETA      int64    `json:"eta"`
	DLSpeed  float64  `json:"dlspeed"`
}

func parseTorrents(body []byte, hideDone bool, now time.Time) ([]downloads.Item, error) {
	var list *[]torrent
	if err := json.Unmarshal(body, &list); err != nil || list == nil {
		return nil, downloads.Invalid(errors.Join(err, errors.New("torrents/info is not an array")))
	}
	items := make([]downloads.Item, 0, len(*list))
	for _, t := range *list {
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		state := State(t.State)
		if hideDone && state == "done" {
			continue
		}
		it := downloads.Item{ID: t.Hash, Title: t.Name, State: state}
		if t.Progress != nil {
			it.Progress = downloads.Percent(*t.Progress)
		}
		if state == "active" {
			if t.DLSpeed > 0 {
				it.Subtitle = downloads.SpeedText(t.DLSpeed)
			}
			if t.ETA >= 0 && t.ETA < infiniteETA {
				it.ETA = now.Add(time.Duration(t.ETA) * time.Second).UTC().Format(time.RFC3339)
			}
		}
		items = append(items, it)
	}
	return items, nil
}

// parseSpeed reads the download and upload speeds; an upload that is missing
// or negative counts as 0.
func parseSpeed(body []byte) (down, up float64, err error) {
	var info struct {
		Down *float64 `json:"dl_info_speed"`
		Up   float64  `json:"up_info_speed"`
	}
	if err := json.Unmarshal(body, &info); err != nil || info.Down == nil {
		return 0, 0, downloads.Invalid(errors.Join(err, errors.New("transfer/info has no dl_info_speed")))
	}
	return *info.Down, max(info.Up, 0), nil
}

// State maps a qBittorrent torrent state onto the `progress` states (ADR
// 0024); anything else has none.
func State(s string) string {
	switch s {
	case "error", "missingFiles":
		return "error"
	case "pausedDL", "stoppedDL":
		return "paused"
	case "queuedDL", "stalledDL":
		return "queued"
	case "downloading", "forcedDL", "metaDL", "forcedMetaDL", "allocating", "checkingDL", "checkingResumeData", "moving":
		return "active"
	case "uploading", "forcedUP", "stalledUP", "queuedUP", "checkingUP", "pausedUP", "stoppedUP":
		return "done"
	}
	return ""
}
