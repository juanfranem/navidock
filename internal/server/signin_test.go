package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/secrets"
)

// M14a1 AC3: the session lives in memory only. A full flow with the real
// config and secrets stores must leave the session value on no file of the
// data directory, and API answers carry neither the password nor the session.
func TestSessionNeverReachesDisk(t *testing.T) {
	const password, sid = "never-on-disk-password", "session-value-never-on-disk"
	var logins atomic.Int32
	qbt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			_ = r.ParseForm()
			logins.Add(1)
			if r.PostForm.Get("password") != password {
				_, _ = io.WriteString(w, "Fails.")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: sid})
			_, _ = io.WriteString(w, "Ok.")
			return
		}
		if c, err := r.Cookie("SID"); err != nil || c.Value != sid {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			_, _ = io.WriteString(w, `[{"name":"debian.iso","progress":0.5,"state":"downloading","eta":60,"dlspeed":2048}]`)
		case "/api/v2/app/version":
			_, _ = io.WriteString(w, "v5.0.2")
		case "/api/v2/transfer/info":
			_, _ = io.WriteString(w, `{"dl_info_speed":2048}`)
		}
	}))
	defer qbt.Close()

	reg, err := integration.NewRegistry(qbittorrent.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	dir := t.TempDir()
	store, err := config.Load(dir, config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"qbittorrent","name":"Torrents","options":{"url":%q,"username":"admin"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"qbittorrent.torrents","w":2,"h":2,"options":{"connection":"k1"}}]}]}]}`, config.CurrentVersion, qbt.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec, err := secrets.Open(filepath.Join(dir, secrets.FileName))
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Secrets: sec})
	s := &secretServer{h: h, store: store, sec: sec, dir: dir}

	// The secret route accepts the password for a session connection (the
	// stored placement is only for plugins, which cannot use it).
	put := s.send(t, http.MethodPut, "/api/connections/k1/secret", fmt.Sprintf(`{"value":%q}`, password))
	if put.Code != 200 || strings.Contains(put.Body.String(), password) {
		t.Fatalf("PUT secret = %d %s", put.Code, put.Body)
	}
	if code := s.valueCode(t, "c1"); code != "" {
		t.Fatalf("card error %q", code)
	}
	if logins.Load() != 1 {
		t.Fatalf("%d logins", logins.Load())
	}

	// Every API answer for the flow is free of both values.
	var all strings.Builder
	for _, path := range []string{"/api/values?cards=c1", "/api/config", "/api/integrations", "/api/connections/k1/secret"} {
		res := s.send(t, http.MethodGet, path, "")
		all.WriteString(res.Body.String())
	}
	test := s.send(t, http.MethodPost, "/api/connections/k1/test",
		fmt.Sprintf(`{"connection":{"id":"k1","integration":"qbittorrent","name":"T","options":{"url":%q,"username":"admin"}},"secret":%q}`, qbt.URL, password))
	if test.Code != 200 || !strings.Contains(test.Body.String(), `"ok":true`) {
		t.Fatalf("test = %d %s", test.Code, test.Body)
	}
	all.WriteString(test.Body.String())
	for _, v := range []string{password, sid} {
		if strings.Contains(all.String(), v) {
			t.Fatalf("an API answer carries %q", v)
		}
	}

	// The data directory holds no session value, nor does its file names.
	var files int
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), sid) || strings.Contains(p, sid) {
			t.Errorf("%s holds the session value", p)
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("walk: %v, %d files", err, files)
	}
	var raw map[string]json.RawMessage
	b, _ := os.ReadFile(filepath.Join(dir, secrets.FileName))
	if json.Unmarshal(b, &raw) != nil {
		t.Fatalf("secrets file is not JSON")
	}
}
