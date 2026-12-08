package server

import (
	"net/http"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxImageTarget caps the target parameter of the image route.
const maxImageTarget = 128

// imageHandler serves GET /api/cards/{cardId}/image?target=<t> (ADR 0047,
// ADR 0033 Q5 = A, Q6 = A): the image of one target of a saved card, fetched
// by the card's integration connection and checked by the fetcher. It is
// registered write class (Q7 = B), so guests never reach it. live=1 (the
// live camera view, ADR 0048) asks for a frame fetched less than 2 s ago;
// other query parameters (the UI's "v") are ignored.
func imageHandler(cards *cardIndex, fetcher *integration.Fetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		// Another site's <img> must not make a signed-in browser trigger
		// upstream requests; browsers without the header are let through.
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeError(w, http.StatusForbidden, "cross_origin", nil)
			return
		}
		target := r.URL.Query().Get("target")
		if target == "" || len(target) > maxImageTarget {
			writeError(w, http.StatusBadRequest, "bad_request", nil)
			return
		}
		index, reg := cards.get()
		c, ok := index[r.PathValue("cardId")]
		switch {
		case !ok:
			writeError(w, http.StatusNotFound, integration.CodeNotFound, nil)
			return
		case c.code != "":
			writeError(w, http.StatusConflict, c.code, nil)
			return
		}
		image := fetcher.Image
		if r.URL.Query().Get("live") == "1" {
			image = fetcher.LiveImage
		}
		img, info := image(r.Context(), reg, c.card, target)
		if info != nil {
			switch info.Code {
			case integration.CodeNotFound:
				writeError(w, http.StatusNotFound, info.Code, nil)
			case integration.CodeMissingSecret:
				writeError(w, http.StatusConflict, info.Code, nil)
			case integration.CodeUnsupportedImage:
				writeError(w, http.StatusUnsupportedMediaType, info.Code, nil)
			case integration.CodeImagesBusy:
				w.Header().Set("Retry-After", "1")
				writeError(w, http.StatusServiceUnavailable, info.Code, nil)
			default:
				body := map[string]any{"error": info.Code}
				if info.Status != 0 {
					body["status"] = info.Status
				}
				writeJSON(w, http.StatusBadGateway, body)
			}
			return
		}
		h := w.Header()
		h.Set("Content-Type", img.Type)
		h.Set("Content-Length", strconv.Itoa(len(img.Body)))
		h.Set("Content-Disposition", "inline")
		h.Set("Content-Security-Policy", "default-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(img.Body)
	}
}
