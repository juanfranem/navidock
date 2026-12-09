// Package seerr is the built-in "Seerr" integration (M14c1), for Seerr,
// Jellyseerr and Overseerr, which share their API: how many media requests
// wait for approval and which titles were requested last. The API key is a
// connection secret the host injects as `X-Api-Key` (ADR 0023); this package
// never sees it. The list says what people in the house asked for, so the
// integration is private (guests get sign_in_required). There are no posters:
// the only artwork Seerr has is TMDB's, a remote address (ADR 0061, ADR 0064).
package seerr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultLimit  = 5
	maxLimit      = 10
	defaultFilter = "pending"
	maxBodyBytes  = 1 << 20
	titleWorkers  = 2
	// statusPending is MediaRequestStatus.PENDING in Seerr's API.
	statusPending = 1
)

// Seerr implements integration.Integration and ConnectionTester.
type Seerr struct{}

// New returns the Seerr integration.
func New() Seerr { return Seerr{} }

// Manifest implements integration.Integration.
func (Seerr) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "seerr", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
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
				In: integration.SecretInHeader, Name: "X-Api-Key",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "seerr.requests", LabelKey: "requests", View: "counts", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 1,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "requestsHelp", Required: true},
			},
		}, {
			// 1 list request plus one title request per item.
			Type: "seerr.recent", LabelKey: "recent", View: "list", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "recentHelp", Required: true},
				{Key: "filter", Type: integration.FieldSelect, LabelKey: "filter",
					Default: json.RawMessage(strconv.Quote(defaultFilter)),
					Choices: []integration.Choice{
						{Value: "pending", LabelKey: "filterPending"},
						{Value: "all", LabelKey: "filterAll"},
					}},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
					Default: json.RawMessage("false")},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Seerr server",
				"url":           "Server address",
				"urlHelp":       "The address you open Seerr, Jellyseerr or Overseerr at, e.g. http://192.168.1.10:5055 or https://requests.example.com.",
				"key":           "API key",
				"keyHelp":       "In Seerr, Jellyseerr or Overseerr: Settings → General → API Key. It belongs to the application, not to a user, and it does not expire until you generate a new one.",
				"server":        "Seerr server",
				"requests":      "Seerr: requests",
				"requestsHelp":  "Shows how many requests wait for approval, and how many are approved, being processed, available or declined. Only signed-in users see this card.",
				"recent":        "Seerr: recent requests",
				"recentHelp":    "Shows the titles requested last, each linking to the title in Seerr. Only signed-in users see this card. With login on and Allow actions ticked on the connection, signed-in users can also approve or decline requests that wait for approval.",
				"filter":        "Which requests",
				"filterPending": "Waiting for approval",
				"filterAll":     "All requests",
				"limit":         "Requests shown",
				"showUsers":     "Show who asked",
				"showUsersHelp": "Shows the name of the user who requested each title, as set in Seerr. Off by default: the names are then not even loaded into the card.",
				"count.pending": "Pending", "count.approved": "Approved", "count.processing": "Processing",
				"count.available": "Available", "count.declined": "Declined",
			},
			"es": {
				"connection":    "Servidor Seerr",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Seerr, Jellyseerr u Overseerr, p. ej. http://192.168.1.10:5055 o https://peticiones.example.com.",
				"key":           "Clave de la API",
				"keyHelp":       "En Seerr, Jellyseerr u Overseerr: Ajustes → General → Clave de API. Es de la aplicación, no de un usuario, y no caduca hasta que generes otra.",
				"server":        "Servidor Seerr",
				"requests":      "Seerr: peticiones",
				"requestsHelp":  "Muestra cuántas peticiones esperan aprobación y cuántas están aprobadas, en proceso, disponibles o rechazadas. Solo los usuarios con sesión ven esta tarjeta.",
				"recent":        "Seerr: peticiones recientes",
				"recentHelp":    "Muestra los últimos títulos pedidos, cada uno con un enlace al título en Seerr. Solo los usuarios con sesión ven esta tarjeta. Con el inicio de sesión activado y «Permitir acciones» marcado en la conexión, los usuarios con sesión también pueden aprobar o rechazar las peticiones que esperan aprobación.",
				"filter":        "Qué peticiones",
				"filterPending": "Esperando aprobación",
				"filterAll":     "Todas las peticiones",
				"limit":         "Peticiones mostradas",
				"showUsers":     "Mostrar quién pide",
				"showUsersHelp": "Muestra el nombre del usuario que pidió cada título, tal como está en Seerr. Desactivado por defecto: entonces los nombres ni siquiera se cargan en la tarjeta.",
				"count.pending": "Pendientes", "count.approved": "Aprobadas", "count.processing": "En proceso",
				"count.available": "Disponibles", "count.declined": "Rechazadas",
			},
		},
	}
}

