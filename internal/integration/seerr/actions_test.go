package seerr

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestActionSwitchAndPolicy(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("seerr")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := reg.Actor("seerr.recent")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
}

// Only pending requests carry an id (and so can be acted on); an id is the
// Seerr request id, never the TMDB id.
func TestRecentIDsOnPendingRequestsOnly(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/seerr"
	r := fetchThroughHost(t, card(t, "seerr.recent", raw, `{"connection":"c1","filter":"all","limit":10}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var d struct {
		Items []struct{ Title, ID string }
	}
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range d.Items {
		got[it.Title] = it.ID
	}
	want := map[string]string{
		"Paper Cities": "", "Salt and Static": "", "Harbor Lights": "32", "The Lighthouse Keepers": "31",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestActionsFromLastValue(t *testing.T) {
	both := []string{"approve", "decline"}
	tests := []struct {
		name, typ, data string
		nilLast         bool
		want            []integration.ActionTarget
	}{
		{"pending rows", "seerr.recent", `{"items":[{"id":"31","title":"A"},{"title":"B"},{"id":"7","title":"C"}]}`, false,
			[]integration.ActionTarget{{ID: "31", Actions: both}, {ID: "7", Actions: both}}},
		{"duplicate id once", "seerr.recent", `{"items":[{"id":"31","title":"A"},{"id":"31","title":"B"}]}`, false,
			[]integration.ActionTarget{{ID: "31", Actions: both}}},
		{"id that is not a number", "seerr.recent", `{"items":[{"id":"abc","title":"A"},{"id":"0","title":"B"},{"id":"007","title":"C"},{"id":"-3","title":"D"}]}`, false, nil},
		{"no items", "seerr.recent", `{"items":[]}`, false, nil},
		{"not a list", "seerr.recent", `{"x":1}`, false, nil},
		{"no value", "seerr.recent", ``, true, nil},
		{"counts card", "seerr.requests", `{"items":[{"id":"31","title":"A"}]}`, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var last *integration.Value
			if !tt.nilLast {
				last = &integration.Value{Data: json.RawMessage(tt.data)}
			}
			got := Seerr{}.Actions(integration.Card{Type: tt.typ}, last)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// writes is a Seerr that records every non-GET request.
type writes struct {
	mu   sync.Mutex
	seen []string
	key  []string
	code int
}

func (w *writes) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.mu.Lock()
	w.seen = append(w.seen, r.Method+" "+r.URL.RequestURI()+" ["+string(body)+"]")
	w.key = append(w.key, r.Header.Get(keyName))
	code := w.code
	w.mu.Unlock()
	if code == 0 {
		code = http.StatusOK
	}
	rw.WriteHeader(code)
	_, _ = rw.Write([]byte(`{"id":31,"status":2}`))
}

func act(t *testing.T, w *writes, typ, target, action string) error {
	t.Helper()
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	c := card(t, typ, srv.URL+"/seerr", `{"connection":"c1"}`)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return Seerr{}.Act(ctx, c, target, action, env())
}

func TestActRequests(t *testing.T) {
	tests := []struct{ action, want string }{
		{"approve", "POST /seerr/api/v1/request/31/approve []"},
		{"decline", "POST /seerr/api/v1/request/31/decline []"},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			w := &writes{}
			if err := act(t, w, "seerr.recent", "31", tt.action); err != nil {
				t.Fatalf("Act = %v", err)
			}
			if !reflect.DeepEqual(w.seen, []string{tt.want}) || w.key[0] != testKey {
				t.Errorf("upstream saw %q key %q, want %q with the test key", w.seen, w.key, tt.want)
			}
		})
	}
}

func TestActUpstreamFailure(t *testing.T) {
	w := &writes{code: http.StatusInternalServerError}
	err := act(t, w, "seerr.recent", "31", "approve")
	if c, _ := code(err); c == "" {
		t.Fatalf("Act = %v, want an upstream error", err)
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct {
		name, typ, target, action string
	}{
		{"empty target", "seerr.recent", "", "approve"},
		{"zero", "seerr.recent", "0", "approve"},
		{"negative", "seerr.recent", "-1", "approve"},
		{"leading zero", "seerr.recent", "031", "approve"},
		{"path", "seerr.recent", "31/../../settings", "decline"},
		{"query", "seerr.recent", "31?x=1", "decline"},
		{"text", "seerr.recent", "abc", "approve"},
		{"too long", "seerr.recent", "1234567890123456789012", "approve"},
		{"other action", "seerr.recent", "31", "delete"},
		{"download action", "seerr.recent", "31", "pause"},
		{"counts card", "seerr.requests", "31", "approve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writes{}
			if err := act(t, w, tt.typ, tt.target, tt.action); err == nil {
				t.Fatal("Act succeeded")
			}
			if len(w.seen) != 0 {
				t.Errorf("upstream saw %q, want nothing", w.seen)
			}
		})
	}
}
