package unraid

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "7c1f0e2d9b8a4f6e5d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// request is what the test server saw.
type request struct {
	method, path, key, contentType, accept, query string
}

// upstream is an Unraid GraphQL endpoint made of fixtures. Every request
// must be a POST with the test key and a read query; it answers under
// /graphql and /unraid/graphql.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex
	// array, docker and vms answer their card's query, info the test
	// query, with status.
	array, docker, vms, info string
	// system, load and shares answer the M13b1 cards' queries.
	system, load, shares string
	// ups and notifications answer the M13b2 cards' queries; the warnings
	// variant of the notifications query has its own fixture.
	ups, notifications, warnings string
	status                       int
	// body, when set, replaces the fixture.
	body []byte
	seen []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, array: "array.json", docker: "docker.json", vms: "vms.json", info: "info.json", system: "system.json", load: "load.json", shares: "shares.json", ups: "ups.json", notifications: "notifications.json", warnings: "notifications-warnings.json", status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var in struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		u.t.Errorf("body %q: %v", raw, err)
	}
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("Content-Type"), r.Header.Get("Accept"), in.Query})
	array, docker, vms, info, status, body := u.array, u.docker, u.vms, u.info, u.status, u.body
	system, load, shares := u.system, u.load, u.shares
	ups, notifications, warnings := u.ups, u.notifications, u.warnings
	u.mu.Unlock()
	if r.Method != http.MethodPost {
		u.t.Errorf("%s %s: only POST is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("x-api-key"); got != testKey {
		u.t.Errorf("%s: x-api-key = %q", r.URL.Path, got)
	}
	if !strings.HasPrefix(in.Query, "query {") || strings.Contains(strings.ToLower(string(raw)), "mutation") {
		u.t.Errorf("not a read query: %q", raw)
	}
	if r.URL.Path != "/graphql" && r.URL.Path != "/unraid/graphql" {
		http.NotFound(w, r)
		return
	}
	name := info
	switch {
	case strings.Contains(in.Query, "upsDevices"):
		name = ups
	case strings.Contains(in.Query, "warningsAndAlerts"):
		name = warnings
	case strings.Contains(in.Query, "notifications"):
		name = notifications
	case strings.Contains(in.Query, "shares"):
		name = shares
	case strings.Contains(in.Query, "uptime"):
		name = system
	case strings.Contains(in.Query, "metrics"):
		name = load
	case strings.Contains(in.Query, "array"):
		name = array
	case strings.Contains(in.Query, "docker"):
		name = docker
	case strings.Contains(in.Query, "vms"):
		name = vms
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

// conn resolves a connection to rawURL as the server does.
func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, rawURL string) integration.Card {
	t.Helper()
	return cardOf(t, "unraid.array", rawURL)
}

func cardOf(t *testing.T, typ, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch
// directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("x-api-key", testKey)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

// secrets is an in-memory integration.SecretSource.
type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "unraid", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

// fetchThroughHost runs a fetch through the Fetcher, which injects the key.
func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func statusOf(t *testing.T, v integration.Value) integration.StatusData {
	t.Helper()
	var d integration.StatusData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestManifestIsValid(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "unraid" || m.Version != "1.2.0" {
		t.Errorf("manifest = %s %s", m.ID, m.Version)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	if want := (integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "x-api-key"}); c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 8 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	// type, view, stat, TTL, size (W x H).
	for i, want := range []struct {
		typ, view string
		stat      bool
		ttl       time.Duration
		w, h      int
	}{
		{"unraid.array", "status", true, time.Minute, 2, 3},
		{"unraid.docker", "status", true, time.Minute, 2, 3},
		{"unraid.vms", "status", true, time.Minute, 2, 3},
		{"unraid.system", "gauge", false, 15 * time.Second, 2, 3},
		{"unraid.load", "chart", true, time.Minute, 2, 2},
		{"unraid.shares", "status", true, 5 * time.Minute, 2, 3},
		{"unraid.ups", "gauge", true, 30 * time.Second, 2, 2},
		{"unraid.notifications", "list", true, time.Minute, 2, 3},
	} {
		typ, spec := want.typ, m.Cards[i]
		if spec.Type != typ || spec.View != want.view || spec.Stat != want.stat || spec.TTL != want.ttl || spec.W != want.w || spec.H != want.h {
			t.Errorf("card = %+v, want %+v", spec, want)
		}
		if len(spec.Fields) < 1 || spec.Fields[0].Type != integration.FieldConnection || !spec.Fields[0].Required {
			t.Errorf("%s fields = %+v", typ, spec.Fields)
		}
		for _, loc := range []string{"en", "es"} {
			for _, k := range []string{spec.LabelKey, spec.Fields[0].HelpKey} {
				if m.I18n[loc][k] == "" {
					t.Errorf("%s %s: no text for %q", typ, loc, k)
				}
			}
		}
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"system", "systemHelp", "load", "loadHelp", "shares", "sharesHelp", "cpu", "memory", "ups", "upsHelp", "notifications", "notificationsHelp", "battery", "upsLoad", "show", "showAll", "showWarnings", "limit"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text for %q", loc, k)
			}
		}
		// The key help ties each card to its permission (ADR 0061 Q7).
		help := m.I18n[loc]["keyHelp"]
		for _, p := range []string{"INFO:READ_ANY", "SHARE:READ_ANY", "CONFIG:READ_ANY", "NOTIFICATIONS:READ_ANY"} {
			if !strings.Contains(help, p) {
				t.Errorf("%s keyHelp lacks %s", loc, p)
			}
		}
	}
	if m.I18n["en"]["docker"] != "Unraid: Docker containers" || m.I18n["en"]["vms"] != "Unraid: virtual machines" {
		t.Errorf("labels = %q, %q", m.I18n["en"]["docker"], m.I18n["en"]["vms"])
	}
	for _, loc := range []string{"en", "es"} {
		help := m.I18n[loc]["keyHelp"]
		if !strings.Contains(help, `unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"`) ||
			!strings.Contains(help, "Settings → Management Access → API Keys") {
			t.Errorf("%s keyHelp = %q", loc, help)
		}
		for _, k := range []string{"urlHelp", "cardHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	for _, q := range []string{arrayQuery, dockerQuery, vmsQuery, testQuery, systemQuery, loadQuery, sharesQuery, upsQuery, notificationsQuery, warningsQuery} {
		if !strings.HasPrefix(q, "query {") || strings.Contains(strings.ToLower(q), "mutation") {
			t.Errorf("query %q is not a read query", q)
		}
	}
}

func TestRequest(t *testing.T) {
	for _, tt := range []struct{ path, want string }{
		{"", "/graphql"},
		{"/", "/graphql"},
		{"/unraid/?x=1#dash", "/unraid/graphql"},
	} {
		u := newUpstream(t)
		raw := u.srv.URL + tt.path
		r := fetchThroughHost(t, card(t, raw), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%q: result = %+v", tt.path, r)
		}
		reqs := u.requests()
		want := request{http.MethodPost, tt.want, testKey, "application/json", "application/json", arrayQuery}
		if len(reqs) != 1 || reqs[0] != want {
			t.Errorf("%q: requests = %+v, want %+v", tt.path, reqs, want)
		}
	}
}

func TestMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	temp := func(n int64) *int64 { return &n }
	use := func(used, total int64) *integration.Usage { return &integration.Usage{Used: used, Total: total} }
	const tb = 1_000_000_000_000
	want := integration.StatusData{
		Summary: &integration.StatusRow{Name: "tower", State: "warning", Usage: use(7.6*tb, 12*tb)},
		Items: []integration.StatusRow{
			{Name: "parity", State: "ok", Temp: temp(36)},
			{Name: "disk1", State: "ok", Usage: use(3.1*tb, 4*tb), Temp: temp(34)},
			{Name: "disk2", State: "ok", Usage: use(2.4*tb, 4*tb)},
			{Name: "disk3", State: "error", Usage: use(2.1*tb, 4*tb), Temp: temp(41)},
			// disk4 is an empty slot
			{Name: "cache", State: "ok", Usage: use(0.35*tb, 1*tb), Temp: temp(45)},
			{Name: "cache2", State: "warning", Temp: temp(44)},
		},
	}
	if got := statusOf(t, v); !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("data =\n%s\nwant\n%s", gj, wj)
	}
	if want := (integration.Stat{Value: "63", Unit: "%", Label: "tower"}); v.Stat == nil || *v.Stat != want {
		t.Errorf("stat = %+v, want %+v", v.Stat, want)
	}
	checked, err := integration.CheckValue("status", true, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) || *checked.Stat != *v.Stat {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}
}

