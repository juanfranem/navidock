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
)

// maxValueCards caps the ids in one GET /api/values, like /api/status.
const maxValueCards = 200

// valuesDeadline bounds one GET /api/values (ADR 0016). Cards still being
// fetched are left out and show up on the next poll.
var valuesDeadline = 10 * time.Second

// valuesHandler serves GET /api/values?cards=<id>,<id>. Cards are looked up
// in the stored config, so the server only fetches for cards the user saved.
func valuesHandler(store *config.Store, cat *integration.Catalog, fetcher *integration.Fetcher) http.HandlerFunc {
	cards := cardIndex{store: store, cat: cat, fetcher: fetcher}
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
		pending := map[string]integration.Pending{}
		results := map[string]integration.Result{}
		for _, id := range ids {
			c, ok := index[id]
			switch {
			case !ok:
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
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, results)
	}
}

// indexedCard is an integration card to fetch, or the error code it shows
// without being fetched.
type indexedCard struct {
	card integration.Card
	code string
}

// cardIndex maps the ids of integration cards to what to fetch, rebuilt
// only when the stored document (by ETag) or the catalog (by generation)
// changes; a rebuild also drops cached values no card uses any more.
type cardIndex struct {
	store   *config.Store
	cat     *integration.Catalog
	fetcher *integration.Fetcher
	mu      sync.Mutex
	etag    string
	gen     uint64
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
	if ci.index != nil && etag == ci.etag && gen == ci.gen {
		return ci.index, ci.reg
	}
	index := map[string]indexedCard{}
	keep := map[string]bool{}
	var doc config.Document
	// The stored body is canonical and validated; on error nothing is fetched.
	if json.Unmarshal(body, &doc) == nil {
		for _, b := range doc.Boards {
			for _, s := range b.Sections {
				for _, c := range s.Cards {
					id, _, ok := integration.SplitType(c.Type)
					if !ok {
						continue // a link card
					}
					ic := ci.indexCard(reg, id, c)
					if ic.code == "" {
						keep[integration.Key(ic.card, reg.Version(c.Type))] = true
					}
					index[c.ID] = ic
				}
			}
		}
	}
	ci.etag, ci.gen, ci.reg, ci.index = etag, gen, reg, index
	ci.fetcher.Retain(keep)
	return index, reg
}

// indexCard decides how a stored integration card is served. Built-in
// cards passed these checks on save; cards of external plugins are checked
// here, against the schema of the plugin installed now.
func (ci *cardIndex) indexCard(reg *integration.Registry, id string, c config.Card) indexedCard {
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
	return indexedCard{card: integration.Card{Type: c.Type, Options: opts}}
}
