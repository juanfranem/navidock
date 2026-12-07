package server

import (
	"net/http"

	"github.com/juanfranem/navidock/internal/integration"
)

// integrationsHandler serves the integration catalog (ADR 0014, 0018): what
// card types exist, their option fields and translations. Read class.
func integrationsHandler(cat *integration.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Contract     int                    `json:"contract"`
			Integrations []integration.Manifest `json:"integrations"`
		}{integration.ContractVersion, cat.Current().Manifests()})
	}
}
