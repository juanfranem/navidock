// Package arrupcoming is the built-in "arr" integration (M12c, ADR 0060): one
// Upcoming card that merges the calendars of Sonarr, Radarr and Lidarr. It
// has no connection of its own: each of its three optional connection fields
// names the integration whose connection it takes, and the host gives the
// card one client per connection (Env.ClientFor), each holding that
// connection's API key alone. This package never sees a key.
//
// The helper internal/integration/arr, which the three apps build on, is a
// different package: it is not an integration.
package arrupcoming

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
	"github.com/juanfranem/navidock/internal/integration/lidarr"
	"github.com/juanfranem/navidock/internal/integration/radarr"
	"github.com/juanfranem/navidock/internal/integration/sonarr"
)

const (
	defaultLimit = 10
	maxLimit     = 50
	defaultDays  = 7
	maxDays      = 30
	// maxItems is the longest `list` a value may have (integration.CheckValue).
	maxItems = 50
)

// Upcoming implements integration.Integration and OptionsValidator.
type Upcoming struct{}

// New returns the arr integration.
func New() Upcoming { return Upcoming{} }

// application is one app the card can read, in field order.
type application struct {
	key, name, api string
	// query is the app's own extra calendar parameters (the embedded series
	// or artist the mapping needs).
	query url.Values
}

var apps = []application{
	{"sonarr", "Sonarr", arr.APIv3, url.Values{"includeSeries": {"true"}}},
	{"radarr", "Radarr", arr.APIv3, nil},
	{"lidarr", "Lidarr", arr.APIv1, url.Values{"includeArtist": {"true"}}},
}

// Manifest implements integration.Integration.
func (Upcoming) Manifest() integration.Manifest {
	one, mostDays, mostLimit := 1, maxDays, maxLimit
	fields := []integration.Field{}
	for _, a := range apps {
		fields = append(fields, integration.Field{Key: a.key, Type: integration.FieldConnection, LabelKey: a.key,
			HelpKey: "appHelp", Integration: a.key})
	}
	fields = append(fields,
		integration.Field{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
			Default: json.RawMessage(strconv.Itoa(defaultDays))},
		integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &mostLimit,
			Default: json.RawMessage(strconv.Itoa(defaultLimit))})

	en := map[string]string{
		"upcoming": "Upcoming (Sonarr, Radarr, Lidarr)",
		"sonarr":   "Sonarr server",
		"radarr":   "Radarr server",
		"lidarr":   "Lidarr server",
		"appHelp":  "Optional. Leave it as “Not used” to skip this app; choose at least one. The server and its API key are the ones saved in Connections.",
		"days":     "Days ahead",
		"limit":    "Items shown",
	}
	es := map[string]string{
		"upcoming": "Próximos estrenos (Sonarr, Radarr, Lidarr)",
		"sonarr":   "Servidor Sonarr",
		"radarr":   "Servidor Radarr",
		"lidarr":   "Servidor Lidarr",
		"appHelp":  "Opcional. Déjalo en «No usar» para omitir esta app; elige al menos una. El servidor y su clave de la API son los guardados en Conexiones.",
		"days":     "Días por delante",
		"limit":    "Elementos mostrados",
	}
	for _, a := range apps {
		en[a.key+"Down"], es[a.key+"Down"] = a.name+" did not answer", a.name+" no responde"
		en[a.key+"Key"], es[a.key+"Key"] = a.name+": check the API key", a.name+": revisa la clave de la API"
	}
	return integration.Manifest{
		ID: "arr", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Cards: []integration.CardSpec{{
			// A partial result is a success for the cache, so the TTL is also how
			// soon an app that recovered shows up again.
			Type: "arr.upcoming", LabelKey: "upcoming", View: "list", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 2, Fields: fields,
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

// ValidateOptions implements integration.OptionsValidator: at least one app.
func (Upcoming) ValidateOptions(_ string, options json.RawMessage, path string) []integration.Problem {
	var values map[string]json.RawMessage
	_ = json.Unmarshal(options, &values)
	if len(chosen(values)) > 0 {
		return nil
	}
	var out []integration.Problem
	for _, a := range apps {
		out = append(out, integration.Problem{Path: path + "." + a.key, Code: "required"})
	}
	return out
}

// chosen returns the apps whose field is filled.
func chosen(values map[string]json.RawMessage) []application {
	var out []application
	for _, a := range apps {
		var id string
		if json.Unmarshal(values[a.key], &id) == nil && strings.TrimSpace(id) != "" {
			out = append(out, a)
		}
	}
	return out
}

type options struct {
	Days  int `json:"days"`
	Limit int `json:"limit"`
}

// item is one row of the `list` view.
type item struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	URL      string `json:"url,omitempty"`
	Source   string `json:"source,omitempty"`
	Time     string `json:"time,omitempty"`
	Level    string `json:"level,omitempty"`
}

// outcome is what one app gave.
type outcome struct {
	items []item
	err   error
}

// Fetch implements integration.Integration: one calendar request per chosen
// app, each through that app's own client, merged and sorted by time. An app
// that fails shows as one warning row; only when every chosen app fails is
// the card an error.
func (Upcoming) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	var values map[string]json.RawMessage
	if err := json.Unmarshal(card.Options, &o); err != nil || json.Unmarshal(card.Options, &values) != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("bad options")}
	}
	if o.Days == 0 {
		o.Days = defaultDays
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if o.Limit < 1 || o.Limit > maxLimit || o.Days < 1 || o.Days > maxDays {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("options out of range")}
	}
	picked := chosen(values)
	if len(picked) == 0 || env.ClientFor == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no app chosen")}
	}
	for _, a := range picked {
		if _, ok := card.Connections[a.key]; !ok {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("no connection for %s", a.key)}
		}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	at := now()

	results := make([]outcome, len(picked))
	var wg sync.WaitGroup
	for i, a := range picked {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = readApp(ctx, a, card.Connections[a.key], env, at, o.Days)
		}()
	}
	wg.Wait()

	var warnings, merged []item
	var firstErr error
	failed := 0
	for i, a := range picked {
		r := results[i]
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			warnings = append(warnings, warning(a, r.err))
			continue
		}
		merged = append(merged, r.items...)
	}
	if failed == len(picked) {
		return integration.Value{}, firstErr
	}
	slices.SortStableFunc(merged, func(x, y item) int {
		return cmp.Or(cmp.Compare(x.Time, y.Time), cmp.Compare(x.Title, y.Title))
	})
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
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(total)}}, nil
}

