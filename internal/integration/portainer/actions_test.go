package portainer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const cid = "0123456789abcdef"

func TestActionSwitchAndPolicy(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("portainer")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := reg.Actor("portainer.containers")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
	if got := a.Actions(integration.Card{Type: "portainer.environments"}, &integration.Value{Data: []byte(`{"items":[{"id":"` + cid + `","state":"running"}]}`)}); got != nil {
		t.Errorf("environments card offers %+v", got)
	}
	if d, ok := a.(integration.ActionDeadliner); !ok || d.ActionDeadline() < 20*time.Second {
		t.Error("stop needs a longer action deadline")
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: []byte(`{"items":[{"id":"` + cid + `","name":"a","state":"running"},{"id":"abcdef012345","name":"b","state":"stopped"},{"id":"abcdef012346","name":"c","state":"paused"}]}`)}
	want := []integration.ActionTarget{
		{ID: cid, Actions: []string{"stop", "restart"}},
		{ID: "abcdef012345", Actions: []string{"start"}},
	}
	if got := (Portainer{}).Actions(integration.Card{Type: "portainer.containers"}, last); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

type writer struct {
	mu     sync.Mutex
	seen   []string
	key    []string
	status int
}

func (w *writer) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.mu.Lock()
	w.seen = append(w.seen, r.Method+" "+r.URL.RequestURI()+" ["+string(body)+"]")
	w.key = append(w.key, r.Header.Get("X-API-Key"))
	st := w.status
	w.mu.Unlock()
	if st == 0 {
		st = http.StatusNoContent
	}
	rw.WriteHeader(st)
}

func act(t *testing.T, w *writer, typ, opts, target, action string) error {
	t.Helper()
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	c := card(t, typ, srv.URL+"/portainer", opts)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return Portainer{}.Act(ctx, c, target, action, env())
}

func TestActRequests(t *testing.T) {
	for _, verb := range []string{"start", "stop", "restart"} {
		t.Run(verb, func(t *testing.T) {
			w := &writer{}
			if err := act(t, w, "portainer.containers", "", cid, verb); err != nil {
				t.Fatalf("Act = %v", err)
			}
			want := []string{"POST /portainer/api/endpoints/2/docker/containers/" + cid + "/" + verb + " []"}
			if !reflect.DeepEqual(w.seen, want) || w.key[0] != testKey {
				t.Errorf("upstream saw %q key %q, want %q with the key", w.seen, w.key, want)
			}
		})
	}
}

func TestActUsesTheCardEnvironment(t *testing.T) {
	w := &writer{}
	if err := act(t, w, "portainer.containers", `{"connection":"c1","environment":17}`, cid, "stop"); err != nil {
		t.Fatal(err)
	}
	if want := "POST /portainer/api/endpoints/17/docker/containers/" + cid + "/stop []"; len(w.seen) != 1 || w.seen[0] != want {
		t.Errorf("upstream saw %q, want %q", w.seen, want)
	}
}

func TestActAlreadyInStateAndFailures(t *testing.T) {
	if err := act(t, &writer{status: http.StatusNotModified}, "portainer.containers", "", cid, "start"); err != nil {
		t.Fatalf("304 is success, got %v", err)
	}
	for status, want := range map[int]string{500: integration.CodeUpstreamStatus, 403: integration.CodeUpstreamUnauthorized, 404: integration.CodeUpstreamStatus} {
		err := act(t, &writer{status: status}, "portainer.containers", "", cid, "stop")
		if c, _ := code(err); c != want {
			t.Errorf("status %d: Act = %v, want %s", status, err, want)
		}
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct{ name, typ, opts, target, action string }{
		{"empty", "portainer.containers", "", "", "stop"},
		{"name", "portainer.containers", "", "authelia", "stop"},
		{"path", "portainer.containers", "", cid + "/../../x", "stop"},
		{"query", "portainer.containers", "", cid + "?force=1", "stop"},
		{"pause", "portainer.containers", "", cid, "pause"},
		{"delete", "portainer.containers", "", cid, "delete"},
		{"environments card", "portainer.environments", "", cid, "stop"},
		{"no environment", "portainer.containers", `{"connection":"c1"}`, cid, "stop"},
		{"environment zero", "portainer.containers", `{"connection":"c1","environment":0}`, cid, "stop"},
		{"environment too big", "portainer.containers", `{"connection":"c1","environment":99999999999}`, cid, "stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writer{}
			if err := act(t, w, tt.typ, tt.opts, tt.target, tt.action); err == nil {
				t.Fatal("Act succeeded")
			}
			if len(w.seen) != 0 {
				t.Errorf("upstream saw %q, want nothing", w.seen)
			}
		})
	}
}
