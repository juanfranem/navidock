// Package downloadqueue is the built-in "downloads" integration (M18a, ADR
// 0071): one Downloads card that merges the queues of qBittorrent,
// Transmission and SABnzbd. It has no connection of its own: each of its
// optional connection fields names the integration whose connection it takes,
// and the host gives the card one client per connection (Env.ClientFor), each
// holding that connection's secret alone (ADR 0060). This package never sees a
// password, session or key.
//
// The helper internal/integration/downloads, which the three clients build on,
// is a different package: it is not an integration.
package downloadqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/deluge"
	"github.com/juanfranem/navidock/internal/integration/downloads"
	"github.com/juanfranem/navidock/internal/integration/nzbget"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/integration/sabnzbd"
	"github.com/juanfranem/navidock/internal/integration/transmission"
)

// maxItems is the longest `progress` a value may have (integration.CheckValue).
const maxItems = 50

// Queue implements integration.Integration and OptionsValidator.
type Queue struct{}

// New returns the downloads integration.
func New() Queue { return Queue{} }

// client is one download client the card can read, in field order.
type client struct {
	key, name string
	read      func(context.Context, *integration.Connection, integration.Env, downloads.Query) (downloads.Snapshot, error)
	// upload is whether the client reports an upload speed (SABnzbd does not).
	upload bool
	// authText is the English text of the warning row of a refused sign-in.
	authText string
}

var clients = []client{
	{"qbittorrent", "qBittorrent", qbittorrent.Read, true, "qBittorrent: check the user and password"},
	{"transmission", "Transmission", transmission.Read, true, "Transmission: check the user and password"},
	{"sabnzbd", "SABnzbd", sabnzbd.Read, false, "SABnzbd: check the API key"},
	{"nzbget", "NZBGet", nzbget.Read, false, "NZBGet: check the user and password"},
	{"deluge", "Deluge", deluge.Read, true, "Deluge: check the password"},
}

