package frigate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// testToken is a made-up Frigate JWT.
const testToken = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ2aWV3ZXIifQ.bm90LWEtcmVhbC1zaWduYXR1cmU"

// now is the fixed clock of the tests: 2026-12-08T09:00:00Z.
var now = time.Unix(1796720400, 0).UTC()

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upstream is a Frigate answering /api/events (also under a /frigate
// sub-path) with body and status; it records every request.
type upstream struct {
	srv *httptest.Server

	mu     sync.Mutex
	seen   []*http.Request
	status int
	body   []byte
}

func newUpstream(t *testing.T, body []byte) *upstream {
	u := &upstream{status: http.StatusOK, body: body}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, r.Clone(context.Background()))
		status, body := u.status, u.body
		u.mu.Unlock()
		if p := strings.TrimPrefix(r.URL.Path, "/frigate"); r.Method != http.MethodGet || p != "/api/events" && p != "/api/stats" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(u.srv.Close)
	return u
}

// only returns the one request the upstream received, failing the test
// cleanly when it got another number.
func (u *upstream) only(t *testing.T) *http.Request {
	t.Helper()
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	return reqs[0]
}

func (u *upstream) requests() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.seen...)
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

func card(t *testing.T, rawURL string, opts map[string]any) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	o := map[string]any{"connection": "c1"}
	for k, v := range opts {
		o[k] = v
	}
	raw, _ := json.Marshal(o)
	spec := New().Manifest().Cards[0]
	canon, err := integration.CanonicalOptions(spec.Fields, raw)
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "frigate.events", Options: canon, Connection: &c}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

// fetch runs a fetch as the server does: through the Fetcher, which injects
// a saved token and checks the value.
func fetch(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

type item struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	Source   string `json:"source,omitempty"`
	Time     string `json:"time,omitempty"`
	Image    string `json:"image,omitempty"`
}

func itemsOf(t *testing.T, r integration.Result) []item {
	t.Helper()
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var d struct{ Items []item }
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func env() integration.Env {
	return integration.Env{
		HTTP:      outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true}),
		UserAgent: "NaviDock-test", Now: func() time.Time { return now },
	}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

func TestManifestIsValid(t *testing.T) {
	f := New()
	reg, err := integration.NewRegistry(f)
	if err != nil {
		t.Fatal(err)
	}
	m := f.Manifest()
	if m.ID != "frigate" || m.Version != "1.2.0" || !m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Version, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 1 || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "access", HelpKey: "accessHelp", In: integration.SecretInHeader,
		Name: "Authorization", Prefix: "Bearer ", Optional: true}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 3 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "frigate.events" || spec.View != "list" || !spec.Stat || spec.TTL != time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	if got, _, _ := reg.Lookup("frigate.events"); got.TTL != time.Minute {
		t.Errorf("registry TTL = %v", got.TTL)
	}
	fields := map[string]integration.Field{}
	for _, fl := range spec.Fields {
		fields[fl.Key] = fl
	}
	if fl := fields["connection"]; fl.Type != integration.FieldConnection || !fl.Required {
		t.Errorf("connection field = %+v", fl)
	}
	for _, k := range []string{"cameras", "labels"} {
		if fl := fields[k]; fl.Type != integration.FieldList || fl.Items != integration.FieldText || fl.Required || fl.MaxItems != 10 || fl.MaxLength != 64 {
			t.Errorf("%s field = %+v", k, fl)
		}
	}
	if fl := fields["limit"]; fl.Type != integration.FieldNumber || *fl.Min != 1 || *fl.Max != 20 || string(fl.Default) != "10" {
		t.Errorf("limit field = %+v", fl)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"urlHelp", "accessHelp", "camerasHelp", "labelsHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
		for _, port := range []string{"5000", "8971"} {
			if !strings.Contains(m.I18n[loc]["urlHelp"], port) {
				t.Errorf("%s urlHelp does not explain port %s", loc, port)
			}
		}
		for l := range labelTexts {
			if m.I18n[loc]["label."+l] == "" {
				t.Errorf("%s: no text for label %s", loc, l)
			}
		}
	}
}

