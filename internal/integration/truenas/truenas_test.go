package truenas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/juanfranem/navidock/internal/integration"
)

// M19d1 part B: a fake TrueNAS on httptest (TLS, so wss) with handwritten
// fixtures built from the method pages of the 25.10 API reference
// (https://api.truenas.com/v25.10/): system.info, pool.query,
// disk.temperatures and alert.list. Nothing leaves the process.

const apiKey = "1-Tru3NASk3yForTheTests0123456789abcdef"

func read(t *testing.T, name string) json.RawMessage {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type fake struct {
	mu      sync.Mutex
	methods []string
	params  map[string]json.RawMessage
	logins  int
	// answers maps a method to its result; a missing one is ENOMETHOD.
	answers map[string]json.RawMessage
	// errname, when set, makes every read method fail with that errname.
	errname string
	conns   atomic.Int32
}

func (f *fake) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.methods...)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.conns.Add(1)
	if r.URL.Path != "/api/current" {
		http.NotFound(w, r)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	signedIn := false
	for {
		_, data, err := c.Read(r.Context())
		if err != nil {
			return
		}
		var req struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(data, &req)
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		f.mu.Lock()
		if req.Method != "auth.login_ex" {
			f.methods = append(f.methods, req.Method)
			if f.params == nil {
				f.params = map[string]json.RawMessage{}
			}
			if len(req.Params) > 0 {
				raw, _ := json.Marshal(req.Params)
				f.params[req.Method] = raw
			}
		}
		f.mu.Unlock()
		switch {
		case req.Method == "auth.login_ex":
			var p struct {
				Mechanism string `json:"mechanism"`
				Username  string `json:"username"`
				APIKey    string `json:"api_key"`
			}
			if len(req.Params) > 0 {
				_ = json.Unmarshal(req.Params[0], &p)
			}
			f.mu.Lock()
			f.logins++
			f.mu.Unlock()
			rt := "AUTH_ERR"
			if p.Mechanism == "API_KEY_PLAIN" && p.Username == "navidock" && p.APIKey == apiKey {
				rt, signedIn = "SUCCESS", true
			}
			reply["result"] = map[string]any{"response_type": rt}
		case !signedIn:
			reply["error"] = map[string]any{"code": -32000, "data": map[string]any{"errname": "ENOTAUTHENTICATED"}}
		case f.errname != "":
			reply["error"] = map[string]any{"code": -32001, "message": "denied", "data": map[string]any{"errname": f.errname}}
		default:
			res, ok := f.answers[req.Method]
			if !ok {
				reply["error"] = map[string]any{"code": -32601, "data": map[string]any{"errname": "ENOMETHOD"}}
			} else {
				reply["result"] = res
			}
		}
		out, _ := json.Marshal(reply)
		if err := c.Write(r.Context(), websocket.MessageText, out); err != nil {
			return
		}
	}
}

type rig struct {
	t    *testing.T
	f    *fake
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f := &fake{answers: map[string]json.RawMessage{
		"system.info":       read(t, "system-info.json"),
		"pool.query":        read(t, "pool-query.json"),
		"disk.temperatures": read(t, "disk-temperatures.json"),
		"alert.list":        read(t, "alert-list.json"),
	}}
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	return newRigFor(t, f, srv.URL)
}

