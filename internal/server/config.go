package server

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"sync"

	"github.com/juanfranem/navidock/internal/background"
	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

// configHandler serves GET/HEAD/PUT /api/config (ADR 0005). A saved
// document drops the secrets of the connections it no longer has. Callers
// without write access get the redacted guestConfig (ADR 0049).
func configHandler(store *config.Store, bg *background.Store, cat *integration.Catalog, sec *secrets.Store, writes *sync.Mutex, canWrite func(*http.Request) bool, who func(*http.Request) (name, via, ip string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Tells the UI a background picture is stored, and its version (ADR
		// 0091). Every answer carries it, a saved PUT too: the UI replaces its
		// whole state from the response it gets.
		if bg != nil {
			if info, ok := bg.Current(); ok {
				w.Header().Set("X-NaviDock-Background", info.Version)
			}
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			body, etag := store.Get()
			if !canWrite(r) {
				var err error
				if body, etag, err = guestConfig(body, cat.Current()); err != nil {
					slog.Error("redacting config", "err", err)
					writeError(w, http.StatusInternalServerError, "internal", nil)
					return
				}
				// Tells the UI this copy is read-only: never edited, saved or exported.
				w.Header().Set("X-NaviDock-Redacted", "1")
			}
			if r.Method == http.MethodHead {
				body = nil
			}
			writeConfig(w, body, etag)
		case http.MethodPut:
			putConfig(w, r, store, sec, writes, canWrite, who)
		default:
			w.Header().Set("Allow", "GET, HEAD, PUT")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		}
	}
}

func putConfig(w http.ResponseWriter, r *http.Request, store *config.Store, sec *secrets.Store, writes *sync.Mutex, canWrite func(*http.Request) bool, who func(*http.Request) (name, via, ip string)) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return
	}
	ifMatch := r.Header.Get("If-Match")
	if ifMatch == "" {
		writeError(w, http.StatusPreconditionRequired, "precondition_required", nil)
		return
	}

	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, config.MaxDocumentBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, config.CodeTooLarge, nil)
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	doc, err := config.Decode(bytes.NewReader(data))
	if err != nil {
		var de *config.DecodeError
		code := config.CodeInvalidJSON
		var details []config.Problem
		if errors.As(err, &de) {
			code = de.Code
			if de.Code == config.CodeUnknownField {
				details = []config.Problem{{Path: de.Field, Code: de.Code}}
			}
		}
		writeError(w, http.StatusUnprocessableEntity, code, details)
		return
	}

	// Held until the secrets are pruned (see connectionHandlers.writes).
	writes.Lock()
	defer writes.Unlock()
	// The gate ran before the body was read: login may be on by now.
	if !canWrite(r) {
		writeUnauthenticated(w)
		return
	}
	before, _ := store.Get()
	body, etag, err := store.Replace(ifMatch, doc)
	var invalid *config.ValidationError
	switch {
	case errors.Is(err, config.ErrStale):
		writeError(w, http.StatusPreconditionFailed, "stale", nil)
	case errors.Is(err, config.ErrTooLarge):
		// Small enough to send, too large once stored indented.
		writeError(w, http.StatusRequestEntityTooLarge, config.CodeTooLarge, nil)
	case errors.As(err, &invalid):
		writeError(w, http.StatusUnprocessableEntity, "invalid_config", invalid.Problems)
	case err != nil:
		slog.Error("saving config", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	default:
		logActionSwitches(r, before, doc, who)
		keep := make(map[string]bool, len(doc.Connections))
		for _, c := range doc.Connections {
			keep[c.ID] = true
		}
		if err := sec.Retain(keep); err != nil {
			// The document is saved; the next save prunes again.
			slog.Error("pruning connection secrets", "err", err)
		}
		writeConfig(w, body, etag)
	}
}

func writeConfig(w http.ResponseWriter, body []byte, etag string) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("ETag", etag)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body) //nolint:gosec // validated JSON served as application/json with nosniff, not HTML
}

// writeError writes the API error body {"error": code, "details": [...]}.
func writeError(w http.ResponseWriter, status int, code string, details []config.Problem) {
	body := map[string]any{"error": code}
	if len(details) > 0 {
		body["details"] = details
	}
	writeJSON(w, status, body)
}
