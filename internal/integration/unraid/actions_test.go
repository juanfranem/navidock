package unraid

import (
	"context"
	"encoding/json"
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

const (
	plexID   = "4f1c9e2b7a6d:9d4c3b2a1f0e9d8c7b6a5f4e3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c"
	sonarrID = "4f1c9e2b7a6d:5b0e8a3c1d2f4e6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b"
	ubuntuID = "4f1c9e2b7a6d:2d9a5e3c-4f6b-4a8c-8d1e-2f3a4b5c6d7e"
)

// statusValue is a last value with the given rows.
func lastOf(t *testing.T, rows ...integration.StatusRow) *integration.Value {
	t.Helper()
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: "tower", State: "ok"}, Items: rows})
	if err != nil {
		t.Fatal(err)
	}
	return &integration.Value{Data: data}
}

func TestActionPolicy(t *testing.T) {
	var a integration.Actor = New()
	if a.ActionPolicy() != integration.ActSignedIn {
		t.Errorf("policy = %v, want ActSignedIn (M7 Q4 = B)", a.ActionPolicy())
	}
	// Stops are answered only once done: longer than the 10 s default.
	d, ok := a.(integration.ActionDeadliner)
	if !ok || d.ActionDeadline() != 30*time.Second {
		t.Errorf("Unraid has no 30 s action deadline")
	}
}

