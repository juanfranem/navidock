// Package nowplayingcard is the built-in "nowplaying" integration (M18d): one
// Now playing card that merges what Jellyfin, Plex and Emby servers are
// playing. It has no connection of its own: each optional connection field
// names the integration whose connection it takes, and the host gives the card
// one client per connection (Env.ClientFor), each holding that connection's
// secret alone (ADR 0060, ADR 0071). This package never sees a key or token.
//
// The sessions are read with the exported Read of each source package, so
// their own cards do not change. The shared shape is in package nowplaying,
// which is not an integration.
package nowplayingcard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/emby"
	"github.com/juanfranem/navidock/internal/integration/jellyfin"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
	"github.com/juanfranem/navidock/internal/integration/plex"
)

const (
	defaultLimit = 10
	maxLimit     = 50
	// maxItems is the longest `progress` a value may have (integration.CheckValue).
	maxItems    = 50
	sessionType = "nowplaying.sessions"
)

// Card implements integration.Integration.
type Card struct{}

// New returns the now playing integration.
func New() Card { return Card{} }

// server is one media server product the card can read, in field order.
type server struct {
	key, name string
	read      func(context.Context, *integration.Connection, integration.Env, bool) ([]nowplaying.Session, error)
	// keyText is the English text of the warning row of a refused credential.
	keyText string
}

var servers = []server{
	{"jellyfin", "Jellyfin", jellyfin.Read, "Jellyfin: check the API key"},
	{"plex", "Plex", plex.Read, "Plex: check the token"},
	{"emby", "Emby", emby.Read, "Emby: check the API key"},
}

// Manifest implements integration.Integration.
func (Card) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	fields := []integration.Field{}
	for _, s := range servers {
		fields = append(fields, integration.Field{Key: s.key, Type: integration.FieldConnection, LabelKey: s.key,
			HelpKey: "serverHelp", Integration: s.key})
	}
	fields = append(fields,
		integration.Field{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
			Default: json.RawMessage("false")},
		integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
			Default: json.RawMessage(strconv.Itoa(defaultLimit))})
	en := map[string]string{
		"sessions":      "Now playing (Jellyfin, Plex, Emby)",
		"serverHelp":    "Optional. Leave it as “Not used” to skip this server; choose at least one. The server and its credential are the ones saved in Connections.",
		"showUsers":     "Show users and devices",
		"showUsersHelp": "Adds the user and device names to each row. Off by default.",
		"limit":         "Items shown",
	}
	es := map[string]string{
		"sessions":      "Reproduciendo ahora (Jellyfin, Plex, Emby)",
		"serverHelp":    "Opcional. Déjalo en «No usar» para omitir este servidor; elige al menos uno. El servidor y su credencial son los guardados en Conexiones.",
		"showUsers":     "Mostrar usuarios y dispositivos",
		"showUsersHelp": "Añade el nombre del usuario y del dispositivo a cada fila. Desactivado por defecto.",
		"limit":         "Elementos mostrados",
	}
	for _, s := range servers {
		en[s.key], es[s.key] = s.name+" server", "Servidor "+s.name
		en[s.key+"Down"], es[s.key+"Down"] = s.name+" did not answer", s.name+" no responde"
		en[s.key+"Auth"] = s.keyText
	}
	es["jellyfinAuth"] = "Jellyfin: revisa la clave de la API"
	es["plexAuth"] = "Plex: revisa el token"
	es["embyAuth"] = "Emby: revisa la clave de la API"
	return integration.Manifest{
		ID: "nowplaying", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		// Plex's now playing is private (ADR 0065) and the merged card is as
		// private as its strictest source (ADR 0061 Q3 = B, as M18c).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026), as the sources' own cards.
			Type: sessionType, LabelKey: "sessions", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2, Fields: fields,
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

type options struct {
	ShowUsers bool `json:"showUsers"`
	Limit     int  `json:"limit"`
}

// chosen returns the servers whose field is filled.
func chosen(values map[string]json.RawMessage) []server {
	var out []server
	for _, s := range servers {
		var id string
		if json.Unmarshal(values[s.key], &id) == nil && strings.TrimSpace(id) != "" {
			out = append(out, s)
		}
	}
	return out
}

// ValidateOptions implements integration.OptionsValidator: at least one server.
func (Card) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	if len(chosen(values)) > 0 {
		return nil
	}
	var out []integration.Problem
	for _, s := range servers {
		out = append(out, integration.Problem{Path: path + "." + s.key, Code: "required"})
	}
	return out
}

