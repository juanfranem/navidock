package sabnzbd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const nzoA = "SABnzbd_nzo_aaaa1"

func (r *rig) act(target, action string) *integration.ErrorInfo {
	r.t.Helper()
	actor, ok := r.reg.Actor("sabnzbd.queue")
	if !ok {
		r.t.Fatal("sabnzbd has no actor")
	}
	conn := r.conn
	card := integration.Card{Type: "sabnzbd.queue", Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	return r.fr.Act(ctx, r.reg, card, actor, target, action)
}

func TestActionSwitchAndPolicy(t *testing.T) {
	r := newRig(t)
	m, _, _ := r.reg.Integration("sabnzbd")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := r.reg.Actor("sabnzbd.queue")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: json.RawMessage(`{"items":[
		{"id":"` + nzoA + `","title":"a","state":"active"},
		{"id":"SABnzbd_nzo_aaaa6","title":"b","state":"paused"},
		{"id":"SABnzbd_nzo_a/../b","title":"c","state":"active"},
		{"id":"other","title":"d","state":"active"}]}`)}
	got := SABnzbd{}.Actions(integration.Card{Type: "sabnzbd.queue"}, last)
	want := []integration.ActionTarget{
		{ID: nzoA, Actions: []string{"pause"}},
		{ID: "SABnzbd_nzo_aaaa6", Actions: []string{"resume"}},
		{ID: "queue", Actions: []string{"pauseAll", "resumeAll"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestFetchCarriesIDs(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{}`)
	if res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d struct{ Items []struct{ ID, Title string } }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Items) == 0 || d.Items[0].ID != nzoA {
		t.Errorf("items %+v, want the first to carry %s", d.Items, nzoA)
	}
	// While the whole queue is paused, no row can be paused or resumed alone.
	r.f.body = strings.Replace(r.f.body, `"paused": false`, `"paused": true`, 1)
	res = r.fetch(`{}`)
	d.Items = nil
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	for _, it := range d.Items {
		if it.ID != "" {
			t.Errorf("paused queue: %s has id %q", it.Title, it.ID)
		}
	}
}

func TestActRequests(t *testing.T) {
	tests := []struct {
		name, target, action string
		want                 url.Values
	}{
		{"pause", nzoA, "pause", url.Values{"mode": {"queue"}, "name": {"pause"}, "value": {nzoA}, "output": {"json"}}},
		{"resume", nzoA, "resume", url.Values{"mode": {"queue"}, "name": {"resume"}, "value": {nzoA}, "output": {"json"}}},
		{"pause all", "queue", "pauseAll", url.Values{"mode": {"pause"}, "output": {"json"}}},
		{"resume all", "queue", "resumeAll", url.Values{"mode": {"resume"}, "output": {"json"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act(tt.target, tt.action); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			if len(r.f.reqs) != 1 {
				t.Fatalf("requests %d, want 1", len(r.f.reqs))
			}
			q := r.f.reqs[0]
			got := q.URL.Query()
			if q.Method != http.MethodGet || q.URL.Path != "/sab/api" {
				t.Errorf("%s %s", q.Method, q.URL.Path)
			}
			if got.Get("apikey") != apiKey {
				t.Errorf("apikey %q", got.Get("apikey"))
			}
			got.Del("apikey")
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("query %v, want %v", got, tt.want)
			}
		})
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct{ name, target, action string }{
		{"unknown action", nzoA, "delete"},
		{"stop", nzoA, "stop"},
		{"injection", "SABnzbd_nzo_a&mode=delete", "pause"},
		{"bad prefix", "x", "pause"},
		{"queue with an item action", "queue", "resume"},
		{"item with a queue action", nzoA, "pauseAll"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act(tt.target, tt.action); info == nil {
				t.Fatal("Act succeeded")
			}
			if len(r.f.reqs) != 0 {
				t.Errorf("requests %d, want none", len(r.f.reqs))
			}
		})
	}
}

func TestActResults(t *testing.T) {
	for _, tt := range []struct{ name, answer, code string }{
		{"status false", `{"status": false, "error": "no"}`, integration.CodeInvalidResponse},
		{"not JSON", `<html>`, integration.CodeInvalidResponse},
		{"no status", `{}`, integration.CodeInvalidResponse},
		{"wrong key", `{"status": false, "error": "API Key Incorrect"}`, integration.CodeUpstreamUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.actionBody = tt.answer
			info := r.act("queue", "pauseAll")
			if info == nil || info.Code != tt.code {
				t.Errorf("info %+v, want %s", info, tt.code)
			}
		})
	}
}
