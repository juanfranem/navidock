// Package wud is the built-in "What's Up Docker" integration (M19e2): the
// containers that have a newer image. WUD can be protected with HTTP Basic,
// which the host adds from the connection's user name and optional password
// (ADR 0062); this package never sees the password.
package wud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 1 << 20
	// maxRows is the list view's item limit.
	maxRows    = 50
	maxTitle   = 100
	maxSummary = 200
)

// WUD implements integration.Integration and ConnectionTester.
type WUD struct{}

// New returns the What's Up Docker integration.
func New() WUD { return WUD{} }

// Manifest implements integration.Integration.
func (WUD) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "wud", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: &integration.ConnectionSpec{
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
		},
		Cards: []integration.CardSpec{{
			// Container names and which ones run old versions describe what the
			// server runs: signed-in only (ADR 0065).
			Type: "wud.updates", LabelKey: "updates", View: "list", Stat: true, Private: true,
			TTL: 10 * time.Minute, W: 2, H: 3,
			Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "updatesHelp", Required: true}},
		}},
		I18n: map[string]map[string]string{
			"en": { //nolint:gosec // G101: UI texts, not credentials
				"connection":   "What's Up Docker server",
				"url":          "Server address",
				"urlHelp":      "The address you open What's Up Docker at, e.g. http://192.168.1.10:3000 or https://wud.example.com.",
				"username":     "User name",
				"usernameHelp": "Only if you turned on Basic authentication in What's Up Docker (WUD_AUTH_BASIC_…_USER); leave empty otherwise.",
				"password":     "Password",
				"passwordHelp": "The password of that user, only if Basic authentication is on; leave empty otherwise. NaviDock sends it as HTTP Basic to this address only, and only reads.",
				"server":       "What's Up Docker server",
				"updates":      "What's Up Docker: updates",
				"updatesHelp":  "Lists the containers with a newer image, with the version they run now and the one available. Only signed-in users see it.",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":   "Servidor What's Up Docker",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección con la que abres What's Up Docker, p. ej. http://192.168.1.10:3000 o https://wud.example.com.",
				"username":     "Usuario",
				"usernameHelp": "Solo si has activado la autenticación Basic en What's Up Docker (WUD_AUTH_BASIC_…_USER); si no, déjalo vacío.",
				"password":     "Contraseña",
				"passwordHelp": "La contraseña de ese usuario, solo si la autenticación Basic está activada; si no, déjala vacía. NaviDock la envía como HTTP Basic solo a esta dirección, y solo lee.",
				"server":       "Servidor What's Up Docker",
				"updates":      "What's Up Docker: actualizaciones",
				"updatesHelp":  "Lista los contenedores con una imagen más nueva, con la versión que usan ahora y la disponible. Solo lo ven los usuarios con sesión iniciada.",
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

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

// container holds the fields of a WUD container the card uses; result.link
// and everything else is ignored.
type container struct {
	Name            string `json:"name"`
	DisplayName     string `json:"displayName"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Image           struct {
		Name string `json:"name"`
		Tag  struct {
			Value string `json:"value"`
		} `json:"tag"`
	} `json:"image"`
	Result struct {
		Tag string `json:"tag"`
	} `json:"result"`
}

// containers is GET /api/containers.
func containers(ctx context.Context, env integration.Env, base *url.URL) ([]container, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("api", "containers").String(), nil)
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
	var all []container
	if err := json.Unmarshal(body, &all); err != nil || all == nil {
		if err == nil {
			err = errors.New("no containers array")
		}
		return nil, invalid(err)
	}
	return all, nil
}

// clean makes untrusted text plain: control characters dropped, whitespace
// collapsed, cut to limit characters.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

type listItem struct {
	Title   string `json:"title"`
	Source  string `json:"source,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// updates is the list of containers with a newer image, by name, and how many
// there are before the list is cut.
func updates(all []container) ([]listItem, int) {
	items := []listItem{}
	for _, c := range all {
		if !c.UpdateAvailable {
			continue
		}
		title := clean(c.DisplayName, maxTitle)
		if title == "" {
			title = clean(c.Name, maxTitle)
		}
		if title == "" {
			continue
		}
		cur, next := clean(c.Image.Tag.Value, 60), clean(c.Result.Tag, 60)
		summary := cur
		if next != "" && next != cur {
			summary = clean(cur+" → "+next, maxSummary)
			if cur == "" {
				summary = next
			}
		}
		items = append(items, listItem{Title: title, Source: clean(c.Image.Name, maxTitle), Summary: summary})
	}
	sort.SliceStable(items, func(a, b int) bool { return strings.ToLower(items[a].Title) < strings.ToLower(items[b].Title) })
	total := len(items)
	if total > maxRows {
		items = items[:maxRows]
	}
	return items, total
}

// Fetch implements integration.Integration.
func (WUD) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "wud.updates" {
		return integration.Value{}, notConfigured(errors.New("unknown card type"))
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	all, err := containers(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	items, total := updates(all)
	raw, err := json.Marshal(struct {
		Items []listItem `json:"items"`
	}{items})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw, Stat: &integration.Stat{Value: strconv.Itoa(total)}}, nil
}

// TestConnection implements integration.ConnectionTester: the containers
// request, refused without valid credentials when Basic is on.
func (WUD) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = containers(ctx, env, base)
	return err
}