func TestActionsByLastState(t *testing.T) {
	rows := []integration.StatusRow{
		{ID: "c-running", Name: "a", State: "running"},
		{ID: "c-stopped", Name: "b", State: "stopped"},
		{ID: "c-paused", Name: "c", State: "paused"},
		{ID: "c-error", Name: "d", State: "error"},
		{ID: "c-unknown", Name: "e", State: "unknown"},
		{Name: "no id", State: "running"},
	}
	tests := []struct {
		name, typ string
		last      *integration.Value
		want      []integration.ActionTarget
	}{
		{"containers", "unraid.docker", lastOf(t, rows...), []integration.ActionTarget{
			{ID: "c-running", Actions: []string{integration.ActionStop}},
			{ID: "c-stopped", Actions: []string{integration.ActionStart}},
		}},
		{"vms", "unraid.vms", lastOf(t, rows...), []integration.ActionTarget{
			{ID: "c-running", Actions: []string{integration.ActionStop}},
			{ID: "c-stopped", Actions: []string{integration.ActionStart}},
		}},
		{"array card", "unraid.array", lastOf(t, rows...), nil},
		{"no value yet", "unraid.docker", nil, nil},
		{"not a status value", "unraid.docker", &integration.Value{Data: json.RawMessage(`[1]`)}, nil},
		{"undecodable", "unraid.vms", &integration.Value{Data: json.RawMessage(`{`)}, nil},
		{"bad id in the value", "unraid.docker", lastOf(t, integration.StatusRow{ID: "a b", Name: "x", State: "stopped"}), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New().Actions(integration.Card{Type: tt.typ}, tt.last)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Actions = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Every action offered has a mutation, and the other way round.
func TestOffersMatchMutations(t *testing.T) {
	for typ, byState := range stateActions {
		offered := map[string]bool{}
		for _, acts := range byState {
			for _, a := range acts {
				offered[a] = true
				if _, ok := mutations[typ][a]; !ok {
					t.Errorf("%s offers %s without a mutation", typ, a)
				}
			}
		}
		for a := range mutations[typ] {
			if !offered[a] {
				t.Errorf("%s has a mutation for %s it never offers", typ, a)
			}
		}
	}
}

// mutationServer is an Unraid GraphQL endpoint for actions: it records each
// request and answers with the fixture answer names (or a status).
type mutationServer struct {
	srv *httptest.Server

	mu     sync.Mutex
	answer string
	status int
	seen   []mutationRequest
}

type mutationRequest struct {
	method, path, key, contentType string
	body                           string
}

func newMutationServer(t *testing.T, answer string) *mutationServer {
	m := &mutationServer{answer: answer, status: http.StatusOK}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.seen = append(m.seen, mutationRequest{r.Method, r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("Content-Type"), string(raw)})
		answer, status := m.answer, m.status
		m.mu.Unlock()
		if status == http.StatusTemporaryRedirect {
			http.Redirect(w, r, "/elsewhere", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if answer != "" {
			_, _ = w.Write(fixture(t, answer))
		}
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mutationServer) requests() []mutationRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mutationRequest(nil), m.seen...)
}

func TestActRequests(t *testing.T) {
	tests := []struct {
		typ, action, target, answer, query string
	}{
		{"unraid.docker", integration.ActionStart, sonarrID, "mutation-docker-start.json",
			`mutation ($id: PrefixedID!) { docker { start(id: $id) { id } } }`},
		{"unraid.docker", integration.ActionStop, plexID, "mutation-docker-stop.json",
			`mutation ($id: PrefixedID!) { docker { stop(id: $id) { id } } }`},
		{"unraid.vms", integration.ActionStart, ubuntuID, "mutation-vm-start.json",
			`mutation ($id: PrefixedID!) { vm { start(id: $id) } }`},
		{"unraid.vms", integration.ActionStop, ubuntuID, "mutation-vm-stop.json",
			`mutation ($id: PrefixedID!) { vm { stop(id: $id) } }`},
	}
	for _, tt := range tests {
		t.Run(tt.typ+" "+tt.action, func(t *testing.T) {
			m := newMutationServer(t, tt.answer)
			err := New().Act(context.Background(), cardOf(t, tt.typ, m.srv.URL+"/unraid/"), tt.target, tt.action, env())
			if err != nil {
				t.Fatalf("Act: %v", err)
			}
			body, _ := json.Marshal(map[string]any{"query": tt.query, "variables": map[string]string{"id": tt.target}})
			want := []mutationRequest{{http.MethodPost, "/unraid/graphql", testKey, "application/json", string(body)}}
			if got := m.requests(); !reflect.DeepEqual(got, want) {
				t.Errorf("requests = %+v\nwant %+v", got, want)
			}
			if strings.Contains(tt.query, tt.target) {
				t.Error("the target is in the query text")
			}
		})
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct{ typ, action, target string }{
		{"unraid.docker", integration.ActionRestart, plexID}, // no restart at all
		{"unraid.vms", integration.ActionRestart, ubuntuID},
		{"unraid.docker", integration.ActionToggle, plexID},
		{"unraid.vms", integration.ActionTurnOff, ubuntuID},
		{"unraid.array", integration.ActionStop, plexID},
		{"unraid.docker", integration.ActionStart, ""},
		{"unraid.docker", integration.ActionStart, `x") { id } } mutation { docker { stop(id: "y`},
		{"unraid.vms", integration.ActionStart, "a b"},
		{"unraid.vms", integration.ActionStart, ":" + ubuntuID},
		{"unraid.vms", integration.ActionStart, strings.Repeat("a", 256)},
	}
	for _, tt := range tests {
		m := newMutationServer(t, "mutation-vm-start.json")
		err := New().Act(context.Background(), cardOf(t, tt.typ, m.srv.URL), tt.target, tt.action, env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s %s %q: err = %v, want not_configured", tt.typ, tt.action, tt.target, err)
		}
		if n := len(m.requests()); n != 0 {
			t.Errorf("%s %s %q: %d requests sent", tt.typ, tt.action, tt.target, n)
		}
	}
}

func TestActResults(t *testing.T) {
	tests := []struct {
		name, typ, action, answer string
		status                    int
		code                      string
		httpStatus                int
	}{
		{"read-only key", "unraid.docker", integration.ActionStart, "mutation-forbidden.json", 200, integration.CodeUpstreamUnauthorized, 0},
		{"refused by the server", "unraid.docker", integration.ActionStart, "mutation-error.json", 200, integration.CodeInvalidResponse, 0},
		{"vm not stopped", "unraid.vms", integration.ActionStop, "mutation-vm-false.json", 200, integration.CodeInvalidResponse, 0},
		{"answer for another field", "unraid.vms", integration.ActionStop, "mutation-vm-start.json", 200, integration.CodeInvalidResponse, 0},
		{"docker answer without the container", "unraid.docker", integration.ActionStop, "mutation-docker-start.json", 200, integration.CodeInvalidResponse, 0},
		{"no data", "unraid.docker", integration.ActionStop, "info.json", 200, integration.CodeInvalidResponse, 0},
		{"key refused by HTTP", "unraid.vms", integration.ActionStart, "", 401, integration.CodeUpstreamUnauthorized, 401},
		{"server error", "unraid.vms", integration.ActionStart, "", 500, integration.CodeUpstreamStatus, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMutationServer(t, tt.answer)
			m.status = tt.status
			err := New().Act(context.Background(), cardOf(t, tt.typ, m.srv.URL), ubuntuID, tt.action, env())
			c, s := code(err)
			if c != tt.code || s != tt.httpStatus {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.httpStatus)
			}
		})
	}
}

// Through the host: the key is injected and a redirect is not followed.
func TestActThroughHost(t *testing.T) {
	m := newMutationServer(t, "mutation-docker-start.json")
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: keyFor(t, m.srv.URL)})
	c := cardOf(t, "unraid.docker", m.srv.URL)
	actor, ok := reg.Actor("unraid.docker")
	if !ok {
		t.Fatal("unraid has no actor")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if info := f.Act(ctx, reg, c, actor, sonarrID, integration.ActionStart); info != nil {
		t.Fatalf("Act = %+v", info)
	}
	m.mu.Lock()
	m.status = http.StatusTemporaryRedirect
	m.mu.Unlock()
	info := f.Act(ctx, reg, c, actor, sonarrID, integration.ActionStart)
	if info == nil || info.Code != integration.CodeUpstreamStatus || info.Status != http.StatusTemporaryRedirect {
		t.Errorf("redirect: info = %+v, want upstream_status 307", info)
	}
	reqs := m.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v, want 2 (the redirect not followed)", reqs)
	}
	for _, r := range reqs {
		if r.key != testKey || r.path != "/graphql" {
			t.Errorf("request = %+v", r)
		}
	}
}