func TestStoppedArray(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.array = "array-stopped.json" })
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"summary":{"name":"tower","state":"stopped"},"items":[{"name":"disk1","state":"ok"}]}`
	if string(v.Data) != want || v.Stat != nil {
		t.Errorf("value = %s %+v, want %s and no stat", v.Data, v.Stat, want)
	}
}

func TestStates(t *testing.T) {
	arrays := map[string]string{
		"STARTED": "ok", "STOPPED": "stopped", "NEW_ARRAY": "warning", "RECON_DISK": "warning",
		"DISABLE_DISK": "warning", "SWAP_DSBL": "warning", "INVALID_EXPANSION": "error",
		"PARITY_NOT_BIGGEST": "error", "TOO_MANY_MISSING_DISKS": "error", "NEW_DISK_TOO_SMALL": "error",
		"NO_DATA_DISKS": "error", "SOMETHING_NEW": "unknown", "": "unknown",
	}
	for in, want := range arrays {
		v, err := arrayValue(array{State: in}, "t")
		if err != nil || statusOf(t, v).Summary.State != want {
			t.Errorf("array %q → %s, want %s", in, v.Data, want)
		}
	}
	disks := map[string]string{
		"DISK_OK": "ok", "DISK_NEW": "warning", "DISK_DSBL_NEW": "warning", "DISK_NP_MISSING": "error",
		"DISK_INVALID": "error", "DISK_WRONG": "error", "DISK_DSBL": "error", "DISK_NP_DSBL": "error",
		"DISK_SOMETHING": "unknown", "": "unknown",
	}
	for in, want := range disks {
		v, err := arrayValue(array{State: "STARTED", Disks: []disk{{Name: "d", Status: in}}}, "t")
		d := statusOf(t, v)
		wantSummary := "ok"
		if want == "warning" || want == "error" {
			wantSummary = "warning"
		}
		if err != nil || len(d.Items) != 1 || d.Items[0].State != want || d.Summary.State != wantSummary {
			t.Errorf("disk %q → %s, want %s (summary %s)", in, v.Data, want, wantSummary)
		}
	}
}

func TestSizesAndTemperatures(t *testing.T) {
	tests := []struct {
		name       string
		used, size string
		temp       string
		wantUsage  *integration.Usage
		wantTemp   *int64
	}{
		{"numbers", `500`, `1000`, `30`, &integration.Usage{Used: 512000, Total: 1024000}, ptr(30)},
		{"strings", `"500"`, `"1000"`, `-40`, &integration.Usage{Used: 512000, Total: 1024000}, ptr(-40)},
		{"null", `null`, `null`, `null`, nil, nil},
		{"zero size", `0`, `0`, `150`, nil, ptr(150)},
		{"used over size", `2000`, `1000`, `151`, nil, nil},
		{"negative", `-1`, `1000`, `-41`, nil, nil},
		{"fraction", `1.5`, `1000`, `30.5`, nil, nil},
		{"too big", `1`, `9007199254740992`, `"30"`, nil, nil},
		{"garbage", `"lots"`, `{}`, `true`, nil, nil},
	}
	for _, tt := range tests {
		d := disk{Name: "d", Status: "DISK_OK", FsUsed: json.RawMessage(tt.used), FsSize: json.RawMessage(tt.size), Temp: json.RawMessage(tt.temp)}
		v, err := arrayValue(array{State: "STARTED", Disks: []disk{d}}, "t")
		if err != nil {
			t.Fatal(err)
		}
		got := statusOf(t, v).Items[0]
		if !reflect.DeepEqual(got.Usage, tt.wantUsage) || !reflect.DeepEqual(got.Temp, tt.wantTemp) {
			t.Errorf("%s: usage %+v temp %v, want %+v %v", tt.name, got.Usage, got.Temp, tt.wantUsage, tt.wantTemp)
		}
	}
}

func ptr(n int64) *int64 { return &n }

// errCase is an upstream answer and the error it maps to.
type errCase struct {
	name    string
	status  int
	fixture string
	body    []byte
	code    string
	upCode  int
}

var errorCases = []errCase{
	{"401", http.StatusUnauthorized, "", []byte(`{}`), integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, "", []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
	{"404 (no API)", http.StatusNotFound, "", []byte(`Not Found`), integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, "", []byte(`{}`), integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, "login-page.html", nil, integration.CodeInvalidResponse, 0},
	{"JSON array", http.StatusOK, "", []byte(`[]`), integration.CodeInvalidResponse, 0},
	{"no data", http.StatusOK, "", []byte(`{}`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, "", []byte(`{"data":null` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
	{"UNAUTHENTICATED", http.StatusOK, "errors-unauthenticated.json", nil, integration.CodeUpstreamUnauthorized, 0},
	{"FORBIDDEN", http.StatusOK, "errors-forbidden.json", nil, integration.CodeMissingPermission, 0},
	{"unauthorized message only", http.StatusOK, "errors-message-only.json", nil, integration.CodeUpstreamUnauthorized, 0},
	{"other GraphQL error", http.StatusOK, "errors-other.json", nil, integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	for _, tt := range append(errorCases, errCase{"array of the wrong type", http.StatusOK, "", []byte(`{"data":{"array":"x"}}`), integration.CodeInvalidResponse, 0}) {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, tt.body; u.array = tt.fixture })
			_, err := New().Fetch(context.Background(), card(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestPartialData(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.array = "errors-partial.json" })
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	// A nullable field (a disk temperature) failed: GraphQL nulls only that
	// field, so the rest of the answer still renders. A refused non-null
	// field such as info would null the whole data instead.
	want := `{"summary":{"name":"tower","state":"ok","usage":{"used":512000,"total":1024000}},` +
		`"items":[{"name":"disk1","state":"ok","usage":{"used":512000,"total":1024000}}]}`
	if string(v.Data) != want || v.Stat == nil || v.Stat.Value != "50" || v.Stat.Label != "tower" {
		t.Errorf("value = %s %+v, want %s", v.Data, v.Stat, want)
	}
}

func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/unraid/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/graphql"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodPost || reqs[0].query != testQuery {
			t.Errorf("%q: requests = %+v", path, reqs)
		}
	}
	for _, tt := range append(errorCases, errCase{"info is null", http.StatusOK, "", []byte(`{"data":{"info":null}}`), integration.CodeInvalidResponse, 0}) {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, tt.body; u.info = tt.fixture })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                  secrets{},
		"secret for another origin":  keyFor(t, other.srv.URL),
		"secret for another service": secrets{"c1": {Integration: "jellyfin", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		r := fetchThroughHost(t, card(t, u.srv.URL), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, key: r.Header.Get("x-api-key")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "array.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != testKey {
			t.Errorf("own origin: x-api-key = %q", r.Header.Get("x-api-key"))
		}
		http.Redirect(w, r, other.URL+"/graphql", http.StatusFound)
	})
	fetchThroughHost(t, card(t, u.srv.URL), keyFor(t, u.srv.URL))
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].key != "" {
		t.Fatalf("other host saw %+v, want one request without the key", foreign)
	}
	// A 302 turns the POST into a GET (ADR 0041): whatever the other host
	// answers, the key never left its origin.
	if foreign[0].method != http.MethodGet {
		t.Errorf("redirected method = %s", foreign[0].method)
	}
}