// item is one row of the `progress` view.
type item struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
}

// outcome is what one server gave.
type outcome struct {
	sessions []nowplaying.Session
	err      error
}

// Fetch implements integration.Integration: one Read per chosen server, each
// through that server's own HTTP client, merged by source, then user. A
// server that fails shows as one warning row; only when every chosen server
// fails is the card an error.
func (Card) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	var values map[string]json.RawMessage
	if json.Unmarshal(card.Options, &o) != nil || json.Unmarshal(card.Options, &values) != nil || card.Type != sessionType {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("bad options")}
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if o.Limit < 1 || o.Limit > maxLimit {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("limit out of range")}
	}
	picked := chosen(values)
	if len(picked) == 0 || env.ClientFor == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no server chosen")}
	}
	for _, s := range picked {
		if _, ok := card.Connections[s.key]; !ok {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("no connection for %s", s.key)}
		}
	}

	results := make([]outcome, len(picked))
	var wg sync.WaitGroup
	for i, s := range picked {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = readServer(ctx, s, card.Connections[s.key], env, o.ShowUsers)
		}()
	}
	wg.Wait()

	var warnings, merged []item
	var firstErr error
	failed := 0
	for i, s := range picked {
		r := results[i]
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			warnings = append(warnings, warning(s, r.err))
			continue
		}
		name := strings.TrimSpace(card.Connections[s.key].Name)
		if name == "" {
			name = s.name
		}
		// Within a server: by user (the subtitle), then title. The servers keep
		// the field order.
		sessions := slices.Clone(r.sessions)
		slices.SortStableFunc(sessions, func(a, b nowplaying.Session) int {
			return strings.Compare(a.Subtitle+"\x00"+a.Title, b.Subtitle+"\x00"+b.Title)
		})
		for _, ses := range sessions {
			sub := name
			if ses.Subtitle != "" {
				sub += " · " + ses.Subtitle
			}
			merged = append(merged, item{Title: ses.Title, Subtitle: sub, Summary: ses.Summary, URL: ses.URL,
				Progress: ses.Progress, State: ses.State, ETA: ses.ETA})
		}
	}
	if failed == len(picked) {
		return integration.Value{}, firstErr
	}
	total := len(merged)
	// Warning rows come first and do not count against the limit, but the
	// whole list stays within what the view allows.
	if keep := min(o.Limit, maxItems-len(warnings)); len(merged) > keep {
		merged = merged[:keep]
	}
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{append(warnings, merged...)})
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(total)}}, nil
}

// readServer reads one server through the HTTP client the host built for its
// connection. A panic is that server's error, never a crash of the card.
func readServer(ctx context.Context, s server, conn integration.Connection, env integration.Env, showUsers bool) (res outcome) {
	defer func() {
		if recover() != nil {
			res = outcome{err: &integration.Error{Code: integration.CodeInvalidResponse}}
		}
	}()
	hc, err := env.ClientFor(s.key)
	if err != nil {
		return outcome{err: err}
	}
	e := env
	e.HTTP, e.NewHTTP, e.ClientFor = hc, nil, nil
	ses, err := s.read(ctx, &conn, e, showUsers)
	return outcome{sessions: ses, err: err}
}

// warning is the row of a server that failed: fixed texts, never an upstream
// message. A credential problem points at the credential; anything else says
// the server is down.
func warning(s server, err error) item {
	key, title := s.key+"Down", s.name+" did not answer"
	var e *integration.Error
	if errors.As(err, &e) && (e.Code == integration.CodeMissingSecret || e.Code == integration.CodeUpstreamUnauthorized) {
		key, title = s.key+"Auth", s.keyText
	}
	return item{Title: title, TitleKey: key, State: "warning"}
}
