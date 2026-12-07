package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/outbound"
)

const (
	maxImportRequest = 4 << 10  // {"url": ...}
	maxThemeFile     = 64 << 10 // a theme file is well under 2 KiB
	themeImportHops  = 3
)

// themeImportTimeout bounds the whole fetch, redirects included; tests shorten it.
var themeImportTimeout = 10 * time.Second

// themeFile is the published theme format (M2d spec): the settings.theme
// object plus a format version.
type themeFile struct {
	NavidockTheme *int `json:"navidockTheme"`
	config.Theme
}

// themeImportHandler serves POST /api/theme/import (ADR 0011, option B): it
// fetches a theme file once, server-side, under the outbound rules of
// ADR 0007, and returns only the validated theme. Nothing is stored.
func themeImportHandler(userAgent string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
		var req struct {
			URL string `json:"url"`
		}
		if err := decodeStrictJSON(http.MaxBytesReader(w, r.Body, maxImportRequest), &req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", nil)
			return
		}
		u, err := url.Parse(req.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeError(w, http.StatusBadRequest, "invalid_url", nil)
			return
		}

		body, code := fetchThemeFile(r, u.String(), userAgent)
		if code != "" {
			writeError(w, http.StatusBadGateway, code, nil)
			return
		}
		var file themeFile
		if err := decodeStrictJSON(bytes.NewReader(body), &file); err != nil || file.NavidockTheme == nil || *file.NavidockTheme != 1 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_theme", nil)
			return
		}
		if problems := config.ValidateTheme(file.Theme); len(problems) > 0 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_theme", problems)
			return
		}
		writeJSON(w, http.StatusOK, map[string]config.Theme{"theme": file.Theme})
	}
}

// fetchThemeFile GETs target and returns its body, or an error code. Remote
// error text is never passed on to the browser.
func fetchThemeFile(r *http.Request, target, userAgent string) ([]byte, string) {
	client := outbound.NewClient(outbound.Options{Timeout: themeImportTimeout, MaxRedirects: themeImportHops})
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		return nil, "fetch_failed"
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, "fetch_failed"
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, "fetch_failed"
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxThemeFile+1))
	if err != nil {
		return nil, "fetch_failed"
	}
	if len(body) > maxThemeFile {
		return nil, "too_large"
	}
	return body, ""
}

// decodeStrictJSON decodes exactly one JSON value with no unknown fields.
func decodeStrictJSON(r io.Reader, v any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}