// readApp reads one app's calendar through the client the host built for its
// connection and maps it with the app's own calendar mapping.
func readApp(ctx context.Context, a application, conn integration.Connection, env integration.Env, now time.Time, days int) outcome {
	client, err := env.ClientFor(a.key)
	if err != nil {
		return outcome{err: err}
	}
	e := env
	e.HTTP, e.NewHTTP, e.ClientFor = client, nil, nil
	c, err := arr.NewClient(&conn, e, a.api)
	if err != nil {
		return outcome{err: err}
	}
	entries, err := c.Calendar(ctx, now, days, a.query)
	if err != nil {
		return outcome{err: err}
	}
	var mapped []arr.ListItem
	switch a.key {
	case "sonarr":
		mapped, err = sonarr.CalendarItems(entries, c.Base)
	case "radarr":
		start, end := arr.Window(now, days)
		// "any": each movie once, at its earliest date in the window.
		mapped, err = radarr.CalendarItems(entries, c.Base, "any", start, end)
	case "lidarr":
		mapped, err = lidarr.CalendarItems(entries, c.Base)
	}
	if err != nil {
		return outcome{err: err}
	}
	out := make([]item, 0, len(mapped))
	for _, m := range mapped {
		src := a.name
		if m.Source != "" {
			src += " · " + m.Source
		}
		out = append(out, item{Title: m.Title, URL: m.URL, Source: src, Time: m.Time})
	}
	return outcome{items: out}
}

// Row is one upcoming release as the merged Agenda card (M18c) reads it.
type Row struct{ Title, URL, Source, Time string }

// Read reads the calendar of the app named key ("sonarr", "radarr" or
// "lidarr") through env.ClientFor, exactly as the Upcoming card does.
func Read(ctx context.Context, key string, conn integration.Connection, env integration.Env, now time.Time, days int) ([]Row, error) {
	i := slices.IndexFunc(apps, func(a application) bool { return a.key == key })
	if i < 0 || env.ClientFor == nil {
		return nil, &integration.Error{Code: integration.CodeNotConfigured}
	}
	r := readApp(ctx, apps[i], conn, env, now, days)
	if r.err != nil {
		return nil, r.err
	}
	out := make([]Row, len(r.items))
	for j, it := range r.items {
		out[j] = Row{Title: it.Title, URL: it.URL, Source: it.Source, Time: it.Time}
	}
	return out, nil
}

// warning is the row of an app that failed: fixed texts, never an upstream
// message. A key problem points at the key; anything else says it is down.
func warning(a application, err error) item {
	key, title := a.key+"Down", a.name+" did not answer"
	var e *integration.Error
	if errors.As(err, &e) && (e.Code == integration.CodeMissingSecret || e.Code == integration.CodeUpstreamUnauthorized) {
		key, title = a.key+"Key", a.name+": check the API key"
	}
	return item{Title: title, TitleKey: key, Level: "warning"}
}
