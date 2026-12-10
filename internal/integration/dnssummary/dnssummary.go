// Package dnssummary is the built-in "dns" integration (M18b, ADR 0072): one
// DNS card that adds up a Pi-hole, an AdGuard Home and a Technitium DNS server. It has no
// connection of its own: each of its optional connection fields names the
// integration whose connection it takes, and the host gives the card one
// client per connection (Env.ClientFor), each holding that connection's secret
// and session alone (ADR 0060, ADR 0062). This package never sees a password,
// session or sign-in, and adds none: Pi-hole's session and sign-in budget stay
// the host's and are shared with the single cards.
package dnssummary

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
	"github.com/juanfranem/navidock/internal/integration/adguard"
	"github.com/juanfranem/navidock/internal/integration/dnsstats"
	"github.com/juanfranem/navidock/internal/integration/pihole"
	"github.com/juanfranem/navidock/internal/integration/technitium"
)

// Summary implements integration.Integration and OptionsValidator.
type Summary struct{}

// New returns the DNS integration.
func New() Summary { return Summary{} }

// source is one DNS server the card can read, in field order.
type source struct {
	key, name string
	read      func(context.Context, *integration.Connection, integration.Env) (dnsstats.Snapshot, error)
	// authText is the English text of the warning row of a refused sign-in.
	authText string
}

var sources = []source{
	{"pihole", "Pi-hole", pihole.Read, "Pi-hole: check the password"},
	{"adguard", "AdGuard Home", adguard.Read, "AdGuard Home: check the user and password"},
	{"technitium", "Technitium DNS", technitium.Read, "Technitium DNS: check the API token"},
}

// Manifest implements integration.Integration.
func (Summary) Manifest() integration.Manifest {
	fields := []integration.Field{}
	for _, s := range sources {
		fields = append(fields, integration.Field{Key: s.key, Type: integration.FieldConnection, LabelKey: s.key,
			HelpKey: "clientHelp", Integration: s.key})
	}
	en := map[string]string{
		"summary":    "DNS (Pi-hole, AdGuard Home, Technitium)",
		"clientHelp": "Optional. Leave it as “Not used” to skip this server; choose at least one. The server and its credential are the ones saved in Connections. Each row shows queries · blocked · share blocked.",
		"total":      "Total",
	}
	es := map[string]string{
		"summary":    "DNS (Pi-hole, AdGuard Home, Technitium)",
		"clientHelp": "Opcional. Déjalo en «No usar» para omitir este servidor; elige al menos uno. El servidor y su credencial son los guardados en Conexiones. Cada fila muestra consultas · bloqueadas · porcentaje bloqueado.",
		"total":      "Total",
	}
	for _, s := range sources {
		en[s.key], es[s.key] = s.name+" server", "Servidor "+s.name
		en[s.key+"Down"], es[s.key+"Down"] = s.name+" did not answer", s.name+" no responde"
		en[s.key+"Auth"] = s.authText
	}
	es["piholeAuth"] = "Pi-hole: revisa la contraseña"
	es["adguardAuth"] = "AdGuard Home: revisa el usuario y la contraseña"
	es["technitiumAuth"] = "Technitium DNS: revisa el token de API"
	return integration.Manifest{
		ID: "dns", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		// All sources are public: the rows hold counts only (ADR 0072).
		Cards: []integration.CardSpec{{
			Type: "dns.summary", LabelKey: "summary", View: "list", Stat: true,
			TTL: time.Minute, W: 2, H: 2, Fields: fields,
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

// ValidateOptions implements integration.OptionsValidator: at least one server.
func (Summary) ValidateOptions(_ string, options json.RawMessage, path string) []integration.Problem {
	var values map[string]json.RawMessage
	_ = json.Unmarshal(options, &values)
	if len(chosen(values)) > 0 {
		return nil
	}
	var out []integration.Problem
	for _, s := range sources {
		out = append(out, integration.Problem{Path: path + "." + s.key, Code: "required"})
	}
	return out
}

// chosen returns the sources whose field is filled.
func chosen(values map[string]json.RawMessage) []source {
	var out []source
	for _, s := range sources {
		var id string
		if json.Unmarshal(values[s.key], &id) == nil && strings.TrimSpace(id) != "" {
			out = append(out, s)
		}
	}
	return out
}

// item is one row of the `list` view.
type item struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	URL      string `json:"url,omitempty"`
	Source   string `json:"source,omitempty"`
	Level    string `json:"level,omitempty"`
}

// outcome is what one source gave.
type outcome struct {
	snap dnsstats.Snapshot
	err  error
}

// Fetch implements integration.Integration: one Read per chosen server, each
// through that server's own HTTP client. A server that fails shows as one
// warning row; only when every chosen server fails is the card an error.
func (Summary) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var values map[string]json.RawMessage
	if card.Type != "dns.summary" || json.Unmarshal(card.Options, &values) != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card or bad options")}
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
			results[i] = readSource(ctx, s, card.Connections[s.key], env)
		}()
	}
	wg.Wait()

	var warnings, servers []item
	var firstErr error
	var queries, blocked int64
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
		queries += r.snap.Queries
		blocked += r.snap.Blocked
		servers = append(servers, item{Title: s.name, URL: r.snap.URL, Source: summaryText(r.snap.Queries, r.snap.Blocked, r.snap.Share)})
	}
	if failed == len(picked) {
		return integration.Value{}, firstErr
	}
	rows := warnings
	if len(servers) > 1 {
		rows = append(rows, item{Title: "Total", TitleKey: "total", Source: summaryText(queries, blocked, dnsstats.ShareOf(queries, blocked))})
	}
	rows = append(rows, servers...)
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{rows})
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: data}
	if queries > 0 {
		v.Stat = &integration.Stat{Value: strconv.FormatFloat(dnsstats.ShareOf(queries, blocked), 'f', 1, 64), Unit: "%"}
	}
	return v, nil
}

// summaryText is "queries · blocked · share %": numbers only, so it needs no
// translation.
func summaryText(queries, blocked int64, share float64) string {
	return fmt.Sprintf("%d · %d · %.1f %%", queries, blocked, share)
}

// readSource reads one server through the HTTP client the host built for its
// connection.
func readSource(ctx context.Context, s source, conn integration.Connection, env integration.Env) outcome {
	hc, err := env.ClientFor(s.key)
	if err != nil {
		return outcome{err: err}
	}
	e := env
	e.HTTP, e.NewHTTP, e.ClientFor = hc, nil, nil
	snap, err := s.read(ctx, &conn, e)
	return outcome{snap: snap, err: err}
}

// warning is the row of a server that failed: fixed texts, never an upstream
// message. A credential problem points at the credential; anything else says
// the server is down.
func warning(s source, err error) item {
	key, title := s.key+"Down", s.name+" did not answer"
	var e *integration.Error
	if errors.As(err, &e) && (e.Code == integration.CodeMissingSecret || e.Code == integration.CodeUpstreamUnauthorized) {
		key, title = s.key+"Auth", s.authText
	}
	return item{Title: title, TitleKey: key, Level: "warning"}
}
