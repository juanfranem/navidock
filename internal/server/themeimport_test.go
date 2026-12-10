package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// postImport sends POST /api/theme/import like the UI does.
func postImport(t *testing.T, h http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/theme/import", strings.NewReader(body))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestThemeImport(t *testing.T) {
	old := themeImportTimeout
	themeImportTimeout = 300 * time.Millisecond
	t.Cleanup(func() { themeImportTimeout = old })

	var (
		mu    sync.Mutex
		gotUA string
	)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.json":
			mu.Lock()
			gotUA = r.Header.Get("User-Agent")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"navidockTheme":1,"mode":"dark","light":{"accent":"#FF0000","bg":""},"dark":{}}`))
		case "/moved":
			http.Redirect(w, r, "/ok.json", http.StatusFound)
		case "/to-metadata":
			http.Redirect(w, r, "http://169.254.169.254/theme.json", http.StatusFound)
		case "/bad-colour.json":
			_, _ = w.Write([]byte(`{"navidockTheme":1,"light":{"bg":"url(x)"},"mode":"auto"}`))
		case "/not-theme.json":
			_, _ = w.Write([]byte(`{"version":6,"boards":[]}`))
		case "/version4.json":
			_, _ = w.Write([]byte(`{"navidockTheme":4}`))
		case "/styled.json":
			_, _ = w.Write([]byte(`{"navidockTheme":2,"style":{"corners":"square","font":""}}`))
		case "/styled-v1.json":
			_, _ = w.Write([]byte(`{"navidockTheme":1,"style":{}}`))
		case "/bad-style.json":
			_, _ = w.Write([]byte(`{"navidockTheme":2,"style":{"font":"Comic Sans"}}`))
		case "/glass-v3.json":
			_, _ = w.Write([]byte(`{"navidockTheme":3,"style":{"cards":"glass","background":"aurora"}}`))
		case "/plain-v3.json":
			_, _ = w.Write([]byte(`{"navidockTheme":3,"style":{"corners":"square"}}`))
		case "/glass-v2.json":
			_, _ = w.Write([]byte(`{"navidockTheme":2,"style":{"cards":"glass"}}`))
		case "/dots-v2.json":
			_, _ = w.Write([]byte(`{"navidockTheme":2,"style":{"background":"dots"}}`))
		case "/bad-word-v3.json":
			_, _ = w.Write([]byte(`{"navidockTheme":3,"style":{"cards":"frosted"}}`))
		case "/styled-v1-case.json":
			_, _ = w.Write([]byte(`{"navidockTheme":1,"Style":{"cards":"glass"}}`))
		case "/html":
			_, _ = w.Write([]byte(`<html>nope</html>`))
		case "/big.json":
			_, _ = w.Write([]byte(`{"navidockTheme":1,"x":"` + strings.Repeat("a", 64<<10) + `"}`))
		case "/trailing.json":
			_, _ = w.Write([]byte(`{"navidockTheme":1}]`))
		case "/slow.json":
			time.Sleep(time.Second)
		case "/slow-body.json":
			// Headers at once, then the body too slowly (a whole-fetch deadline).
			_, _ = w.Write([]byte(`{"navidockTheme":1,`))
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
			_, _ = w.Write([]byte(`"mode":"dark"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	h := New(Options{Version: "1.2.3", Static: builtUI, Config: testStore(t)})
	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"theme", `{"url":"` + remote.URL + `/ok.json"}`, 200, ""},
		{"after a redirect", `{"url":"` + remote.URL + `/moved"}`, 200, ""},
		{"not http", `{"url":"file:///etc/passwd"}`, 400, "invalid_url"},
		{"relative", `{"url":"/ok.json"}`, 400, "invalid_url"},
		{"empty url", `{"url":""}`, 400, "invalid_url"},
		{"not json", `url=x`, 400, "bad_request"},
		{"unknown field", `{"url":"` + remote.URL + `/ok.json","x":1}`, 400, "bad_request"},
		{"blocked address", `{"url":"http://169.254.169.254/theme.json"}`, 502, "fetch_failed"},
		{"redirect to a blocked address", `{"url":"` + remote.URL + `/to-metadata"}`, 502, "fetch_failed"},
		{"404", `{"url":"` + remote.URL + `/missing.json"}`, 502, "fetch_failed"},
		{"timeout", `{"url":"` + remote.URL + `/slow.json"}`, 502, "fetch_failed"},
		{"slow body", `{"url":"` + remote.URL + `/slow-body.json"}`, 502, "fetch_failed"},
		{"too large", `{"url":"` + remote.URL + `/big.json"}`, 502, "too_large"},
		{"html", `{"url":"` + remote.URL + `/html"}`, 422, "invalid_theme"},
		{"a config, not a theme", `{"url":"` + remote.URL + `/not-theme.json"}`, 422, "invalid_theme"},
		{"data after the theme", `{"url":"` + remote.URL + `/trailing.json"}`, 422, "invalid_theme"},
		{"unknown format version", `{"url":"` + remote.URL + `/version4.json"}`, 422, "invalid_theme"},
		{"new words in a version 3 file", `{"url":"` + remote.URL + `/glass-v3.json"}`, 200, ""},
		{"old words in a version 3 file", `{"url":"` + remote.URL + `/plain-v3.json"}`, 200, ""},
		{"new word in a version 2 file", `{"url":"` + remote.URL + `/glass-v2.json"}`, 422, "invalid_theme"},
		{"new background in a version 2 file", `{"url":"` + remote.URL + `/dots-v2.json"}`, 422, "invalid_theme"},
		{"unknown word in a version 3 file", `{"url":"` + remote.URL + `/bad-word-v3.json"}`, 422, "invalid_theme"},
		{"Style key in a version 1 file", `{"url":"` + remote.URL + `/styled-v1-case.json"}`, 422, "invalid_theme"},
		{"styled", `{"url":"` + remote.URL + `/styled.json"}`, 200, ""},
		{"style in a version 1 file", `{"url":"` + remote.URL + `/styled-v1.json"}`, 422, "invalid_theme"},
		{"unknown style value", `{"url":"` + remote.URL + `/bad-style.json"}`, 422, "invalid_theme"},
		{"bad colour and mode", `{"url":"` + remote.URL + `/bad-colour.json"}`, 422, "invalid_theme"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := postImport(t, h, tt.body, nil)
			if res.Code != tt.status {
				t.Fatalf("status %d, want %d: %s", res.Code, tt.status, res.Body.String())
			}
			var body struct {
				Theme   json.RawMessage `json:"theme"`
				Error   string          `json:"error"`
				Details []struct{ Path, Code string }
			}
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q: %v", res.Body.String(), err)
			}
			if tt.code != "" && body.Error != tt.code {
				t.Fatalf("error %q, want %q (%s)", body.Error, tt.code, res.Body.String())
			}
			switch tt.name {
			case "theme", "after a redirect":
				// Canonical: validated values only, defaults left out.
				if want := `{"mode":"dark","light":{"accent":"#FF0000"}}`; string(body.Theme) != want {
					t.Errorf("theme %s, want %s", body.Theme, want)
				}
			case "new words in a version 3 file":
				if want := `{"style":{"cards":"glass","background":"aurora"}}`; string(body.Theme) != want {
					t.Errorf("theme %s, want %s", body.Theme, want)
				}
			case "styled":
				if want := `{"style":{"corners":"square"}}`; string(body.Theme) != want {
					t.Errorf("theme %s, want %s", body.Theme, want)
				}
			case "bad colour and mode":
				got := map[string]string{}
				for _, p := range body.Details {
					got[p.Path] = p.Code
				}
				if got["light.bg"] != "invalid_format" || got["mode"] != "invalid_format" || len(got) != 2 {
					t.Errorf("details %v", body.Details)
				}
			}
		})
	}
	mu.Lock()
	defer mu.Unlock()
	if gotUA != "NaviDock/1.2.3" {
		t.Errorf("User-Agent %q", gotUA)
	}

	// Writes from other sites are refused like every other write (ADR 0005).
	res := postImport(t, h, `{"url":"`+remote.URL+`/ok.json"}`, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if res.Code != http.StatusForbidden {
		t.Errorf("cross-site: %d", res.Code)
	}
	if res := postImport(t, h, `{"url":"x"}`, map[string]string{"Content-Type": "text/plain"}); res.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", res.Code)
	}
	if res := do(t, h, http.MethodGet, "/api/theme/import"); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", res.Code)
	}
}
