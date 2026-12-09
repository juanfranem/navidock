package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

// maxValueCards caps the ids in one GET /api/values, like /api/status.
const maxValueCards = 200

// valuesDeadline bounds one GET /api/values (ADR 0016). Cards still being
// fetched are left out and show up on the next poll.
var valuesDeadline = 10 * time.Second

// valueEntry is one card of GET /api/values: the cached result, shared by
// every caller, plus the actions this caller may take on it (ADR 0043
// Decision 4), left out when there are none or the caller may not act.
type valueEntry struct {
	integration.Result
	Actions map[string][]string `json:"actions,omitempty"`
}

// valuesHandler serves GET /api/values?cards=<id>,<id>. Cards are looked up
// in the stored config, so the server only fetches for cards the user saved.
// Cards of private integrations are served only to callers canWrite accepts
// (ADR 0033 Q7 = B).
func valuesHandler(cards *cardIndex, fetcher *integration.Fetcher, access actionAccess, canWrite func(*http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		var ids []string
		if q := r.URL.Query().Get("cards"); q != "" {
			ids = strings.SplitN(q, ",", maxValueCards+1)
		}
		if len(ids) > maxValueCards {
			writeError(w, http.StatusBadRequest, config.CodeTooMany, nil)
			return
		}
		index, reg := cards.get()
		writer := canWrite(r)
		pending := map[string]integration.Pending{}
		results := map[string]integration.Result{}
		for _, id := range ids {
			c, ok := index[id]
			switch {
			case !ok:
			case c.private && !writer:
				results[id] = integration.Result{Error: &integration.ErrorInfo{Code: integration.CodeSignInRequired, At: time.Now().UTC()}}
			case c.code != "":
				// Never fetched: the plugin is absent, broken, or
				// refuses the stored options (ADR 0021).
				results[id] = integration.Result{Error: &integration.ErrorInfo{Code: c.code, At: time.Now().UTC()}}
			default:
				// Skipped if the catalog swapped since the index was
				// built; the card shows up on a later poll.
				if p, ok := fetcher.StartIn(reg, c.card); ok {
					pending[id] = p
				}
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), valuesDeadline)
		defer cancel()
		for id, p := range pending {
			if res, ok := p.Wait(ctx); ok {
				results[id] = res
			}
		}
		entries := make(map[string]valueEntry, len(results))
		mayAct := map[integration.ActionPolicy]bool{}
		for id, res := range results {
			c := index[id]
			e := valueEntry{Result: res}
			if c.code == "" && (!c.private || writer) {
				e.Actions = actionsFor(r, reg, c, res.Value, access, mayAct)
			}
			if !writer {
				// ADR 0050: no links to the connection for guests. Actions
				// target item ids, so they are computed from the full value.
				e.Value = dropCardImages(e.Value) // ADR 0064, for every card
				for _, g := range c.guests {
					e.Value = guestValue(e.Value, g.origin, g.name)
				}
			}
			entries[id] = e
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, entries)
	}
}

// indexedCard is an integration card to fetch, or the error code it shows
// without being fetched.
type indexedCard struct {
	card integration.Card
	code string
	// private: the card's integration is private (ADR 0045).
	private bool
	// guests: each connection of the card, whose host guests do not see
	// (ADR 0050; for a card with several connections, ADR 0060 Decision 6).
	guests []guestTarget
	// allowActions is the "Allow actions" switch of the card's single
	// connection (ADR 0073); only an ActOptIn card reads it.
	allowActions bool
}

// guestTarget is a connection's origin and the name that replaces its host
// in what guests get.
type guestTarget struct{ origin, name string }

// cardIndex maps the ids of integration cards to what to fetch, rebuilt
// only when the stored document (by ETag), the catalog or the secrets (by
// generation) change; a rebuild also drops cached values no card uses any
// more. One index is shared by the values and image routes.
type cardIndex struct {
	store   *config.Store
	cat     *integration.Catalog
	fetcher *integration.Fetcher
	secrets *secrets.Store
	mu      sync.Mutex
	etag    string
	gen     uint64
	secGen  uint64
	reg     *integration.Registry
	index   map[string]indexedCard
}

