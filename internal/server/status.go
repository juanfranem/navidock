package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/status"
)

// maxStatusCards caps the ids in one GET /api/status (M1d spec, AC2).
const maxStatusCards = 200

// statusHandler serves GET /api/status?cards=<id>,<id>. Cards are looked up
// in the stored config, so the server only ever checks URLs the user saved.
func statusHandler(store *config.Store, checker *status.Checker) http.HandlerFunc {
	targets := targetIndex{store: store}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		var ids []string
		if q := r.URL.Query().Get("cards"); q != "" {
			ids = strings.Split(q, ",")
		}
		if len(ids) > maxStatusCards {
			writeError(w, http.StatusBadRequest, config.CodeTooMany, nil)
			return
		}
		index := targets.get()
		results := map[string]status.Result{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		seen := map[string]bool{}
		for _, id := range ids {
			t, ok := index[id]
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			wg.Go(func() {
				res := checker.Check(id, t)
				mu.Lock()
				results[id] = res
				mu.Unlock()
			})
		}
		wg.Wait()
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, results)
	}
}

// targetIndex maps card ids with status checks on to their targets,
// rebuilt only when the stored document changes (by ETag).
type targetIndex struct {
	store *config.Store
	mu    sync.Mutex
	etag  string
	index map[string]status.Target
}

func (ti *targetIndex) get() map[string]status.Target {
	body, etag := ti.store.Get()
	ti.mu.Lock()
	defer ti.mu.Unlock()
	if ti.index != nil && etag == ti.etag {
		return ti.index
	}
	index := map[string]status.Target{}
	var doc config.Document
	// The stored body is canonical and validated, so this cannot fail in
	// practice; on error no card is checked.
	if json.Unmarshal(body, &doc) == nil {
		for _, b := range doc.Boards {
			for _, s := range b.Sections {
				for _, c := range s.Cards {
					if o, ok := c.Link(); ok && o.Status {
						index[c.ID] = status.Target{URL: o.URL, InsecureTLS: o.InsecureTLS}
					}
				}
			}
		}
	}
	ti.etag, ti.index = etag, index
	return index
}