// The key help keeps the read-only command and names what actions need.
func TestKeyHelpNamesActionPermissions(t *testing.T) {
	for lang, words := range map[string][]string{
		"en": {"DOCKER:UPDATE_ANY", "VMS:UPDATE_ANY", "signed-in", "login is on", "keep the key read-only"},
		"es": {"DOCKER:UPDATE_ANY", "VMS:UPDATE_ANY", "sesión iniciada", "inicio de sesión", "deja la clave de solo lectura"},
	} {
		help := New().Manifest().I18n[lang]["keyHelp"]
		for _, w := range append(words, keyCommand) {
			if !strings.Contains(help, w) {
				t.Errorf("%s keyHelp lacks %q", lang, w)
			}
		}
	}
}

// The stop confirmations say what Unraid does, in both languages.
func TestStopNotes(t *testing.T) {
	for lang, want := range map[string][2]string{
		"en": {"10 seconds", "forces it off"},
		"es": {"10 segundos", "fuerza a apagarse"},
	} {
		texts := New().Manifest().I18n[lang]
		if !strings.Contains(texts["unraid.docker.confirm.stop"], want[0]) {
			t.Errorf("%s: container stop note = %q", lang, texts["unraid.docker.confirm.stop"])
		}
		if !strings.Contains(texts["unraid.vms.confirm.stop"], want[1]) {
			t.Errorf("%s: VM stop note = %q", lang, texts["unraid.vms.confirm.stop"])
		}
	}
}
