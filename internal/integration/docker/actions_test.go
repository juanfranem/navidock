package docker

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
	m, _, _ := reg.Integration("docker")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := reg.Actor("docker.containers")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
	if d, ok := a.(integration.ActionDeadliner); !ok || d.ActionDeadline() < 20*time.Second {
		t.Error("stop needs a longer action deadline")
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: []byte(`{"items":[{"id":"` + cid + `","name":"a","state":"running"},{"id":"abcdef012345","name":"b","state":"stopped"}]}`)}
	want := []integration.ActionTarget{
		{ID: cid, Actions: []string{"stop", "restart"}},
		{ID: "abcdef012345", Actions: []string{"start"}},
	}
	if got := (Docker{}).Actions(integration.Card{Type: "docker.containers"}, last); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (Docker{}).Actions(integration.Card{Type: "other"}, last); got != nil {
		t.Errorf("other card offers %+v", got)
	}
}

// writer is a proxy that records every non-GET request.
type writer struct {
	mu     sync.Mutex
	seen   []string
	header http.Header
	status int
}

func (w *writer) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.mu.Lock()
	w.seen = append(w.seen, r.Method+" "+r.URL.RequestURI()+" ["+string(body)+"]")
	w.header = r.Header.Clone()
	st := w.status
	w.mu.Unlock()
	if st == 0 {
		st = http.StatusNoContent
	}
	rw.WriteHeader(st)
}

func act(t *testing.T, w *writer, typ, target, action string) error {
	t.Helper()
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	c := card(t, srv.URL+prefix, "")
	c.Type = typ
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return Docker{}.Act(ctx, c, target, action, env())
}

func TestActRequests(t *testing.T) {
	for _, verb := range []string{"start", "stop", "restart"} {
		t.Run(verb, func(t *testing.T) {
			w := &writer{}
			if err := act(t, w, "docker.containers", cid, verb); err != nil {
				t.Fatalf("Act = %v", err)
			}
			want := []string{"POST " + prefix + "/containers/" + cid + "/" + verb + " []"}
			if !reflect.DeepEqual(w.seen, want) {
				t.Errorf("upstream saw %q, want %q", w.seen, want)
			}
			for _, h := range []string{"Authorization", "Cookie", "X-Api-Key"} {
				if w.header.Get(h) != "" {
					t.Errorf("request carries %s", h)
				}
			}
		})
	}
}

func TestActAlreadyInState(t *testing.T) {
	if err := act(t, &writer{status: http.StatusNotModified}, "docker.containers", cid, "start"); err != nil {
		t.Fatalf("304 is success, got %v", err)
	}
}

func TestActProxyWithoutPost(t *testing.T) {
	err := act(t, &writer{status: http.StatusForbidden}, "docker.containers", cid, "stop")
	if c, perm, _ := code(err); c != integration.CodeMissingPermission || perm != permPost {
		t.Fatalf("Act = %v, want missing_permission %s", err, permPost)
	}
}

func TestActUpstreamFailure(t *testing.T) {
	err := act(t, &writer{status: http.StatusInternalServerError}, "docker.containers", cid, "stop")
	if c, _, _ := code(err); c != integration.CodeUpstreamStatus {
		t.Fatalf("Act = %v", err)
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct{ name, typ, target, action string }{
		{"empty", "docker.containers", "", "stop"},
		{"name", "docker.containers", "authelia", "stop"},
		{"short id", "docker.containers", "abc", "stop"},
		{"path", "docker.containers", cid + "/../../images", "stop"},
		{"query", "docker.containers", cid + "?force=1", "stop"},
		{"too long", "docker.containers", cid + cid + cid + cid + "0", "stop"},
		{"pause", "docker.containers", cid, "pause"},
		{"delete", "docker.containers", cid, "delete"},
		{"other card", "docker.other", cid, "stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writer{}
			if err := act(t, w, tt.typ, tt.target, tt.action); err == nil {
				t.Fatal("Act succeeded")
			}
			if len(w.seen) != 0 {
				t.Errorf("upstream saw %q, want nothing", w.seen)
			}
		})
	}
}
