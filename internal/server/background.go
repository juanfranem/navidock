package server

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/juanfranem/navidock/internal/background"
)

// backgroundHandler serves /api/background (ADR 0091): GET/HEAD the uploaded
// picture, PUT replaces it with the raw request body, DELETE removes it. PUT
// and DELETE are write class by the route table. A nil store answers 404.
func backgroundHandler(store *background.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeError(w, http.StatusNotFound, "not_found", nil)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			serveBackground(w, r, store)
		case http.MethodPut:
			putBackground(w, r, store)
		case http.MethodDelete:
			if err := store.Delete(); err != nil {
				slog.Error("removing background picture", "err", err)
				writeError(w, http.StatusInternalServerError, "internal", nil)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Allow", "GET, HEAD, PUT, DELETE")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		}
	}
}

// putBackground stores the body if its bytes are a PNG, JPEG or WebP within the
// limits; the request's Content-Type and any file name are ignored.
func putBackground(w http.ResponseWriter, r *http.Request, store *background.Store) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, background.MaxBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, background.CodeTooLarge, nil)
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	info, err := store.Put(data)
	var refused *background.Error
	switch {
	case errors.As(err, &refused):
		status := http.StatusUnsupportedMediaType
		switch refused.Code {
		case background.CodeTooLarge:
			status = http.StatusRequestEntityTooLarge
		case background.CodeImageTooLarge:
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, refused.Code, nil)
	case err != nil:
		slog.Error("saving background picture", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"version": info.Version})
		// The upload buffer (up to 5 MiB) is garbage once this handler returns;
		// give its pages back so an upload (a rare admin action) does not leave
		// idle memory raised.
		debug.FreeOSMemory()
	}
}

// serveBackground answers GET/HEAD with the stored bytes, typed by the sniff
// made at upload time and locked down like camera images (ADR 0091). A
// matching If-None-Match gets 304 without touching the file; otherwise the
// bytes (at most MaxBytes) are read with their info in one step and the file
// is closed before the response is written, so a slow reader never blocks a
// replace or a remove (Windows cannot rename over an open file).
func serveBackground(w http.ResponseWriter, r *http.Request, store *background.Store) {
	if info, ok := store.Current(); ok && r.Header.Get("If-None-Match") == `"`+info.Version+`"` {
		w.Header().Set("ETag", `"`+info.Version+`"`)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	info, data, ok, err := store.Read()
	if err != nil || !ok {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	h := w.Header()
	h.Set("Content-Type", info.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Content-Disposition", "inline")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+info.Version+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