func TestValidateOptions(t *testing.T) {
	f := New()
	spec := f.Manifest().Cards[0]
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{"connection":"c1"}`, nil},
		{`{"connection":"c1","cameras":["front_door","Back-Yard2"],"labels":["person","traffic light","license_plate"],"limit":20}`, nil},
		{`{"connection":"c1","cameras":["front door","a,b","../api","cámara"]}`, []integration.Problem{
			{Path: "o.cameras[0]", Code: "invalid_format"}, {Path: "o.cameras[1]", Code: "invalid_format"},
			{Path: "o.cameras[2]", Code: "invalid_format"}, {Path: "o.cameras[3]", Code: "invalid_format"},
		}},
		{`{"connection":"c1","labels":["person,car","a  b","x&y=1"]}`, []integration.Problem{
			{Path: "o.labels[0]", Code: "invalid_format"}, {Path: "o.labels[1]", Code: "invalid_format"},
			{Path: "o.labels[2]", Code: "invalid_format"},
		}},
	}
	for _, tt := range tests {
		if got := integration.CheckCardOptions(spec, f, json.RawMessage(tt.opts), "o"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: problems = %+v, want %+v", tt.opts, got, tt.want)
		}
	}
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = fmt.Sprintf("cam%d", i)
	}
	many, _ := json.Marshal(map[string]any{"connection": "c1", "cameras": eleven})
	for _, opts := range []string{`{}`, `{"connection":"c1","limit":0}`, `{"connection":"c1","limit":21}`, string(many),
		`{"connection":"c1","labels":["` + strings.Repeat("a", 65) + `"]}`} {
		if got := integration.CheckCardOptions(spec, f, json.RawMessage(opts), "o"); len(got) == 0 {
			t.Errorf("%s: accepted", opts)
		}
	}
}

func TestFetchEvents(t *testing.T) {
	u := newUpstream(t, fixture(t, "events.json"))
	r := fetch(t, card(t, u.srv.URL, nil), nil)
	want := []item{
		{Title: "person", TitleKey: "label.person", Source: "front_door · porch, driveway", Time: "2026-12-08T08:50:00Z",
			Image: "card-image:1796719800.512345-abc123"},
		// An id the target pattern refuses gets no image (M6d).
		{Title: "car", TitleKey: "label.car", Source: "driveway", Time: "2026-12-08T07:50:00Z"},
		{Title: "zebra", Source: "garden · lawn", Time: "2026-12-07T21:46:40Z", Image: "card-image:1796680000.25-ghi789"},
	}
	if got := itemsOf(t, r); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %+v\nwant %+v", got, want)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "4" || r.Value.Stat.Label != "" {
		t.Errorf("stat = %+v, want 4 events", r.Value.Stat)
	}
	raw, _ := json.Marshal(r.Value)
	for _, leak := range []string{"Ana", "thumbnail", "snapshot", "http", "../", "config"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("value carries %q: %s", leak, raw)
		}
	}
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests", len(reqs))
	}
	q := reqs[0].URL.Query()
	wantQ := url.Values{"after": {"1796634000"}, "include_thumbnails": {"0"}, "limit": {"100"}}
	if !reflect.DeepEqual(q, wantQ) {
		t.Errorf("query = %v, want %v", q, wantQ)
	}
	if got := reqs[0].Header.Get("Authorization"); got != "" {
		t.Errorf("Authorization = %q without a saved token", got)
	}
	if got := reqs[0].Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept = %q", got)
	}
}

func TestFetchFiltersAndPath(t *testing.T) {
	for _, path := range []string{"/", "/frigate", "/frigate/?x=1#y"} {
		t.Run(path, func(t *testing.T) {
			u := newUpstream(t, fixture(t, "events.json"))
			r := fetch(t, card(t, u.srv.URL+path, map[string]any{
				"cameras": []string{"front_door", "driveway"}, "labels": []string{"person", "traffic light"}, "limit": 1,
			}), nil)
			if items := itemsOf(t, r); len(items) != 1 || items[0].Title != "person" {
				t.Errorf("items = %+v, want the newest only", items)
			}
			if r.Value.Stat.Value != "4" {
				t.Errorf("stat = %+v: counts every event, not only those shown", r.Value.Stat)
			}
			req := u.only(t)
			prefix := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/")
			if req.URL.Path != prefix+"/api/events" {
				t.Errorf("path = %s", req.URL.Path)
			}
			q := req.URL.Query()
			if q.Get("cameras") != "front_door,driveway" || q.Get("labels") != "person,traffic light" || q.Get("x") != "" {
				t.Errorf("query = %s", req.URL.RawQuery)
			}
		})
	}
}

func TestStatCap(t *testing.T) {
	var events []map[string]any
	for i := range eventCap {
		events = append(events, map[string]any{"id": fmt.Sprint(i), "label": "person", "camera": "c", "zones": []string{},
			"start_time": float64(now.Unix() - int64(i)), "has_clip": false, "has_snapshot": false, "data": map[string]any{}})
	}
	body, _ := json.Marshal(events)
	u := newUpstream(t, body)
	r := fetch(t, card(t, u.srv.URL, nil), nil)
	if items := itemsOf(t, r); len(items) != 10 {
		t.Errorf("%d items, want the default 10", len(items))
	}
	if r.Value.Stat.Value != "100+" {
		t.Errorf("stat = %+v, want 100+", r.Value.Stat)
	}
}

func TestFetchWithToken(t *testing.T) {
	u := newUpstream(t, fixture(t, "empty.json"))
	src := secrets{"c1": {Integration: "frigate", Origin: conn(t, u.srv.URL).Origin, Value: testToken, Rev: "1"}}
	r := fetch(t, card(t, u.srv.URL, nil), src)
	if items := itemsOf(t, r); len(items) != 0 || r.Value.Stat.Value != "0" {
		t.Errorf("value = %+v", r.Value)
	}
	if got := u.only(t).Header.Get("Authorization"); got != "Bearer "+testToken {
		t.Errorf("Authorization = %q, want the bearer token", got)
	}
}

func TestFetchErrors(t *testing.T) {
	big := []byte("[" + strings.Repeat(`{"label":"person","camera":"c","zones":[],"start_time":1},`, maxBodyBytes/50) + "{}]")
	tests := []struct {
		name   string
		status int
		body   []byte
		code   string
		upst   int
	}{
		{"unauthorized", http.StatusUnauthorized, []byte(`{"message":"Unauthorized"}`), integration.CodeUpstreamUnauthorized, 401},
		{"forbidden", http.StatusForbidden, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
		{"server error", http.StatusInternalServerError, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"not an array", http.StatusOK, fixture(t, "not-array.json"), integration.CodeInvalidResponse, 0},
		{"malformed", http.StatusOK, fixture(t, "malformed.json"), integration.CodeInvalidResponse, 0},
		{"null", http.StatusOK, []byte(`null`), integration.CodeInvalidResponse, 0},
		{"too large", http.StatusOK, big, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.body)
			u.status = tt.status
			_, err := New().Fetch(t.Context(), card(t, u.srv.URL, nil), env())
			if c, s := code(err); c != tt.code || s != tt.upst {
				t.Errorf("error = %v, want %s %d", err, tt.code, tt.upst)
			}
			r := fetch(t, card(t, u.srv.URL, nil), nil)
			if r.Error == nil || r.Error.Code != tt.code {
				t.Errorf("through the host: %+v", r)
			}
		})
	}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "frigate.events", Options: json.RawMessage(`{}`)}, env()); err == nil {
		t.Error("no connection: no error")
	} else if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: %v", err)
	}
}

func TestConnectionTest(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   []byte
		code   string
	}{
		{"ok", http.StatusOK, fixture(t, "events.json"), ""},
		{"ok empty", http.StatusOK, fixture(t, "empty.json"), ""},
		{"unauthorized", http.StatusUnauthorized, []byte(`{}`), integration.CodeUpstreamUnauthorized},
		{"not frigate", http.StatusOK, []byte(`<html>Frigate</html>`), integration.CodeInvalidResponse},
		{"not an array", http.StatusOK, fixture(t, "not-array.json"), integration.CodeInvalidResponse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.body)
			u.status = tt.status
			err := New().TestConnection(t.Context(), conn(t, u.srv.URL+"/frigate/"), env())
			if c, _ := code(err); c != tt.code || (tt.code == "" && err != nil) {
				t.Errorf("error = %v, want %q", err, tt.code)
			}
			req := u.only(t)
			if req.URL.Path != "/frigate/api/events" || req.URL.RawQuery != "include_thumbnails=0&limit=1" {
				t.Errorf("request = %s", req.URL)
			}
		})
	}
	var lc = httptest.NewServer(http.NotFoundHandler())
	addr := lc.URL
	lc.Close()
	if err := New().TestConnection(t.Context(), conn(t, addr), env()); err == nil {
		t.Error("unreachable: no error")
	}
}
