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
		index := cards.get()
		pending := map[string]integration.Pending{}
		for _, id := range ids {
			if c, ok := index[id]; ok {
				pending[id] = fetcher.Start(c)
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), valuesDeadline)
		defer cancel()
		results := map[string]integration.Result{}
		for id, p := range pending {
			if res, ok := p.Wait(ctx); ok {
				results[id] = res
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, results)
	}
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
	index   map[string]integration.Card
}

func (ci *cardIndex) get() map[string]integration.Card {
	ci.mu.Lock()
	defer ci.mu.Unlock()
	// Read under the lock, so a slower request cannot rebuild from an older
	// document after a newer one.
	body, etag := ci.store.Get()
	gen := ci.cat.Generation()
	if ci.index != nil && etag == ci.etag && gen == ci.gen {
		return ci.index
	}
	reg := ci.cat.Current()
	index := map[string]integration.Card{}
	keep := map[string]bool{}
	var doc config.Document
	// The stored body is canonical and validated; on error nothing is fetched.
	if json.Unmarshal(body, &doc) == nil {
		for _, b := range doc.Boards {
			for _, s := range b.Sections {
				for _, c := range s.Cards {
					if _, _, ok := reg.Lookup(c.Type); ok {
						card := integration.Card{Type: c.Type, Options: c.Options}
						index[c.ID] = card
						keep[integration.Key(card, reg.Version(c.Type))] = true
					}
				}
			}
		}
	}
	ci.etag, ci.gen, ci.index = etag, gen, index
	ci.fetcher.Retain(keep)
	return index
}