// Manifest implements integration.Integration.
func (Queue) Manifest() integration.Manifest {
	one, most := 1, downloads.MaxLimit
	fields := []integration.Field{}
	for _, c := range clients {
		fields = append(fields, integration.Field{Key: c.key, Type: integration.FieldConnection, LabelKey: c.key,
			HelpKey: "clientHelp", Integration: c.key})
	}
	fields = append(fields,
		integration.Field{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"downloading"`),
			Choices: []integration.Choice{{Value: "downloading", LabelKey: "showDownloading"}, {Value: "all", LabelKey: "showAll"}}},
		integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
			Default: json.RawMessage(strconv.Itoa(downloads.DefaultLimit))})

	i18n := downloads.Texts()
	i18n["en"]["queue"] = "Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)"
	i18n["es"]["queue"] = "Descargas (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)"
	i18n["en"]["clientHelp"] = "Optional. Leave it as “Not used” to skip this client; choose at least one. The server and its credential are the ones saved in Connections."
	i18n["es"]["clientHelp"] = "Opcional. Déjalo en «No usar» para omitir este cliente; elige al menos uno. El servidor y su credencial son los guardados en Conexiones."
	for _, c := range clients {
		i18n["en"][c.key] = c.name + " server"
		i18n["es"][c.key] = "Servidor " + c.name
		i18n["en"][c.key+"Down"], i18n["es"][c.key+"Down"] = c.name+" did not answer", c.name+" no responde"
	}
	i18n["en"]["qbittorrentAuth"], i18n["es"]["qbittorrentAuth"] = "qBittorrent: check the user and password", "qBittorrent: revisa el usuario y la contraseña"
	i18n["en"]["transmissionAuth"], i18n["es"]["transmissionAuth"] = "Transmission: check the user and password", "Transmission: revisa el usuario y la contraseña"
	i18n["en"]["sabnzbdAuth"], i18n["es"]["sabnzbdAuth"] = "SABnzbd: check the API key", "SABnzbd: revisa la clave de la API"
	i18n["en"]["nzbgetAuth"], i18n["es"]["nzbgetAuth"] = "NZBGet: check the user and password", "NZBGet: revisa el usuario y la contraseña"
	i18n["en"]["delugeAuth"], i18n["es"]["delugeAuth"] = "Deluge: check the password", "Deluge: revisa la contraseña"
	return integration.Manifest{
		ID: "downloads", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryDownloads,
		// The titles are raw torrent and release names: guests see nothing, as
		// with the three clients (ADR 0062).
		Private: true,
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0032), as the clients' own cards.
			Type: "downloads.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2, Fields: fields,
		}},
		I18n: i18n,
	}
}

// ValidateOptions implements integration.OptionsValidator: at least one client.
func (Queue) ValidateOptions(_ string, options json.RawMessage, path string) []integration.Problem {
	var values map[string]json.RawMessage
	_ = json.Unmarshal(options, &values)
	if len(chosen(values)) > 0 {
		return nil
	}
	var out []integration.Problem
	for _, c := range clients {
		out = append(out, integration.Problem{Path: path + "." + c.key, Code: "required"})
	}
	return out
}

// chosen returns the clients whose field is filled.
func chosen(values map[string]json.RawMessage) []client {
	var out []client
	for _, c := range clients {
		var id string
		if json.Unmarshal(values[c.key], &id) == nil && strings.TrimSpace(id) != "" {
			out = append(out, c)
		}
	}
	return out
}

// item is one row of the `progress` view.
type item struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
}

// outcome is what one client gave.
type outcome struct {
	snap downloads.Snapshot
	err  error
}

// Fetch implements integration.Integration: one Read per chosen client, each
// through that client's own HTTP client, merged and ranked. A client that
// fails shows as one warning row; only when every chosen client fails is the
// card an error.
func (Queue) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	limit, show, err := downloads.LimitOf(card.Options)
	if err != nil {
		return integration.Value{}, err
	}
	if show == "" {
		show = "downloading"
	}
	if show != "downloading" && show != "all" || card.Type != "downloads.queue" {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown option")}
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(card.Options, &values) != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("bad options")}
	}
	picked := chosen(values)
	if len(picked) == 0 || env.ClientFor == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no client chosen")}
	}
	for _, c := range picked {
		if _, ok := card.Connections[c.key]; !ok {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("no connection for %s", c.key)}
		}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	q := downloads.Query{Show: show, Limit: downloads.MaxLimit, Now: now()}

	results := make([]outcome, len(picked))
	var wg sync.WaitGroup
	for i, c := range picked {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = readClient(ctx, c, card.Connections[c.key], env, q)
		}()
	}
	wg.Wait()

	var warnings []item
	var merged []downloads.Item
	var firstErr error
	var down, up float64
	failed, reportsUp := 0, false
	for i, c := range picked {
		r := results[i]
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			warnings = append(warnings, warning(c, r.err))
			continue
		}
		down += r.snap.Down
		up += r.snap.Up
		reportsUp = reportsUp || c.upload
		for _, it := range r.snap.Items {
			it.Subtitle = c.name + withSpeed(it.Subtitle)
			merged = append(merged, it)
		}
	}
	if failed == len(picked) {
		return integration.Value{}, firstErr
	}
	// Warning rows come first and do not count against the limit, but the
	// whole list stays within what the view allows.
	ranked := downloads.Rank(merged, min(limit, maxItems-len(warnings)))
	rows := warnings
	for _, it := range ranked {
		rows = append(rows, item{Title: it.Title, Subtitle: it.Subtitle, Summary: it.Summary, Progress: it.Progress, State: it.State, ETA: it.ETA})
	}
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{rows})
	if err != nil {
		return integration.Value{}, err
	}
	v, u := downloads.Speed(down)
	stat := &integration.Stat{Value: v, Unit: u}
	if reportsUp {
		stat.Label = "↑ " + downloads.SpeedText(up)
	}
	return integration.Value{Data: data, Stat: stat}, nil
}

// withSpeed is the client's own subtitle (its speed) after the client's name.
func withSpeed(subtitle string) string {
	if subtitle == "" {
		return ""
	}
	return " · " + subtitle
}

// readClient reads one client through the HTTP client the host built for its
// connection.
func readClient(ctx context.Context, c client, conn integration.Connection, env integration.Env, q downloads.Query) outcome {
	hc, err := env.ClientFor(c.key)
	if err != nil {
		return outcome{err: err}
	}
	e := env
	e.HTTP, e.NewHTTP, e.ClientFor = hc, nil, nil
	snap, err := c.read(ctx, &conn, e, q)
	return outcome{snap: snap, err: err}
}

// warning is the row of a client that failed: fixed texts, never an upstream
// message. A credential problem points at the credential; anything else says
// the client is down.
func warning(c client, err error) item {
	key, title := c.key+"Down", c.name+" did not answer"
	var e *integration.Error
	if errors.As(err, &e) && (e.Code == integration.CodeMissingSecret || e.Code == integration.CodeUpstreamUnauthorized) {
		key, title = c.key+"Auth", c.authText
	}
	return item{Title: title, TitleKey: key, State: "warning"}
}
