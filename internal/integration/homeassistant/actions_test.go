package homeassistant

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// serviceCall is one request the service mock received.
type serviceCall struct {
	method, path, auth, contentType, body string
}

// serviceMock answers POST /api/services/... with status and the fixture
// body; it records every request.
type serviceMock struct {
	srv    *httptest.Server
	mu     sync.Mutex
	calls  []serviceCall
	status int
	body   []byte
}

func newServiceMock(t *testing.T) *serviceMock {
	m := &serviceMock{status: http.StatusOK, body: fixture(t, "service-empty.json")}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.calls = append(m.calls, serviceCall{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(b)})
		status, body := m.status, m.body
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *serviceMock) got() []serviceCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]serviceCall(nil), m.calls...)
}

// actThroughHost runs an action as the server does: through the Fetcher,
// which injects the token.
func actThroughHost(t *testing.T, c integration.Card, target, action string) *integration.ErrorInfo {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	actor, ok := reg.Actor("homeassistant.entities")
	if !ok {
		t.Fatal("homeassistant is not an actor")
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: tokenFor(t, c.Connection.Origin)})
	return f.Act(context.Background(), reg, c, actor, target, action)
}

func TestActMapping(t *testing.T) {
	type tc struct{ id, action, path string }
	var tests []tc
	for _, d := range []string{"switch", "light", "input_boolean", "fan"} {
		for _, a := range []string{"toggle", "turn_on", "turn_off"} {
			tests = append(tests, tc{d + ".x", a, "/api/services/" + d + "/" + a})
		}
	}
	tests = append(tests,
		tc{"scene.evening", "activate", "/api/services/scene/turn_on"},
		tc{"script.backup", "run", "/api/services/script/turn_on"},
		tc{"button.doorbell", "press", "/api/services/button/press"},
		tc{"input_button.reset", "press", "/api/services/input_button/press"},
	)
	for _, prefix := range []string{"", "/ha"} {
		for _, tt := range tests {
			t.Run(prefix+tt.id+"/"+tt.action, func(t *testing.T) {
				m := newServiceMock(t)
				c := card(t, m.srv.URL+prefix+"/", tt.id)
				if info := actThroughHost(t, c, tt.id, tt.action); info != nil {
					t.Fatalf("Act = %+v", info)
				}
				want := []serviceCall{{http.MethodPost, prefix + tt.path, wantAuth, "application/json", `{"entity_id":"` + tt.id + `"}`}}
				if got := m.got(); !reflect.DeepEqual(got, want) {
					t.Fatalf("requests %+v, want %+v", got, want)
				}
			})
		}
	}
}

func TestActions(t *testing.T) {
	c := card(t, "http://ha.local:8123", "light.kitchen", "sensor.temp", "scene.evening", "light.kitchen",
		"script.backup", "button.doorbell", "lock.front_door", "cover.garage", "binary_sensor.door", "homeassistant.restart",
		"input_button.reset", "fan.bedroom", "alarm_control_panel.home", "climate.living", "valve.water")
	got := New().Actions(c, nil)
	tog := []string{"toggle", "turn_on", "turn_off"}
	want := []integration.ActionTarget{
		{ID: "light.kitchen", Actions: tog},
		{ID: "scene.evening", Actions: []string{"activate"}},
		{ID: "script.backup", Actions: []string{"run"}},
		{ID: "button.doorbell", Actions: []string{"press"}},
		{ID: "input_button.reset", Actions: []string{"press"}},
		{ID: "fan.bedroom", Actions: tog},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Actions = %+v\nwant %+v", got, want)
	}
	if New().ActionPolicy() != integration.ActWrite {
		t.Fatal("policy is not the write class")
	}
	// Home Assistant answers at once: the default 10 s action deadline.
	if _, ok := any(New()).(integration.ActionDeadliner); ok {
		t.Fatal("Home Assistant asks for its own action deadline")
	}
}

