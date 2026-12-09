// Package navidrome is the built-in "Navidrome" integration (M19a2): what a
// Navidrome server is playing now, how big its library is and its newest
// albums, through the Subsonic API (JSON). The user's password is a connection
// secret of kind "subsonic" (ADR 0062 addendum, decided in issue #167): the
// host adds u, a fresh salt s and t = md5(password+s) to every request to the
// server's own address; this package never sees the password.
package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultLimit = 10
	maxLimit     = 20
	maxBodyBytes = 1 << 20
	// maxArtistsBody is larger: getArtists lists every artist of the library.
	maxArtistsBody = 4 << 20
	// apiVersion and clientName are the v and c parameters every request needs.
	apiVersion = "1.16.1"
	clientName = "navidock"
)

// Navidrome implements integration.Integration and ConnectionTester.
type Navidrome struct{}

// New returns the Navidrome integration.
func New() Navidrome { return Navidrome{} }

// Manifest implements integration.Integration.
func (Navidrome) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "navidrome", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "user", Type: integration.FieldText, LabelKey: "user", HelpKey: "userHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "password", HelpKey: "passwordHelp",
				In: integration.SecretInSubsonic, UserField: "user",
			},
		},
		Cards: []integration.CardSpec{{
			// Live (ADR 0026): playback changes within seconds.
			Type: "navidrome.now-playing", LabelKey: "nowPlaying", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
					Default: json.RawMessage("false")},
			},
		}, {
			// The library changes slowly; 2 requests per fetch.
			Type: "navidrome.library", LabelKey: "library", View: "counts", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
			},
		}, {
			Type: "navidrome.recent", LabelKey: "recent", View: "list", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Navidrome server",
				"url":           "Server address",
				"urlHelp":       "The address you open Navidrome at, e.g. http://192.168.1.10:4533 or https://music.example.com.",
				"user":          "User name",
				"userHelp":      "The Navidrome user NaviDock signs in as. It only reads; a user without admin rights is enough.",
				"password":      "Password",
				"passwordHelp":  "That user's password. NaviDock keeps it on the server and sends Navidrome a salted hash of it with every request, never the password itself.",
				"server":        "Navidrome server",
				"nowPlaying":    "Navidrome: now playing",
				"showUsers":     "Show user names",
				"showUsersHelp": "Off: only the app is shown (e.g. DSub). Turn on only if everyone who sees this board may see who is listening to what.",
				"library":       "Navidrome: library",
				"artists":       "Artists",
				"albums":        "Albums",
				"songs":         "Songs",
				"recent":        "Navidrome: recently added",
				"limit":         "Albums shown",
			},
			"es": { //nolint:gosec // UI labels, not credentials
				"connection":    "Servidor Navidrome",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Navidrome, p. ej. http://192.168.1.10:4533 o https://music.example.com.",
				"user":          "Nombre de usuario",
				"userHelp":      "El usuario de Navidrome con el que entra NaviDock. Solo lee; basta un usuario sin permisos de administrador.",
				"password":      "Contraseña",
				"passwordHelp":  "La contraseña de ese usuario. NaviDock la guarda en el servidor y envía a Navidrome un hash con sal en cada petición, nunca la contraseña.",
				"server":        "Servidor Navidrome",
				"nowPlaying":    "Navidrome: reproduciendo ahora",
				"showUsers":     "Mostrar nombres de usuario",
				"showUsersHelp": "Desactivado: solo se muestra la aplicación (p. ej. DSub). Actívalo solo si todos los que ven este tablero pueden saber quién escucha qué.",
				"library":       "Navidrome: biblioteca",
				"artists":       "Artistas",
				"albums":        "Álbumes",
				"songs":         "Canciones",
				"recent":        "Navidrome: añadido recientemente",
				"limit":         "Álbumes mostrados",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (a reverse proxy's) is kept.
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

// Fetch implements integration.Integration.
func (Navidrome) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	switch card.Type {
	case "navidrome.now-playing":
		return nowPlaying(ctx, card, env)
	case "navidrome.library":
		return library(ctx, card, env)
	case "navidrome.recent":
		return recent(ctx, card, env)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
}

// TestConnection implements integration.ConnectionTester: Subsonic `ping`,
// which checks the address and the credentials.
func (Navidrome) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var r struct{}
	return call(ctx, env, base, "ping", nil, maxBodyBytes, &r)
}

// apiResponse is the part of every Subsonic answer the host-independent code
// reads; the rest of the envelope goes to the caller's own struct.
type apiResponse struct {
	Status string `json:"status"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// call asks for the Subsonic method (JSON, protocol 1.16.1) and decodes the
// "subsonic-response" object into out. Subsonic answers HTTP 200 even for a
// failure; the error code in the body decides (see mapError).
func call(ctx context.Context, env integration.Env, base *url.URL, method string, params url.Values, limit int64, out any) error {
	q := url.Values{"v": {apiVersion}, "c": {clientName}, "f": {"json"}}
	for k, vs := range params {
		q[k] = vs
	}
	u := base.JoinPath("rest", method)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return serr
	}
	body, err := integration.ReadBody(resp, limit)
	if err != nil {
		return err
	}
	// The body is decoded twice, first for the status and then into out, so a
	// big getArtists answer is never copied into a RawMessage.
	var env2 struct {
		Response *apiResponse `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &env2); err != nil || env2.Response == nil {
		return invalid(errors.Join(err, errors.New("no subsonic-response")))
	}
	if env2.Response.Status != "ok" {
		return mapError(*env2.Response)
	}
	if err := json.Unmarshal(body, &struct {
		Response any `json:"subsonic-response"`
	}{out}); err != nil {
		return invalid(err)
	}
	return nil
}

// mapError turns a failed Subsonic answer into an integration error: 40
// (wrong user or password), 41 (token auth not supported for LDAP users), 42,
// 43, 44 (credentials) and 50 (not allowed) are upstream_unauthorized; 70
// (not found) is upstream_status 404; anything else is invalid_response.
func mapError(r apiResponse) error {
	code := -1
	if r.Error != nil {
		code = r.Error.Code
	}
	switch code {
	case 40, 41, 42, 43, 44, 50:
		return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Status: http.StatusUnauthorized}
	case 70:
		return &integration.Error{Code: integration.CodeUpstreamStatus, Status: http.StatusNotFound}
	}
	return invalid(errors.New("the server reported an error (code " + strconv.Itoa(code) + ")"))
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// idPattern is what a Subsonic id may be to go into a link: Navidrome's are
// letters, digits, "-", "_" and ".".
var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// albumLink opens the album in Navidrome's web UI, or is "" when the id is not
// a plain one.
func albumLink(base *url.URL, id string) string {
	if base == nil || !idPattern.MatchString(id) {
		return ""
	}
	return base.String() + "/app/#/album/" + id + "/show"
}

// utcTime normalizes an RFC 3339 time, or returns "" for anything else.
func utcTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
