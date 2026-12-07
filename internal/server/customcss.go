package server

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/juanfranem/navidock/internal/config"
)

// customCSSHandler serves GET/HEAD /api/custom.css: the user's CSS from the
// stored config, as a same-origin stylesheet (ADR 0011). It is served from
// memory and revalidated by ETag on every use.
func customCSSHandler(store *config.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		css := store.Settings().CustomCSS
		sum := sha256.Sum256([]byte(css))
		etag := `"` + hex.EncodeToString(sum[:])[:16] + `"`
		h := w.Header()
		h.Set("Content-Type", "text/css; charset=utf-8")
		h.Set("Cache-Control", "private, no-cache") // may be behind login: never in shared caches
		h.Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte(css))
	}
}
