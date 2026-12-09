package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/juanfranem/navidock/internal/integration/aemet"
)

// municipalitiesHandler serves the embedded INE municipality list the AEMET
// card form searches (M13c). It is static, so the browser may keep it for a
// day and revalidate with the ETag; it is read class like the catalog.
func municipalitiesHandler() http.HandlerFunc {
	data := aemet.MunicipalitiesTSV()
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/tab-separated-values; charset=utf-8")
		h.Set("Cache-Control", "private, max-age=86400")
		h.Set("ETag", etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
}