func newRigFor(t *testing.T, f *fake, url string) *rig {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("truenas")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"navidock"}`, url)), true)
	if err != nil {
		t.Fatal(err)
	}
	src := secrets{"c1": {Integration: "truenas", Origin: conn.Origin, Value: apiKey, Rev: "r1", InsecureTLS: true}}
	conn.SecretRev = "r1"
	fr := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	return &rig{t: t, f: f, fr: fr, reg: reg, conn: conn, src: src}
}

func (r *rig) fetch(typ, options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

// data fetches a card, checks its value as the host does and returns it.
func (r *rig) data(typ, options string) integration.Value {
	r.t.Helper()
	res := r.fetch(typ, options)
	if res.Error != nil || res.Value == nil {
		r.t.Fatalf("%s: result %+v", typ, res.Error)
	}
	spec, _, _ := r.reg.Lookup(typ)
	m, _, _ := r.reg.Integration("truenas")
	if _, err := integration.CheckValueWith(spec.View, spec.Stat, *res.Value, m.I18n["en"]); err != nil {
		r.t.Fatalf("%s: CheckValueWith: %v", typ, err)
	}
	return *res.Value
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

type statusRow struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Usage *struct {
		Used  int64 `json:"used"`
		Total int64 `json:"total"`
	} `json:"usage"`
	Temp *int64 `json:"temp"`
}

func rows(t *testing.T, v integration.Value) []statusRow {
	t.Helper()
	var d struct {
		Items []statusRow `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC8
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("truenas")
	if m.Category != integration.CategoryServer || m.Connection == nil {
		t.Fatalf("manifest %+v", m)
	}
	s := m.Connection.Secret
	if s == nil || s.In != integration.SecretInWSLogin || s.UserField != "username" || s.Optional || !m.Connection.InsecureTLS {
		t.Fatalf("secret %+v", s)
	}
	if _, ok := any(New()).(integration.ConnectionTester); !ok {
		t.Fatal("not a ConnectionTester")
	}
	want := map[string]struct {
		view    string
		private bool
	}{"truenas.pools": {"status", false}, "truenas.disks": {"status", false}, "truenas.alerts": {"list", true}}
	for typ, w := range want {
		spec, _, ok := reg.Lookup(typ)
		if !ok || spec.View != w.view || spec.Private != w.private {
			t.Fatalf("%s: %+v", typ, spec)
		}
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"apiKeyHelp", "urlHelp"} {
			if m.I18n[loc][k] == "" {
				t.Fatalf("%s %s missing", loc, k)
			}
		}
	}
	if !strings.Contains(m.I18n["en"]["apiKeyHelp"], "READONLY_ADMIN") || !strings.Contains(m.I18n["en"]["urlHelp"], "25.04") {
		t.Fatal("the help texts must name READONLY_ADMIN and TrueNAS 25.04")
	}
}

// AC8
func TestPools(t *testing.T) {
	r := newRig(t)
	v := r.data("truenas.pools", `{}`)
	got := rows(t, v)
	want := []struct {
		name, state string
		usage       bool
	}{{"tank", "ok", true}, {"scratch", "warning", true}, {"backup", "warning", true}, {"old", "error", false}, {"odd", "unknown", false}}
	if len(got) != len(want) {
		t.Fatalf("rows %+v", got)
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].State != w.state || (got[i].Usage != nil) != w.usage {
			t.Errorf("row %d: %+v, want %+v", i, got[i], w)
		}
	}
	if got[0].Usage.Used != 7996275814400 || got[0].Usage.Total != 15992551628800 {
		t.Errorf("usage %+v", got[0].Usage)
	}
	if v.Stat == nil || v.Stat.Value != "1/5" {
		t.Errorf("stat %+v", v.Stat)
	}
	if m := r.f.called(); len(m) != 1 || m[0] != "pool.query" {
		t.Errorf("methods %v", m)
	}
	if !strings.Contains(string(r.f.params["pool.query"]), `"select"`) {
		t.Errorf("pool.query params %s", r.f.params["pool.query"])
	}
}

// AC9
func TestDisks(t *testing.T) {
	r := newRig(t)
	got := rows(t, r.data("truenas.disks", `{}`))
	want := []struct {
		name, state string
		temp        int64
	}{{"sda", "ok", 34}, {"sdb", "warning", 41}, {"nvme0n1", "ok", -1}, {"sdc", "ok", -1}, {"sdd", "warning", 39}, {"7777777777", "error", -1}}
	if len(got) != len(want) {
		t.Fatalf("rows %+v", got)
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].State != w.state {
			t.Errorf("row %d: %+v, want %+v", i, got[i], w)
		}
		if w.temp < 0 && got[i].Temp != nil || w.temp >= 0 && (got[i].Temp == nil || *got[i].Temp != w.temp) {
			t.Errorf("row %d temp %v, want %d", i, got[i].Temp, w.temp)
		}
	}
	if m := r.f.called(); len(m) != 2 || m[0] != "pool.query" || m[1] != "disk.temperatures" {
		t.Errorf("methods %v", m)
	}
}

func TestDisksWithoutTemperatures(t *testing.T) {
	r := newRig(t)
	delete(r.f.answers, "disk.temperatures")
	got := rows(t, r.data("truenas.disks", `{}`))
	if len(got) != 6 || got[0].Temp != nil {
		t.Fatalf("rows %+v", got)
	}
}

func TestDisksAtMost50(t *testing.T) {
	r := newRig(t)
	var vdevs []string
	for i := range 60 {
		vdevs = append(vdevs, fmt.Sprintf(`{"type":"DISK","disk":"sd%d","status":"ONLINE","stats":{},"children":[]}`, i))
	}
	r.f.answers["pool.query"] = json.RawMessage(`[{"name":"big","status":"ONLINE","healthy":true,"size":10,"allocated":1,"topology":{"data":[` + strings.Join(vdevs, ",") + `]}}]`)
	if n := len(rows(t, r.data("truenas.disks", `{}`))); n != 50 {
		t.Fatalf("%d rows", n)
	}
}

