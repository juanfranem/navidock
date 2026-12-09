// Package uptimekuma is the built-in "Uptime Kuma" integration (M14e2): the
// monitors of one status page as up/down rows. Uptime Kuma has no documented
// REST API for monitors; a status page is public JSON that shows exactly the
// monitors the user put on it (server/routers/status-page-router.js of
// https://github.com/louislam/uptime-kuma). There is no secret: nothing is
// signed in, and only GET requests to the two status page paths are sent.
package uptimekuma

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
	maxBodyBytes = 2 << 20
	maxRows      = 50
)

// slugPattern is the status page slug the connection accepts; it becomes part
// of a request path, so nothing else gets through.
var slugPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// UptimeKuma implements integration.Integration and ConnectionTester.
type UptimeKuma struct{}

// New returns the Uptime Kuma integration.
func New() UptimeKuma { return UptimeKuma{} }

// Manifest implements integration.Integration.
func (UptimeKuma) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "uptimekuma", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "slug", Type: integration.FieldText, LabelKey: "slug", HelpKey: "slugHelp", Required: true, MaxLength: 64},
			},
			URLField:    "url",
			InsecureTLS: true,
		},
		Cards: []integration.CardSpec{{
			Type: "uptimekuma.monitors", LabelKey: "monitors", View: "status", Stat: true,
			TTL: time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "monitorsHelp", Required: true},
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"all"`),
					Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "problems", LabelKey: "showProblems"}}},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Uptime Kuma status page",
				"url":          "Server address",
				"urlHelp":      "The address you open Uptime Kuma at, e.g. http://192.168.1.10:3001 or https://status.example.com, including the sub-path if it sits behind a reverse proxy.",
				"slug":         "Status page slug",
				"slugHelp":     "Create a status page with the monitors you want and type its slug: the part after /status/ in the status page address. The page is public in Uptime Kuma anyway.",
				"server":       "Uptime Kuma status page",
				"monitors":     "Uptime Kuma: monitors",
				"monitorsHelp": "Shows the monitors of the status page as up or down. Only the monitors on that page are shown. Uptime Kuma keeps its answers for a few minutes, so a change can take that long to show.",
				"show":         "Show",
				"showAll":      "All monitors",
				"showProblems": "Only problems",
			},
			"es": {
				"connection":   "Página de estado de Uptime Kuma",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección con la que abres Uptime Kuma, p. ej. http://192.168.1.10:3001 o https://estado.example.com, con su subruta si está detrás de un proxy inverso.",
				"slug":         "Identificador de la página de estado",
				"slugHelp":     "Crea una página de estado con los monitores que quieras y escribe su identificador (slug): la parte que sigue a /status/ en la dirección de la página. Esa página ya es pública en Uptime Kuma.", //nolint:misspell // Spanish text
				"server":       "Página de estado de Uptime Kuma",
				"monitors":     "Uptime Kuma: monitores",                                                                                                                                                                                   //nolint:misspell // Spanish text
				"monitorsHelp": "Muestra los monitores de la página de estado como activos o caídos. Solo salen los monitores de esa página. Uptime Kuma guarda sus respuestas unos minutos, así que un cambio puede tardar eso en verse.", //nolint:misspell // Spanish text
				"show":         "Mostrar",
				"showAll":      "Todos los monitores", //nolint:misspell // Spanish text
				"showProblems": "Solo problemas",      //nolint:misspell // Spanish text
			},
		},
	}
}

type connOptions struct {
	URL  string `json:"url"`
	Slug string `json:"slug"`
}

func slugOK(s string) bool { return slugPattern.MatchString(s) }

// target reads the connection: the base URL (sub-path kept, no query or
// fragment, no trailing slash) and the slug. A bad address is not_configured, a
// bad slug invalid_options; neither sends anything.
func target(c *integration.Connection) (*url.URL, string, error) {
	if c == nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no connection")}
	}
	var o connOptions
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("not an http(s) URL")}
	}
	if !slugOK(o.Slug) {
		return nil, "", &integration.Error{Code: integration.CodeInvalidOptions, Err: errors.New("the status page slug has characters that are not allowed")}
	}
	u.User = nil
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, o.Slug, nil
}

// pagePath is the path of the status page, relative to the base URL.
func pagePath(slug string) string { return "api/status-page/" + url.PathEscape(slug) }

// heartbeatPath is the path of the heartbeats of the status page.
func heartbeatPath(slug string) string { return "api/status-page/heartbeat/" + url.PathEscape(slug) }

// Fetch implements integration.Integration: the status page, then its
// heartbeats.
func (UptimeKuma) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "uptimekuma.monitors" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
	}
	var opts struct {
		Show string `json:"show"`
	}
	if len(card.Options) > 0 {
		if err := json.Unmarshal(card.Options, &opts); err != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
		}
	}
	if opts.Show != "" && opts.Show != "all" && opts.Show != "problems" {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidOptions, Err: errors.New("unknown show")}
	}
	base, slug, err := target(card.Connection)
	if err != nil {
		return integration.Value{}, err
	}
	pageBody, err := get(ctx, env, base.JoinPath(pagePath(slug)).String())
	if err != nil {
		return integration.Value{}, err
	}
	pg, err := parsePage(pageBody)
	if err != nil {
		return integration.Value{}, err
	}
	beatBody, err := get(ctx, env, base.JoinPath(heartbeatPath(slug)).String())
	if err != nil {
		return integration.Value{}, err
	}
	beats, err := parseHeartbeats(beatBody)
	if err != nil {
		return integration.Value{}, err
	}
	return value(pg, beats, slug, opts.Show == "problems")
}

// TestConnection implements integration.ConnectionTester: the status page
// itself, which answers 404 for an unknown slug.
func (UptimeKuma) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, slug, err := target(&conn)
	if err != nil {
		return err
	}
	body, err := get(ctx, env, base.JoinPath(pagePath(slug)).String())
	if err != nil {
		return err
	}
	_, err = parsePage(body)
	return err
}

// get asks for u as JSON and returns the body of a 2xx answer, read with at
// most maxBodyBytes. It is always a GET.
func get(ctx context.Context, env integration.Env, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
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
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

type monitor struct {
	ID   string
	Name string
}

type page struct {
	Title    string
	Monitors []monitor
}

// parsePage reads the public status page: its title and the monitors of every
// group in page order, a monitor listed twice once. Only id and name are read.
func parsePage(body []byte) (page, error) {
	var r struct {
		Config struct {
			Title string `json:"title"`
		} `json:"config"`
		Groups *[]struct {
			Monitors []struct {
				ID   json.Number `json:"id"`
				Name string      `json:"name"`
			} `json:"monitorList"`
		} `json:"publicGroupList"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return page{}, invalid(err)
	}
	if r.Groups == nil {
		return page{}, invalid(errors.New("the status page has no publicGroupList"))
	}
	p := page{Title: strings.TrimSpace(r.Config.Title)}
	seen := map[string]bool{}
	for _, g := range *r.Groups {
		for _, m := range g.Monitors {
			id := m.ID.String()
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			p.Monitors = append(p.Monitors, monitor{ID: id, Name: strings.TrimSpace(m.Name)})
		}
	}
	return p, nil
}

