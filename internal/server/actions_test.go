package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// haToken is a made-up Home Assistant token.
const haToken = "eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJhY3Rpb25zLXRlc3QifQ.bm90LWEtcmVhbC1zaWduYXR1cmU"

// fakeHA is a stateful Home Assistant: GET /api/states/{id} serves from
// states, POST /api/services/{domain}/{service} checks the request, records
// it and updates states. It counts every request.
type fakeHA struct {
	t        *testing.T
	srv      *httptest.Server
	requests atomic.Int32
	mu       sync.Mutex
	states   map[string]string
	calls    []string // "POST /api/services/light/turn_off {"entity_id":"light.kitchen"}"
	fail     int      // answer services with this status
	block    chan struct{}
}

func newFakeHA(t *testing.T) *fakeHA {
	h := &fakeHA{t: t, states: map[string]string{
		"light.kitchen": "on", "switch.x": "off", "switch.y": "on", "scene.evening": "2026-12-07T09:00:00+00:00",
		"script.backup": "off", "button.doorbell": "unknown", "sensor.temp": "21.5", "binary_sensor.door": "off",
		"lock.front_door": "locked", "cover.garage": "closed", "alarm_control_panel.home": "disarmed",
		"climate.living": "heat", "valve.water": "open",
	}}
	h.srv = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHA) serve(w http.ResponseWriter, r *http.Request) {
	h.requests.Add(1)
	if r.Header.Get("Authorization") != "Bearer "+haToken {
		h.t.Errorf("%s %s without the bearer token", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/config" && r.Method == http.MethodGet {
		// Asked once per fetch of a card with a climate entity (M13a2).
		_, _ = w.Write([]byte(`{"unit_system":{"temperature":"°C"}}`))
		return
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/api/states/"); ok && r.Method == http.MethodGet {
		h.mu.Lock()
		st, found := h.states[id]
		h.mu.Unlock()
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprintf(w, `{"entity_id":%q,"state":%q,"attributes":{"friendly_name":%q},"last_changed":"2026-12-07T09:00:00+00:00"}`, id, st, id)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/services/")
	if !ok || r.Method != http.MethodPost {
		h.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/json" {
		h.t.Errorf("Content-Type %q", ct)
	}
	body, _ := io.ReadAll(r.Body)
	var b struct {
		EntityID string `json:"entity_id"`
	}
	if err := json.Unmarshal(body, &b); err != nil || string(body) != `{"entity_id":"`+b.EntityID+`"}` {
		h.t.Errorf("body %s", body)
	}
	h.mu.Lock()
	h.calls = append(h.calls, r.Method+" "+r.URL.Path+" "+string(body))
	fail, block := h.fail, h.block
	h.mu.Unlock()
	if block != nil {
		<-block
	}
	if fail != 0 {
		w.WriteHeader(fail)
		_, _ = w.Write([]byte(`{"message":"Service call failed."}`))
		return
	}
	_, service, _ := strings.Cut(rest, "/")
	h.mu.Lock()
	switch service {
	case "turn_off":
		h.states[b.EntityID] = "off"
	case "turn_on":
		h.states[b.EntityID] = "on"
	case "toggle":
		h.states[b.EntityID] = map[string]string{"on": "off", "off": "on"}[h.states[b.EntityID]]
	}
	h.mu.Unlock()
	_, _ = w.Write([]byte(`[]`))
}

// set changes the fake under its lock.
func (h *fakeHA) set(f func(h *fakeHA)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f(h)
}

func (h *fakeHA) serviceCalls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.calls...)
}

// signedInActor is a fake actor whose policy needs login on (like Unraid).
type signedInActor struct {
	integrationtest.Counter
	acted *atomic.Int32
}

func (signedInActor) ActionPolicy() integration.ActionPolicy { return integration.ActSignedIn }
func (signedInActor) Actions(integration.Card, *integration.Value) []integration.ActionTarget {
	return []integration.ActionTarget{{ID: "x", Actions: []string{integration.ActionStart}}}
}
func (a signedInActor) Act(context.Context, integration.Card, string, string, integration.Env) error {
	a.acted.Add(1)
	return nil
}