type options struct {
	Filter    string `json:"filter"`
	Limit     int    `json:"limit"`
	ShowUsers bool   `json:"showUsers"`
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
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration.
func (Seerr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, berr := baseURL(card.Connection)
	o := options{Filter: defaultFilter, Limit: defaultLimit}
	oerr := json.Unmarshal(card.Options, &o)
	if o.Filter == "" {
		o.Filter = defaultFilter
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if berr != nil || oerr != nil || o.Limit < 1 || o.Limit > maxLimit || o.Filter != "pending" && o.Filter != "all" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(berr, oerr)}
	}
	switch card.Type {
	case "seerr.requests":
		return requests(ctx, env, base)
	case "seerr.recent":
		return recent(ctx, env, base, o)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET
// /api/v1/request/count, refused without a valid key.
func (Seerr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base.JoinPath("api", "v1", "request", "count").String())
	if err != nil {
		return err
	}
	_, _, err = parseCount(body, base)
	return err
}

func requests(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	body, err := get(ctx, env, base.JoinPath("api", "v1", "request", "count").String())
	if err != nil {
		return integration.Value{}, err
	}
	data, pending, err := parseCount(body, base)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: &integration.Stat{Value: strconv.FormatInt(pending, 10)}, Data: raw}, nil
}