type gotAlert struct {
	Title string `json:"title"`
	Level string `json:"level"`
	Time  string `json:"time"`
}

func gotAlerts(t *testing.T, v integration.Value) []gotAlert {
	t.Helper()
	var d struct {
		Items []gotAlert `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC9
func TestAlerts(t *testing.T) {
	r := newRig(t)
	got := gotAlerts(t, r.data("truenas.alerts", `{}`))
	want := []gotAlert{
		{"Pool scratch state is DEGRADED: One or more devices are faulted & unavailable", "error", "2025-12-10T11:00:00Z"},
		{"Scrub of pool 'tank' finished.", "info", "2025-12-10T10:00:00Z"},
		{"UPS ups is running on battery.", "warning", "2025-12-10T07:00:00Z"},
		{"Unknown level is shown without a marker.", "", "2025-12-10T04:13:20Z"},
		{"A notice without a date.", "info", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("items %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	limited := gotAlerts(t, r.data("truenas.alerts", `{"limit":2}`))
	if len(limited) != 2 || limited[0] != want[0] {
		t.Fatalf("limit 2: %+v", limited)
	}
}

func TestAlertTitleCut(t *testing.T) {
	r := newRig(t)
	r.f.answers["alert.list"] = json.RawMessage(fmt.Sprintf(`[{"level":"INFO","formatted":%q,"dismissed":false}]`, strings.Repeat("é", 500)))
	got := gotAlerts(t, r.data("truenas.alerts", `{}`))
	if len(got) != 1 || len([]rune(got[0].Title)) != 200 {
		t.Fatalf("title %d runes", len([]rune(got[0].Title)))
	}
}

// AC9: a private card is never fetched for a guest, so no socket opens.
func TestAlertsAreAPrivateCard(t *testing.T) {
	r := newRig(t)
	spec, _, _ := r.reg.Lookup("truenas.alerts")
	m, _, _ := r.reg.Integration("truenas")
	if !integration.PrivateCard(m, spec) {
		t.Fatal("truenas.alerts must be private")
	}
	for _, typ := range []string{"truenas.pools", "truenas.disks"} {
		s, _, _ := r.reg.Lookup(typ)
		if integration.PrivateCard(m, s) {
			t.Fatalf("%s must be public", typ)
		}
	}
}

// AC10
func TestErrors(t *testing.T) {
	tests := []struct {
		errname string
		code    string
		perm    string
	}{
		{"EACCES", integration.CodeMissingPermission, "READONLY_ADMIN"},
		{"ENOMETHOD", integration.CodeInvalidResponse, ""},
		{"EFAULT", integration.CodeUpstreamStatus, ""},
	}
	for _, tt := range tests {
		t.Run(tt.errname, func(t *testing.T) {
			r := newRig(t)
			r.f.errname = tt.errname
			res := r.fetch("truenas.pools", `{}`)
			if code(res) != tt.code || res.Error.Permission != tt.perm {
				t.Fatalf("%+v", res.Error)
			}
		})
	}
	for name, answer := range map[string]string{"not an array": `{"a":1}`, "a string": `"x"`} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.answers["pool.query"] = json.RawMessage(answer)
			if c := code(r.fetch("truenas.pools", `{}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("a wrong key", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "truenas", Origin: r.conn.Origin, Value: "wrong-key-0123456789", Rev: "r1", InsecureTLS: true}
		if c := code(r.fetch("truenas.pools", `{}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
	})
}

func TestOptionsAreChecked(t *testing.T) {
	r := newRig(t)
	for _, limit := range []string{"0", "21", "-1"} {
		spec, _, _ := r.reg.Lookup("truenas.alerts")
		if p := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","limit":`+limit+`}`), "o"); len(p) == 0 {
			t.Errorf("limit %s accepted", limit)
		}
	}
}

// AC8: Test sends system.info and passes only with a version.
func TestTestConnection(t *testing.T) {
	r := newRig(t)
	secret := &integration.Secret{Integration: "truenas", Origin: r.conn.Origin, Value: apiKey, InsecureTLS: true}
	m, _, _ := r.reg.Integration("truenas")
	if info := r.fr.TestConnection(t.Context(), New(), r.conn, m.Connection.Secret, secret); info != nil {
		t.Fatalf("test failed: %+v", info)
	}
	if got := r.f.called(); len(got) != 1 || got[0] != "system.info" {
		t.Fatalf("methods %v", got)
	}
	r.f.answers["system.info"] = json.RawMessage(`{"hostname":"x"}`)
	if info := r.fr.TestConnection(t.Context(), New(), r.conn, m.Connection.Secret, secret); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Fatalf("no version: %+v", info)
	}
}