type actionEnv struct {
	ha     *fakeHA
	h      http.Handler
	clk    *testClock
	cookie *http.Cookie
	acted  *atomic.Int32
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

var haEntities = []string{"light.kitchen", "scene.evening", "script.backup", "button.doorbell", "sensor.temp",
	"binary_sensor.door", "lock.front_door", "cover.garage", "alarm_control_panel.home", "climate.living",
	"valve.water", "homeassistant.restart", "switch.x"}

// login is "" (off), "on" or "guest" (on with guest view).
func newActionEnv(t *testing.T, login string, opts Options, actDeadline ...time.Duration) *actionEnv {
	t.Helper()
	ha := newFakeHA(t)
	acted := &atomic.Int32{}
	reg, err := integration.NewRegistry(homeassistant.New(), signedInActor{acted: acted})
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := json.Marshal(haEntities)
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"h1","integration":"homeassistant","name":"HA","options":{"url":%q}},`+
		`{"id":"h2","integration":"homeassistant","name":"HA2","options":{"url":"http://other.lan:8123"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"ha1","type":"homeassistant.entities","w":2,"h":2,"options":{"connection":"h1","entities":%s}},`+
		`{"id":"ha2","type":"homeassistant.entities","w":2,"h":2,"options":{"connection":"h1","entities":["switch.y"]}},`+
		`{"id":"ns","type":"homeassistant.entities","w":2,"h":2,"options":{"connection":"h2","entities":["light.kitchen"]}},`+
		`{"id":"sa","type":"fake.counter","w":1,"h":1,"options":{"label":"A"}},`+
		`{"id":"l1","type":"link","w":1,"h":1,"options":{"label":"L","url":"https://l.lan"}}]}]}]}`,
		config.CurrentVersion, ha.srv.URL, ents)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("h1", "homeassistant", ha.srv.URL, false, haToken); err != nil {
		t.Fatal(err)
	}
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	opts.Version, opts.Static, opts.Config, opts.Integrations, opts.Secrets, opts.Now = "t", builtUI, store, cat, sec, clk.now
	opts.Values = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec, ActDeadline: deadlineOf(actDeadline)})
	if opts.Auth == nil {
		opts.Auth = testAuth(t)
	}
	e := &actionEnv{ha: ha, clk: clk, acted: acted}
	e.h = New(opts)
	switch login {
	case "on":
		e.cookie = enable(t, e.h, enableBody)
	case "guest":
		e.cookie = enable(t, e.h, strings.Replace(enableBody, `"guestView":false`, `"guestView":true`, 1))
	}
	return e
}

func deadlineOf(d []time.Duration) time.Duration {
	if len(d) > 0 {
		return d[0]
	}
	return 0
}

func enable(t *testing.T, h http.Handler, body string) *http.Cookie {
	t.Helper()
	res := send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: body})
	wantStatus(t, res, http.StatusOK, "")
	return sessionCookie(t, res)
}

// actReq is one request to the action route.
type actReq struct {
	card, body string
	cookie     *http.Cookie
	headers    map[string]string
	method     string
}

func (e *actionEnv) act(t *testing.T, r actReq) *httptest.ResponseRecorder {
	t.Helper()
	method := r.method
	if method == "" {
		method = http.MethodPost
	}
	req := httptest.NewRequestWithContext(t.Context(), method, "/api/cards/"+r.card+"/action", strings.NewReader(r.body))
	req.Host = "localhost"
	req.RemoteAddr = "10.0.0.2:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *actionEnv) values(t *testing.T, cookie *http.Cookie, ids string) map[string]json.RawMessage {
	t.Helper()
	res := send(t, e.h, authReq{method: http.MethodGet, path: "/api/values?cards=" + ids, cookie: cookie})
	wantStatus(t, res, http.StatusOK, "")
	var out map[string]json.RawMessage
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// logLines returns the lines of s whose message is msg.
func logLines(s *syncBuffer, msg string) []string {
	var out []string
	for l := range strings.SplitSeq(s.String(), "\n") {
		if strings.Contains(l, `msg="`+msg+`"`) {
			out = append(out, l)
		}
	}
	return out
}

const offBody = `{"target":"light.kitchen","action":"turn_off"}`

func TestActionAccess(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	proxyOpts := Options{AuthHeader: "Remote-User", TrustedProxies: trusted}
	tests := []struct {
		name, login, card, body string
		opts                    Options
		useCookie               bool
		headers                 map[string]string
		method                  string
		status                  int
		code, user, via         string
	}{
		{name: "login off", card: "ha1", body: offBody, status: 200, user: "-", via: "none"},
		{name: "guest no session", login: "guest", card: "ha1", body: offBody, status: 401, code: "unauthenticated"},
		{name: "login on no session", login: "on", card: "ha1", body: offBody, status: 401, code: "unauthenticated"},
		{name: "session", login: "on", card: "ha1", body: offBody, useCookie: true, status: 200, user: "admin", via: "session"},
		{name: "proxy user", login: "on", card: "ha1", body: offBody, opts: proxyOpts, headers: map[string]string{"Remote-User": "Ana"}, status: 200, user: "ana", via: "proxy"},
		{name: "signed-in policy, login off", card: "sa", body: `{"target":"x","action":"start"}`, status: 403, code: "login_required"},
		{name: "cross origin", card: "ha1", body: offBody, headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, status: 403, code: "cross_origin"},
		{name: "GET", card: "ha1", method: http.MethodGet, status: 405, code: "method_not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLog(t)
			e := newActionEnv(t, tt.login, tt.opts)
			r := actReq{card: tt.card, body: tt.body, headers: tt.headers, method: tt.method}
			if tt.useCookie {
				r.cookie = e.cookie
			}
			res := e.act(t, r)
			wantStatus(t, res, tt.status, tt.code)
			calls := e.ha.serviceCalls()
			if tt.status != 200 {
				if n := e.ha.requests.Load(); n != 0 {
					t.Fatalf("%d upstream requests for a refusal", n)
				}
				if e.acted.Load() != 0 {
					t.Fatal("the fake actor acted")
				}
				return
			}
			if len(calls) != 1 || calls[0] != `POST /api/services/light/turn_off {"entity_id":"light.kitchen"}` {
				t.Fatalf("service calls %v", calls)
			}
			lines := logLines(logs, "card action")
			if len(lines) != 1 || !strings.Contains(lines[0], "user="+tt.user) || !strings.Contains(lines[0], "via="+tt.via) {
				t.Fatalf("audit log %v", lines)
			}
		})
	}

	// The signed-in policy offers no actions with login off.
	e := newActionEnv(t, "", Options{})
	if v := e.values(t, nil, "sa"); strings.Contains(string(v["sa"]), `"actions"`) {
		t.Fatalf("sa with login off: %s", v["sa"])
	}
}

func TestActionValidation(t *testing.T) {
	refused := [][2]string{
		{"lock.front_door", "turn_on"}, {"cover.garage", "toggle"}, {"alarm_control_panel.home", "turn_off"},
		{"climate.living", "turn_on"}, {"valve.water", "turn_off"}, {"homeassistant.restart", "turn_on"},
		{"homeassistant.restart", "restart"}, {"light.kitchen", "press"}, {"light.kitchen", "set_brightness"},
		{"scene.evening", "turn_off"}, {"switch.x", "start"},
		{"switch.y", "turn_on"}, // exists in HA, saved on another card only
	}
	type tc struct {
		name, card, body, contentType string
		status                        int
		code                          string
	}
	tests := []tc{
		{name: "unknown card", card: "nope", body: offBody, status: 404, code: "not_found"},
		{name: "link card", card: "l1", body: offBody, status: 404, code: "not_found"},
		{name: "no secret", card: "ns", body: offBody, status: 409, code: "missing_secret"},
		{name: "extra field", card: "ha1", body: `{"target":"light.kitchen","action":"turn_on","data":{"brightness":10}}`, status: 400, code: "invalid_json"},
		{name: "too large", card: "ha1", body: `{"target":"light.kitchen","action":"turn_on","x":"` + strings.Repeat("a", 1100) + `"}`, status: 413, code: "too_large"},
		{name: "not JSON", card: "ha1", body: offBody, contentType: "text/plain", status: 415, code: "unsupported_media_type"},
		{name: "empty target", card: "ha1", body: `{"target":"","action":"turn_on"}`, status: 400, code: "bad_request"},
		{name: "long target", card: "ha1", body: `{"target":"` + strings.Repeat("a", 256) + `","action":"turn_on"}`, status: 400, code: "bad_request"},
	}
	for _, p := range refused {
		tests = append(tests, tc{name: p[0] + "/" + p[1], card: "ha1", body: fmt.Sprintf(`{"target":%q,"action":%q}`, p[0], p[1]), status: 403, code: "action_not_allowed"})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newActionEnv(t, "", Options{})
			r := actReq{card: tt.card, body: tt.body}
			if tt.contentType != "" {
				r.headers = map[string]string{"Content-Type": tt.contentType}
			}
			wantStatus(t, e.act(t, r), tt.status, tt.code)
			if n := e.ha.requests.Load(); n != 0 {
				t.Fatalf("%d upstream requests", n)
			}
		})
	}
}

// actResult decodes an action response.
type actResult struct {
	OK     bool `json:"ok"`
	Result *struct {
		Value   *integration.Value  `json:"value"`
		Actions map[string][]string `json:"actions"`
	} `json:"result"`
	Error *struct {
		Code   string `json:"code"`
		Status int    `json:"status"`
	} `json:"error"`
}

func decodeAct(t *testing.T, res *httptest.ResponseRecorder) actResult {
	t.Helper()
	wantStatus(t, res, http.StatusOK, "")
	var r actResult
	if err := json.Unmarshal(res.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestActionUpstreamResults(t *testing.T) {
	for _, tt := range []struct {
		status int
		code   string
	}{
		{401, "upstream_unauthorized"}, {400, "upstream_status"}, {404, "upstream_status"},
		{500, "upstream_status"}, {503, "upstream_status"},
	} {
		e := newActionEnv(t, "", Options{})
		e.ha.set(func(h *fakeHA) { h.fail = tt.status })
		r := decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody}))
		if r.OK || r.Error == nil || r.Error.Code != tt.code {
			t.Fatalf("%d: %+v", tt.status, r)
		}
		wantStatus := 0
		if tt.code == "upstream_status" {
			wantStatus = tt.status
		}
		if r.Error.Status != wantStatus {
			t.Fatalf("%d: status %d", tt.status, r.Error.Status)
		}
	}

	// Unreachable.
	e := newActionEnv(t, "", Options{})
	e.ha.srv.Close()
	if r := decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody})); r.OK || r.Error.Code != "upstream_unreachable" {
		t.Fatalf("unreachable: %+v", r)
	}

	// Slower than the action deadline.
	e = newActionEnv(t, "", Options{}, 50*time.Millisecond)
	block := make(chan struct{})
	e.ha.set(func(h *fakeHA) { h.block = block })
	r := decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody}))
	close(block)
	if r.OK || r.Error.Code != "upstream_timeout" {
		t.Fatalf("slow: %+v", r)
	}
}

func TestActionRefreshesAndAdvertisesActions(t *testing.T) {
	e := newActionEnv(t, "on", Options{})
	tog := []string{"toggle", "turn_on", "turn_off"}
	wantActions := map[string][]string{"light.kitchen": tog, "scene.evening": {"activate"}, "script.backup": {"run"},
		"button.doorbell": {"press"}, "switch.x": tog}
	v := e.values(t, e.cookie, "ha1")
	var entry struct {
		Actions map[string][]string `json:"actions"`
	}
	if err := json.Unmarshal(v["ha1"], &entry); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entry.Actions, wantActions) {
		t.Fatalf("actions = %v", entry.Actions)
	}
	r := decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody, cookie: e.cookie}))
	if !r.OK || r.Result == nil || r.Result.Value == nil {
		t.Fatalf("action result %+v", r)
	}
	if on := kitchenOn(t, r.Result.Value.Data); on {
		t.Fatal("result still shows the light on")
	}
	if !reflect.DeepEqual(r.Result.Actions, wantActions) {
		t.Fatalf("result actions = %v", r.Result.Actions)
	}
	// The next poll shows it too, within the 15 s TTL.
	var next struct {
		Value integration.Value `json:"value"`
	}
	if err := json.Unmarshal(e.values(t, e.cookie, "ha1")["ha1"], &next); err != nil {
		t.Fatal(err)
	}
	if kitchenOn(t, next.Value.Data) {
		t.Fatal("next values still show the light on")
	}

	// Guests (guest view on, not signed in) get no actions at all.
	g := newActionEnv(t, "guest", Options{})
	if s := string(g.values(t, nil, "ha1")["ha1"]); !strings.Contains(s, `"value"`) || strings.Contains(s, `"actions"`) {
		t.Fatalf("guest entry %s", s)
	}
	// Login off: actions for everyone.
	off := newActionEnv(t, "", Options{})
	if s := string(off.values(t, nil, "ha1")["ha1"]); !strings.Contains(s, `"actions":{`) {
		t.Fatalf("login off entry %s", s)
	}
}

func kitchenOn(t *testing.T, data json.RawMessage) bool {
	t.Helper()
	var d integration.EntitiesData
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	for _, it := range d.Items {
		if it.ID == "light.kitchen" {
			return it.On != nil && *it.On
		}
	}
	t.Fatal("no light.kitchen row")
	return false
}

func TestActionRateLimitAndAudit(t *testing.T) {
	logs := captureLog(t)
	e := newActionEnv(t, "", Options{})
	decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody}))
	res := e.act(t, actReq{card: "ha1", body: `{"target":"light.kitchen","action":"turn_on"}`})
	wantStatus(t, res, http.StatusTooManyRequests, "rate_limited")
	if res.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After %q", res.Header().Get("Retry-After"))
	}
	if n := len(e.ha.serviceCalls()); n != 1 {
		t.Fatalf("%d service calls, the limited one reached HA", n)
	}
	// Another card in the same second.
	decodeAct(t, e.act(t, actReq{card: "ha2", body: `{"target":"switch.y","action":"turn_off"}`}))
	e.clk.add(time.Second)
	decodeAct(t, e.act(t, actReq{card: "ha1", body: `{"target":"light.kitchen","action":"turn_on"}`}))
	// An upstream failure and a refusal are logged too.
	e.clk.add(time.Second)
	e.ha.set(func(h *fakeHA) { h.fail = 500 })
	decodeAct(t, e.act(t, actReq{card: "ha1", body: `{"target":"switch.x","action":"toggle"}`}))
	wantStatus(t, e.act(t, actReq{card: "ha1", body: `{"target":"lock.front_door","action":"turn_on"}`}), 403, "action_not_allowed")

	lines := logLines(logs, "card action")
	want := []string{"result=ok", "result=ok", "result=ok", "result=upstream_status", "result=action_not_allowed"}
	if len(lines) != len(want) {
		t.Fatalf("%d audit lines, want %d:\n%s", len(lines), len(want), strings.Join(lines, "\n"))
	}
	for i, l := range lines {
		for _, k := range []string{"card=", "integration=homeassistant", "target=", "action=", "user=-", "via=none", "ip=10.0.0.2", want[i]} {
			if !strings.Contains(l, k) {
				t.Errorf("line %d lacks %s: %s", i, k, l)
			}
		}
	}
	all := logs.String()
	for _, secret := range []string{haToken, "Authorization", "Bearer", e.ha.srv.URL, strings.TrimPrefix(e.ha.srv.URL, "http://")} {
		if strings.Contains(all, secret) {
			t.Fatalf("log contains %q:\n%s", secret, all)
		}
	}
}

func TestRefusalLogIsLimited(t *testing.T) {
	logs := captureLog(t)
	e := newActionEnv(t, "", Options{})
	refuse := func(target string) {
		t.Helper()
		body := fmt.Sprintf(`{"target":%q,"action":"turn_on"}`, target)
		wantStatus(t, e.act(t, actReq{card: "ha1", body: body}), 403, "action_not_allowed")
	}
	for i := range 50 {
		refuse(fmt.Sprintf("junk.%d", i))
	}
	if n := len(logLines(logs, "card action")); n != 1 {
		t.Fatalf("%d refusal lines in one second, want 1", n)
	}
	// Another card has its own budget; the first one logs again a second later.
	wantStatus(t, e.act(t, actReq{card: "ha2", body: `{"target":"x.y","action":"turn_on"}`}), 403, "action_not_allowed")
	e.clk.add(time.Second)
	refuse("junk.again")
	if n := len(logLines(logs, "card action")); n != 3 {
		t.Fatalf("%d refusal lines, want 3", n)
	}
	// Refusals never use up the action budget.
	decodeAct(t, e.act(t, actReq{card: "ha1", body: offBody}))
	if n := e.ha.requests.Load(); n == 0 {
		t.Fatal("the allowed action did not reach Home Assistant")
	}
}
