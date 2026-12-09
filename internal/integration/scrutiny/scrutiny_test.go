package scrutiny

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upstream is a Scrutiny server made of fixtures; it answers only
// GET /api/summary (optionally under a sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []string
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, r.Method+" "+r.URL.Path)
	status, body := u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if strings.TrimPrefix(r.URL.Path, "/scrutiny") != "/api/summary" {
		http.NotFound(w, r)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, "summary.json")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cardOf(t *testing.T, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: "scrutiny.disks", Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

func checked(t *testing.T, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValueWith("status", false, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, got.Data)
	}
}

var errorCases = []struct {
	name   string
	status int
	body   string
	code   string
	upCode int
}{
	{"401", http.StatusUnauthorized, `{}`, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, `{}`, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, `{}`, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, `{}`, integration.CodeUpstreamStatus, 500},
	{"not json", http.StatusOK, `<html>login</html>`, integration.CodeInvalidResponse, 0},
	{"success false", http.StatusOK, `{"success":false,"data":{"summary":{}}}`, integration.CodeInvalidResponse, 0},
	{"no summary", http.StatusOK, `{"success":true,"data":{}}`, integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, `{"success":true,"data":{"summary":{}}}` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse, 0},
}

// AC1
func TestManifestIsValid(t *testing.T) {
	s := New()
	if _, err := integration.NewRegistry(s); err != nil {
		t.Fatal(err)
	}
	m := s.Manifest()
	if m.ID != "scrutiny" || m.Category != integration.CategoryMonitoring || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret != nil || len(c.Fields) != 1 || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	if len(m.Cards) != 1 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "scrutiny.disks" || spec.View != "status" || spec.TTL != 5*time.Minute || !integration.PrivateCard(m, spec) {
		t.Errorf("card = %+v", spec)
	}
	keys := []string{spec.LabelKey, "connection", "url", "urlHelp"}
	for _, f := range spec.Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && m.I18n[loc][k] == "" {
				t.Errorf("%s: no text for %q", loc, k)
			}
		}
	}
}

// AC1 and AC5
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/scrutiny/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		want := "GET " + strings.TrimSuffix(path, "/") + "/api/summary"
		if reqs := u.requests(); len(reqs) != 1 || reqs[0] != want {
			t.Errorf("%q: requests = %v, want %s", path, reqs, want)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	if err := New().TestConnection(context.Background(), integration.Connection{Options: json.RawMessage(`{"url":"ftp://x"}`)}, env()); err == nil {
		t.Error("bad address: want an error")
	} else if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("code = %s", c)
	}
}

// AC2
func TestDisks(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[` +
		`{"name":"ExampleDrive 4TB (sdb)","state":"error","temp":41},` +
		`{"name":"Test Disk 2TB (sdc)","state":"error"},` +
		`{"name":"Sample SSD 500GB (nvme0n1)","state":"warning","temp":52},` +
		`{"name":"Parity (sda)","state":"ok","temp":34},` +
		`{"name":"Zed (sdd)","state":"ok"}]}`
	if string(v.Data) != want {
		t.Errorf("data =\n%s\nwant\n%s", v.Data, want)
	}
	checked(t, v)
}

// AC2: untrusted names are plain text and capped; the row count is capped.
func TestDisksUntrusted(t *testing.T) {
	u := newUpstream(t)
	disks := map[string]any{}
	for i := range 60 {
		disks[string(rune('a'+i%26))+string(rune('a'+i/26))] = map[string]any{
			"device": map[string]any{"device_name": "sd" + string(rune('a'+i%26)), "model_name": "M\x00od\nel <b>x</b>" + strings.Repeat("y", 300), "device_status": 0},
			"smart":  map[string]any{"temp": 900},
		}
	}
	body, _ := json.Marshal(map[string]any{"success": true, "data": map[string]any{"summary": disks}})
	u.set(func(u *upstream) { u.body = body })
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Items []struct {
			Name string
			Temp *int64
		}
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Items) != maxRows {
		t.Errorf("rows = %d, want %d", len(d.Items), maxRows)
	}
	for _, it := range d.Items {
		if len([]rune(it.Name)) > maxName || strings.ContainsAny(it.Name, "\x00\n") || it.Temp != nil {
			t.Errorf("row = %+v", it)
		}
	}
	checked(t, v)
}

// AC5
func TestFetchErrors(t *testing.T) {
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
			_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	_, err := New().Fetch(context.Background(), integration.Card{Type: "scrutiny.disks", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: code = %s", c)
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "scrutiny.nope"}, env()); err == nil {
		t.Error("unknown card type: want an error")
	}
}

// No key is needed: the host fetches with no secret at all.
func TestFetchThroughHostWithoutSecret(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(cardOf(t, u.srv.URL)).Wait(ctx)
	if !ok || r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v ok=%v", r, ok)
	}
}

// Disks with the same state and name keep a fixed order (by WWN) between refreshes.
func TestDisksTieBreakByWWN(t *testing.T) {
	mk := func(temp int64) disk {
		var d disk
		d.Device.Name, d.Device.Model = "sda", "Same Disk"
		st := int64(0)
		d.Device.Status = &st
		d.Smart = &struct {
			Temp *int64 `json:"temp"`
		}{Temp: &temp}
		return d
	}
	disks := map[string]disk{"0x3": mk(30), "0x1": mk(10), "0x2": mk(20), "0x4": mk(40)}
	for range 50 {
		var got []int64
		for _, r := range statusData(disks).Items {
			got = append(got, *r.Temp)
		}
		if len(got) != 4 || got[0] != 10 || got[1] != 20 || got[2] != 30 || got[3] != 40 {
			t.Fatalf("order = %v, want by WWN 10 20 30 40", got)
		}
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:8080", "http://192.168.1.10:8080"},
		{"https://tv.example.com/scrutiny/?x=1#home", "https://tv.example.com/scrutiny"},
		{"http://user:pass@192.168.1.10:8080/", "http://192.168.1.10:8080"},
	}
	for _, tt := range tests {
		c := conn(t, tt.in)
		got, err := baseURL(&c)
		if err != nil || got.String() != tt.want {
			t.Errorf("%q: %v %v, want %s", tt.in, got, err, tt.want)
		}
	}
}
