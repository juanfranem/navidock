// Package paperless is the built-in "Paperless-ngx" integration (M14g1): how
// many documents a Paperless-ngx server holds and its newest documents. The
// API token is a connection secret the host injects as
// `Authorization: Token …` (ADR 0023); this package never sees it. Document
// titles are private, so the integration is private (guests get
// sign_in_required).
package paperless

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultLimit = 5
	maxLimit     = 20
	maxBodyBytes = 1 << 20
)

// Paperless implements integration.Integration and ConnectionTester.
type Paperless struct{}

// New returns the Paperless-ngx integration.
func New() Paperless { return Paperless{} }

// Manifest implements integration.Integration.
func (Paperless) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "paperless", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryApps,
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
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Token ",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "paperless.stats", LabelKey: "stats", View: "counts", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "statsHelp", Required: true},
			},
		}, {
			Type: "paperless.recent", LabelKey: "recent", View: "list", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "recentHelp", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":           "Paperless-ngx server",
				"url":                  "Server address",
				"urlHelp":              "The address you open Paperless-ngx at, e.g. http://192.168.1.10:8000 or https://docs.example.com.",
				"key":                  "API token",
				"keyHelp":              "In Paperless-ngx: open your user menu → My Profile → click the circular arrow to create the token. Use a user that can only view documents. The token does not expire until you re-create it.",
				"server":               "Paperless-ngx server",
				"stats":                "Paperless-ngx: library",
				"statsHelp":            "Shows how many documents Paperless-ngx holds and how many wait in the inbox, as far as the token's user may see.",
				"stats.documents":      "Documents",
				"stats.inbox":          "Inbox",
				"stats.correspondents": "Correspondents",
				"stats.tags":           "Tags",
				"stats.types":          "Document types",
				"recent":               "Paperless-ngx: recent",
				"recentHelp":           "Shows the documents added last, each linking to the document in Paperless-ngx. Only signed-in users see this card.",
				"limit":                "Documents shown",
			},
			"es": {
				"connection":           "Servidor Paperless-ngx",
				"url":                  "Dirección del servidor",
				"urlHelp":              "La dirección con la que abres Paperless-ngx, p. ej. http://192.168.1.10:8000 o https://docs.example.com.",
				"key":                  "Token de la API",
				"keyHelp":              "En Paperless-ngx: abre el menú de tu usuario → Mi perfil → pulsa la flecha circular para crear el token. Usa un usuario que solo pueda ver documentos. El token no caduca hasta que lo vuelvas a crear.",
				"server":               "Servidor Paperless-ngx",
				"stats":                "Paperless-ngx: biblioteca",
				"statsHelp":            "Muestra cuántos documentos tiene Paperless-ngx y cuántos esperan en la bandeja de entrada, según lo que pueda ver el usuario del token.",
				"stats.documents":      "Documentos",
				"stats.inbox":          "Entrada",
				"stats.correspondents": "Corresponsales",
				"stats.tags":           "Etiquetas",
				"stats.types":          "Tipos de documento",
				"recent":               "Paperless-ngx: recientes",
				"recentHelp":           "Muestra los últimos documentos añadidos, cada uno con un enlace al documento en Paperless-ngx. Solo los usuarios con sesión ven esta tarjeta.",
				"limit":                "Documentos mostrados",
			},
		},
	}
}

type options struct {
	Limit int `json:"limit"`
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
func (Paperless) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, berr := baseURL(card.Connection)
	var o options
	oerr := json.Unmarshal(card.Options, &o)
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if berr != nil || oerr != nil || o.Limit < 1 || o.Limit > maxLimit {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(berr, oerr)}
	}
	var data any
	switch card.Type {
	case "paperless.stats":
		body, err := get(ctx, env, base.JoinPath("api", "statistics").String()+"/")
		if err != nil {
			return integration.Value{}, err
		}
		if data, err = parseStats(body, base); err != nil {
			return integration.Value{}, err
		}
	case "paperless.recent":
		u := base.JoinPath("api", "documents")
		u.Path += "/"
		u.RawQuery = url.Values{
			"ordering":  {"-added"},
			"page_size": {strconv.Itoa(o.Limit)},
			"fields":    {"id,title,created,added"},
		}.Encode()
		body, err := get(ctx, env, u.String())
		if err != nil {
			return integration.Value{}, err
		}
		if data, err = parseDocuments(body, base, o.Limit); err != nil {
			return integration.Value{}, err
		}
	default:
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: GET
// /api/statistics/, refused without a valid token.
func (Paperless) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base.JoinPath("api", "statistics").String()+"/")
	if err != nil {
		return err
	}
	_, err = parseStats(body, base)
	return err
}

// parseStats reads the answer of GET /api/statistics/.
func parseStats(body []byte, base *url.URL) (integration.CountsData, error) {
	var r struct {
		Total          *int64  `json:"documents_total"`
		Inbox          int64   `json:"documents_inbox"`
		InboxTag       *int64  `json:"inbox_tag"`
		InboxTags      []int64 `json:"inbox_tags"`
		Tags           int64   `json:"tag_count"`
		Correspondents int64   `json:"correspondent_count"`
		Types          int64   `json:"document_type_count"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.CountsData{}, invalid(err)
	}
	if r.Total == nil || min(*r.Total, r.Inbox, r.Tags, r.Correspondents, r.Types) < 0 {
		return integration.CountsData{}, invalid(errors.New("statistics without a valid documents_total"))
	}
	docs := base.String() + "/documents"
	inbox := docs
	// documents_inbox counts every inbox tag, so the link lists them all.
	var ids []string
	for _, id := range r.InboxTags {
		if id > 0 && len(ids) < 20 {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}
	if len(ids) == 0 && r.InboxTag != nil && *r.InboxTag > 0 {
		ids = []string{strconv.FormatInt(*r.InboxTag, 10)}
	}
	if len(ids) > 0 {
		inbox += "?tags__id__in=" + strings.Join(ids, ",")
	}
	return integration.CountsData{Items: []integration.CountItem{
		{LabelKey: "stats.documents", Value: *r.Total, URL: docs},
		{LabelKey: "stats.inbox", Value: r.Inbox, URL: inbox},
		{LabelKey: "stats.correspondents", Value: r.Correspondents},
		{LabelKey: "stats.tags", Value: r.Tags},
		{LabelKey: "stats.types", Value: r.Types},
	}}, nil
}

type listData struct {
	Items []listItem `json:"items"`
}

type listItem struct {
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
	Time  string `json:"time,omitempty"`
}

// parseDocuments maps the paged answer of GET /api/documents/ to at most
// limit list items, in upstream order; base is the server's address, for
// links.
func parseDocuments(body []byte, base *url.URL, limit int) (listData, error) {
	var r struct {
		Results *[]struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
			Added string `json:"added"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return listData{}, invalid(err)
	}
	if r.Results == nil {
		return listData{}, invalid(errors.New("no results array"))
	}
	out := listData{Items: []listItem{}}
	for _, d := range *r.Results {
		if len(out.Items) == limit {
			break
		}
		title := strings.TrimSpace(d.Title)
		if title == "" || d.ID < 1 {
			continue
		}
		it := listItem{Title: title, URL: base.String() + "/documents/" + strconv.FormatInt(d.ID, 10) + "/details"}
		if t, err := time.Parse(time.RFC3339Nano, d.Added); err == nil {
			it.Time = t.UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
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