func TestActRefusedPairsSendNothing(t *testing.T) {
	m := newServiceMock(t)
	pairs := [][2]string{
		{"lock.front_door", "turn_on"}, {"cover.garage", "toggle"}, {"alarm_control_panel.home", "turn_off"},
		{"climate.living", "turn_on"}, {"valve.water", "turn_off"}, {"homeassistant.restart", "turn_on"},
		{"light.kitchen", "press"}, {"light.kitchen", "set_brightness"}, {"scene.evening", "turn_off"},
		{"switch.x", "start"}, {"light.other", "turn_on"}, {"light.kitchen/../x", "turn_on"},
	}
	c := card(t, m.srv.URL, "lock.front_door", "cover.garage", "alarm_control_panel.home", "climate.living",
		"valve.water", "homeassistant.restart", "light.kitchen", "scene.evening", "switch.x")
	for _, p := range pairs {
		if err := New().Act(context.Background(), c, p[0], p[1], env()); err == nil {
			t.Errorf("Act(%s, %s) succeeded", p[0], p[1])
		}
	}
	if n := len(m.got()); n != 0 {
		t.Fatalf("%d requests for refused pairs", n)
	}
}

func TestActUpstreamResults(t *testing.T) {
	tests := []struct {
		status int
		body   string
		code   string
	}{
		{200, "service-light-off-changed.json", ""},
		{401, "", integration.CodeUpstreamUnauthorized},
		{400, "service-error-400.json", integration.CodeUpstreamStatus},
		{404, "", integration.CodeUpstreamStatus},
		{500, "service-error-500.json", integration.CodeUpstreamStatus},
		{503, "", integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		m := newServiceMock(t)
		var body []byte
		if tt.body != "" {
			body = fixture(t, tt.body)
		}
		m.mu.Lock()
		m.status, m.body = tt.status, body
		m.mu.Unlock()
		info := actThroughHost(t, card(t, m.srv.URL, "light.kitchen"), "light.kitchen", "turn_off")
		switch {
		case tt.code == "" && info != nil:
			t.Errorf("%d: Act = %+v", tt.status, info)
		case tt.code != "" && (info == nil || info.Code != tt.code):
			t.Errorf("%d: Act = %+v, want %s", tt.status, info, tt.code)
		case tt.code == integration.CodeUpstreamStatus && info.Status != tt.status:
			t.Errorf("%d: status %d", tt.status, info.Status)
		}
	}

	// A big answer is read with the cap and discarded.
	m := newServiceMock(t)
	m.mu.Lock()
	m.body = []byte("[" + strings.Repeat(`{"entity_id":"light.kitchen","state":"off"},`, 20000) + "{}]")
	m.mu.Unlock()
	if info := actThroughHost(t, card(t, m.srv.URL, "light.kitchen"), "light.kitchen", "turn_off"); info != nil {
		t.Fatalf("big answer: %+v", info)
	}

	// Unreachable.
	gone := httptest.NewServer(http.NotFoundHandler())
	u := gone.URL
	gone.Close()
	if info := actThroughHost(t, card(t, u, "light.kitchen"), "light.kitchen", "turn_off"); info == nil || info.Code != integration.CodeUpstreamUnreachable {
		t.Fatalf("unreachable: %+v", info)
	}
}

func TestActTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	c := card(t, srv.URL, "light.kitchen")
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: tokenFor(t, srv.URL), ActDeadline: 50 * time.Millisecond,
	})
	info := f.Act(context.Background(), reg, c, New(), "light.kitchen", "turn_off")
	if info == nil || info.Code != integration.CodeUpstreamTimeout {
		t.Fatalf("slow action = %+v, want upstream_timeout", info)
	}
}

func TestActFollowsNoRedirect(t *testing.T) {
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		var mu sync.Mutex
		var paths []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			paths = append(paths, r.Method+" "+r.URL.Path)
			mu.Unlock()
			if r.URL.Path == "/elsewhere" {
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Redirect(w, r, "/elsewhere", status)
		}))
		info := actThroughHost(t, card(t, srv.URL, "light.kitchen"), "light.kitchen", "turn_off")
		srv.Close()
		if info == nil || info.Code != integration.CodeUpstreamStatus || info.Status != status {
			t.Errorf("%d: Act = %+v, want upstream_status %d", status, info, status)
		}
		mu.Lock()
		if len(paths) != 1 || paths[0] != "POST /api/services/light/turn_off" {
			t.Errorf("%d: requests %v, want only the service call", status, paths)
		}
		mu.Unlock()
	}
}