// parseHeartbeats reads the newest status of every monitor id; -1 is none.
// Beats are oldest first, so the last one counts.
func parseHeartbeats(body []byte) (map[string]int, error) {
	var r struct {
		List map[string][]struct {
			Status *int `json:"status"`
		} `json:"heartbeatList"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	out := make(map[string]int, len(r.List))
	for id, beats := range r.List {
		if len(beats) == 0 || beats[len(beats)-1].Status == nil {
			continue
		}
		out[id] = *beats[len(beats)-1].Status
	}
	return out, nil
}

// stateOf maps an Uptime Kuma heartbeat status (0 down, 1 up, 2 pending, 3
// maintenance, src/util.ts) onto the `status` vocabulary; unknown is anything
// else, and no heartbeat.
func stateOf(beats map[string]int, id string) string {
	s, ok := beats[id]
	if !ok {
		return "unknown"
	}
	switch s {
	case 0:
		return "error"
	case 1:
		return "ok"
	case 2:
		return "warning"
	case 3:
		return "paused"
	}
	return "unknown"
}

func value(p page, beats map[string]int, slug string, onlyProblems bool) (integration.Value, error) {
	rows := make([]integration.StatusRow, 0, min(len(p.Monitors), maxRows))
	up, down, pending := 0, false, false
	for _, m := range p.Monitors {
		st := stateOf(beats, m.ID)
		switch st {
		case "ok":
			up++
		case "error":
			down = true
		case "warning":
			pending = true
		}
		if m.Name == "" || onlyProblems && st == "ok" || len(rows) == maxRows {
			continue
		}
		rows = append(rows, integration.StatusRow{Name: m.Name, State: st})
	}
	title := p.Title
	if title == "" {
		title = slug
	}
	summary := "ok"
	switch {
	case down:
		summary = "error"
	case pending:
		summary = "warning"
	}
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: title, State: summary}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(up) + "/" + strconv.Itoa(len(p.Monitors))}}, nil
}
