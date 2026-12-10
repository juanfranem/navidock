package server

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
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
// object plus a format version. Version 2 adds "style" (ADR 0057); a version
// 1 file may not carry it, so the NaviDock releases that only know version 1
// refuse a styled file by its version, not by an unknown key. Version 3 adds
// the words glass, aurora and dots (ADR 0089); versions 1 and 2 may not use them.
type themeFile struct {
	NavidockTheme *int `json:"navidockTheme"`
	config.Theme
}

// decodeThemeFile reads a theme file strictly and checks its format version;
// ok is false for anything that is not a theme file this binary reads.
func decodeThemeFile(data []byte) (file themeFile, ok bool) {
	if err := config.DecodeStrict(data, &file); err != nil || file.NavidockTheme == nil {
		return file, false
	}
	switch *file.NavidockTheme {
	case 1:
		// Even an empty "style" is an unknown key to a version 1 reader. Go
		// matches keys case-insensitively, so "Style" decodes too.
		return file, !hasStyleKey(data)
	case 2:
		// The words glass, aurora and dots need version 3 (ADR 0089).
		return file, !file.Style.UsesV3Words()
	case 3:
		return file, true
	}
	return file, false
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
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImportRequest))
		if err == nil {
			err = config.DecodeStrict(data, &req)
		}
		if err != nil {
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
		file, ok := decodeThemeFile(body)
		if !ok {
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
// error text is never passed on to the browser. A site on the internet
// cannot redirect the fetch into the user's own network (NoLocalAfterPublic).
func fetchThemeFile(r *http.Request, target, userAgent string) ([]byte, string) {
	client := outbound.NewClient(outbound.Options{
		Timeout:            themeImportTimeout,
		MaxRedirects:       themeImportHops,
		NoLocalAfterPublic: true,
	})
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(r.Context(), themeImportTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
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

// hasStyleKey reports whether the object has a key that Go decodes as "style"
// (any case), even when its value is empty or null.
func hasStyleKey(data []byte) bool {
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(data, &keys)
	for k := range keys {
		if strings.EqualFold(k, "style") {
			return true
		}
	}
	return false
}