// get returns the index and the registry it was built from.
func (ci *cardIndex) get() (map[string]indexedCard, *integration.Registry) {
	ci.mu.Lock()
	defer ci.mu.Unlock()
	// Read under the lock, so a slower request cannot rebuild from an older
	// document after a newer one.
	body, etag := ci.store.Get()
	reg, gen := ci.cat.Snapshot()
	secGen := ci.secrets.Generation()
	if ci.index != nil && etag == ci.etag && gen == ci.gen && secGen == ci.secGen {
		return ci.index, ci.reg
	}
	index := map[string]indexedCard{}
	keep := map[string]bool{}
	// live are the sign-in sessions of the connections cards use now; any
	// other session (a removed or edited connection, a replaced secret) is
	// dropped below (ADR 0062 Decision 2).
	live := map[string]bool{}
	var doc config.Document
	// The stored body is canonical and validated; on error nothing is fetched.
	if json.Unmarshal(body, &doc) == nil {
		conns := make(map[string]config.Connection, len(doc.Connections))
		for _, c := range doc.Connections {
			conns[c.ID] = c
		}
		for _, b := range doc.Boards {
			for _, s := range b.Sections {
				for _, c := range s.Cards {
					id, _, ok := integration.SplitType(c.Type)
					if !ok {
						continue // a link card
					}
					ic := ci.indexCard(reg, id, c, conns)
					ic.private = privateCard(reg, c.Type)
					if ic.code == "" {
						keep[integration.Key(ic.card, reg.Version(c.Type))] = true
						if ic.card.Connection != nil {
							live[integration.SessionKey(id, *ic.card.Connection)] = true
						}
						// The connections named by fields of a card with
						// several (ADR 0060) sign in on their own: one session
						// each, keyed by the connection's own integration.
						for _, nc := range ic.card.Connections {
							live[integration.SessionKey(nc.Integration, nc)] = true
						}
					}
					index[c.ID] = ic
				}
			}
		}
	}
	ci.etag, ci.gen, ci.secGen, ci.reg, ci.index = etag, gen, secGen, reg, index
	ci.fetcher.Retain(keep)
	ci.fetcher.RetainSessions(live)
	return index, reg
}

// indexCard decides how a stored integration card is served. Built-in
// cards passed these checks on save; cards of external plugins are checked
// here, against the schema of the plugin installed now. A card with a
// connection field gets the stored connection it names and, when the
// integration takes a secret, that secret's revision; without a secret bound
// to the connection it shows missing_secret (ADR 0023), unless the secret is
// optional (ADR 0045).
func (ci *cardIndex) indexCard(reg *integration.Registry, id string, c config.Card, conns map[string]config.Connection) indexedCard {
	spec, impl, ok := reg.Lookup(c.Type)
	if !ok {
		if _, broken := ci.cat.Broken(id); broken {
			return indexedCard{code: integration.CodePluginError}
		}
		return indexedCard{code: integration.CodeNotInstalled}
	}
	if len(integration.CheckCardOptions(spec, impl, c.Options, "options")) > 0 {
		return indexedCard{code: integration.CodeInvalidOptions}
	}
	opts, err := integration.CanonicalOptions(spec.Fields, c.Options)
	if err != nil {
		return indexedCard{code: integration.CodeInvalidOptions}
	}
	card := integration.Card{Type: c.Type, Options: opts}
	var guests []guestTarget
	for _, f := range spec.Fields {
		if f.Type != integration.FieldConnection {
			continue
		}
		if f.Integration != "" {
			// ADR 0060: the connection of the integration the field names;
			// one without a usable secret is passed on with no revision and
			// fails alone when the card asks for its client.
			if !optionSet(opts, f.Key) {
				continue
			}
			conn, ok := connectionOf(reg, f.Integration, opts, f.Key, conns)
			if !ok {
				return indexedCard{code: integration.CodeInvalidOptions}
			}
			conn.Name = conns[conn.ID].Name
			if m, _, _ := reg.Integration(f.Integration); m.Connection.Secret != nil {
				if s, ok := boundSecret(ci.secrets, reg, f.Integration, conn); ok {
					conn.SecretRev = s.Rev
				}
			}
			if card.Connections == nil {
				card.Connections = map[string]integration.Connection{}
			}
			card.Connections[f.Key] = conn
			guests = append(guests, guestTarget{origin: conn.Origin, name: conns[conn.ID].Name})
			continue
		}
		conn, ok := connectionOf(reg, id, opts, f.Key, conns)
		if !ok {
			return indexedCard{code: integration.CodeInvalidOptions}
		}
		if m, _, _ := reg.Integration(id); m.Connection.Secret != nil {
			s, ok := boundSecret(ci.secrets, reg, id, conn)
			switch {
			case ok:
				conn.SecretRev = s.Rev
			case !m.Connection.Secret.Optional:
				return indexedCard{code: integration.CodeMissingSecret}
			}
		}
		card.Connection = &conn
		guests = []guestTarget{{origin: conn.Origin, name: conns[conn.ID].Name}}
	}
	ic := indexedCard{card: card, guests: guests}
	if card.Connection != nil {
		ic.allowActions = conns[card.Connection.ID].AllowActions
	}
	return ic
}

// optionSet reports whether the canonical options have a value for key.
func optionSet(opts json.RawMessage, key string) bool {
	var values map[string]json.RawMessage
	_ = json.Unmarshal(opts, &values)
	_, ok := values[key]
	return ok
}

// connectionOf resolves the connection a card of integration id names in
// its option key: a stored connection of the same integration, valid for
// the integration's connection spec.
func connectionOf(reg *integration.Registry, id string, opts json.RawMessage, key string, conns map[string]config.Connection) (integration.Connection, bool) {
	var values map[string]json.RawMessage
	var ref string
	if json.Unmarshal(opts, &values) != nil || json.Unmarshal(values[key], &ref) != nil {
		return integration.Connection{}, false
	}
	stored, ok := conns[ref]
	m, _, found := reg.Integration(id)
	if !ok || !found || m.Connection == nil || stored.Integration != id {
		return integration.Connection{}, false
	}
	conn, err := integration.ResolveConnection(m.Connection, stored.ID, stored.Options, stored.InsecureTLS)
	conn.Integration = id
	return conn, err == nil
}