// parseCount reads the answer of GET /api/v1/request/count: the counts that
// are present and not negative, with links into Seerr's request list, and
// the pending count for the stat.
func parseCount(body []byte, base *url.URL) (integration.CountsData, int64, error) {
	var r struct {
		Pending    *int64 `json:"pending"`
		Approved   *int64 `json:"approved"`
		Processing *int64 `json:"processing"`
		Available  *int64 `json:"available"`
		Declined   *int64 `json:"declined"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.CountsData{}, 0, invalid(err)
	}
	if r.Pending == nil || *r.Pending < 0 {
		return integration.CountsData{}, 0, invalid(errors.New("count without a valid pending"))
	}
	list := base.String() + "/requests"
	data := integration.CountsData{Items: []integration.CountItem{}}
	for _, c := range []struct {
		key, filter string
		n           *int64
	}{
		{"count.pending", "pending", r.Pending},
		{"count.approved", "approved", r.Approved},
		{"count.processing", "processing", r.Processing},
		{"count.available", "available", r.Available},
		{"count.declined", "", r.Declined},
	} {
		if c.n == nil || *c.n < 0 {
			continue
		}
		link := list
		if c.filter != "" {
			link += "?filter=" + c.filter
		}
		data.Items = append(data.Items, integration.CountItem{LabelKey: c.key, Value: *c.n, URL: link})
	}
	return data, *r.Pending, nil
}

type listData struct {
	Items []listItem `json:"items"`
}

type listItem struct {
	// ID is the Seerr request id of a pending request: the target of its
	// approve and decline actions (M17d). Decided requests have none.
	ID      string `json:"id,omitempty"`
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level,omitempty"`
}

// mediaRequest is what is read of one MediaRequest of GET /api/v1/request.
type mediaRequest struct {
	ID        int64  `json:"id"`
	Status    int    `json:"status"`
	CreatedAt string `json:"createdAt"`
	Type      string `json:"type"`
	Is4K      bool   `json:"is4k"`
	Media     struct {
		MediaType string          `json:"mediaType"`
		TmdbID    json.RawMessage `json:"tmdbId"`
	} `json:"media"`
	RequestedBy struct {
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
	} `json:"requestedBy"`
}

// kind is "movie" or "tv" (type first, media.mediaType as the fallback), or
// "" for anything else.
func (m mediaRequest) kind() string {
	for _, k := range []string{m.Type, m.Media.MediaType} {
		if k == "movie" || k == "tv" {
			return k
		}
	}
	return ""
}

// userName is the display name, or "" when Seerr has none: without a
// username it falls back to the e-mail address, which must never reach the
// board (so a name that is empty, equals the e-mail or contains "@" is dropped).
func (m mediaRequest) userName() string {
	n := strings.TrimSpace(m.RequestedBy.DisplayName)
	if strings.Contains(n, "@") || strings.EqualFold(n, strings.TrimSpace(m.RequestedBy.Email)) {
		return ""
	}
	return n
}

// tmdbID is the positive integer id, or 0.
func (m mediaRequest) tmdbID() int64 {
	id, err := strconv.ParseInt(string(m.Media.TmdbID), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

// parseRequests reads the answer of GET /api/v1/request: the first
// limit requests, in upstream order (kind and id are checked later).
func parseRequests(body []byte, limit int) ([]mediaRequest, error) {
	var r struct {
		Results *[]mediaRequest `json:"results"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if r.Results == nil {
		return nil, invalid(errors.New("no results array"))
	}
	var out []mediaRequest
	for _, m := range *r.Results {
		if len(out) == limit {
			break
		}
		out = append(out, m)
	}
	return out, nil
}

// title is what is read of GET /api/v1/movie/{id} and /api/v1/tv/{id}.
type title struct {
	Title        string `json:"title"`
	Name         string `json:"name"`
	ReleaseDate  string `json:"releaseDate"`
	FirstAirDate string `json:"firstAirDate"`
}

func recent(ctx context.Context, env integration.Env, base *url.URL, o options) (integration.Value, error) {
	u := base.JoinPath("api", "v1", "request")
	u.RawQuery = url.Values{
		"take":   {strconv.Itoa(o.Limit)},
		"skip":   {"0"},
		"filter": {o.Filter},
		"sort":   {"added"},
	}.Encode()
	body, err := get(ctx, env, u.String())
	if err != nil {
		return integration.Value{}, err
	}
	reqs, err := parseRequests(body, o.Limit)
	if err != nil {
		return integration.Value{}, err
	}
	titles := make([]*title, len(reqs))
	sem := make(chan struct{}, titleWorkers)
	var wg sync.WaitGroup
	for i, m := range reqs {
		kind, id := m.kind(), m.tmdbID()
		if kind == "" || id == 0 {
			continue
		}
		sem <- struct{}{}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Go(func() {
			defer func() { <-sem }()
			titles[i] = lookup(ctx, env, base, kind, id)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	data := listData{Items: []listItem{}}
	for i, m := range reqs {
		t := titles[i]
		if t == nil {
			continue
		}
		kind, id := m.kind(), m.tmdbID()
		name, date := t.Title, t.ReleaseDate
		if kind == "tv" {
			name, date = t.Name, t.FirstAirDate
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		it := listItem{Title: name, URL: base.String() + "/" + kind + "/" + strconv.FormatInt(id, 10), Source: year(date)}
		if m.Is4K {
			if it.Source != "" {
				it.Source += " · "
			}
			it.Source += "4K"
		}
		if ts, err := time.Parse(time.RFC3339Nano, m.CreatedAt); err == nil {
			it.Time = ts.UTC().Format(time.RFC3339)
		}
		if o.ShowUsers {
			it.Summary = m.userName()
		}
		if m.Status == 3 {
			it.Level = "warning"
		}
		if m.Status == statusPending && m.ID > 0 {
			it.ID = strconv.FormatInt(m.ID, 10)
		}
		data.Items = append(data.Items, it)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// lookup asks for the title of one request; nil when it cannot be had.
func lookup(ctx context.Context, env integration.Env, base *url.URL, kind string, id int64) *title {
	body, err := get(ctx, env, base.JoinPath("api", "v1", kind, strconv.FormatInt(id, 10)).String())
	if err != nil {
		return nil
	}
	var t title
	if json.Unmarshal(body, &t) != nil {
		return nil
	}
	return &t
}

// year is the first four digits of an ISO date, or "".
func year(date string) string {
	if len(date) < 4 {
		return ""
	}
	for _, c := range date[:4] {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return date[:4]
}

// get asks for u as JSON and returns the body of a 2xx answer, read with at
// most maxBodyBytes.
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
