package transmission

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const hashA = "0000000000000000000000000000000000000001"

func (r *rig) act(target, action string) *integration.ErrorInfo {
	r.t.Helper()
	actor, ok := r.reg.Actor("transmission.torrents")
	if !ok {
		r.t.Fatal("transmission has no actor")
	}
	conn := r.conn
	card := integration.Card{Type: "transmission.torrents", Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	return r.fr.Act(ctx, r.reg, card, actor, target, action)
}

// rpcCalls are the torrent-stop and torrent-start requests the fake saw.
func (r *rig) rpcCalls() []rec {
	var out []rec
	for _, q := range r.f.reqs {
		if q.rpcMethod == "torrent-stop" || q.rpcMethod == "torrent-start" {
			out = append(out, q)
		}
	}
	return out
}

func TestActionSwitchAndPolicy(t *testing.T) {
	r := newRig(t)
	m, _, _ := r.reg.Integration("transmission")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := r.reg.Actor("transmission.torrents")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: json.RawMessage(`{"items":[
		{"id":"` + hashA + `","title":"a","state":"queued"},
		{"id":"0000000000000000000000000000000000000004","title":"b","state":"paused"},
		{"id":"x/y","title":"c","state":"active"}]}`)}
	got := Transmission{}.Actions(integration.Card{Type: "transmission.torrents"}, last)
	want := []integration.ActionTarget{
		{ID: hashA, Actions: []string{"pause"}},
		{ID: "0000000000000000000000000000000000000004", Actions: []string{"resume"}},
		{ID: "queue", Actions: []string{"pauseAll", "resumeAll"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (Transmission{}).Actions(integration.Card{Type: "x.y"}, last); got != nil {
		t.Errorf("other card type: %+v", got)
	}
}

func TestFetchCarriesIDs(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"show":"all"}`)
	if res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d struct{ Items []struct{ ID, Title string } }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	for _, it := range d.Items {
		if it.Title == "ubuntu-24.04-desktop-amd64.iso" && it.ID != hashA {
			t.Errorf("ubuntu id %q, want %q", it.ID, hashA)
		}
		if it.ID == "" {
			t.Errorf("%s has no id", it.Title)
		}
	}
}

func TestActRequests(t *testing.T) {
	tests := []struct {
		name, target, action, body string
	}{
		{"pause", hashA, "pause", `{"arguments":{"ids":["` + hashA + `"]},"method":"torrent-stop"}`},
		{"resume", hashA, "resume", `{"arguments":{"ids":["` + hashA + `"]},"method":"torrent-start"}`},
		{"pause all", "queue", "pauseAll", `{"arguments":{},"method":"torrent-stop"}`},
		{"resume all", "queue", "resumeAll", `{"arguments":{},"method":"torrent-start"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act(tt.target, tt.action); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			calls := r.rpcCalls()
			// The first request of a session gets the 409 handshake and is sent again.
			if len(calls) != 2 || calls[0].session != "" || calls[1].session != token {
				t.Fatalf("calls %+v, want the handshake and one retry", calls)
			}
			for _, c := range calls {
				if c.method != http.MethodPost || c.path != "/transmission/rpc" || c.body != tt.body {
					t.Errorf("call %+v, want POST %s", c, tt.body)
				}
			}
		})
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct{ name, target, action string }{
		{"unknown action", hashA, "delete"},
		{"remove", hashA, "stop"},
		{"id number", "12", "pause"},
		{"several ids", hashA + "," + hashA, "pause"},
		{"recently-active", "recently-active", "pause"},
		{"queue with an item action", "queue", "pause"},
		{"item with a queue action", hashA, "resumeAll"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act(tt.target, tt.action); info == nil {
				t.Fatal("Act succeeded")
			}
			if len(r.f.reqs) != 0 {
				t.Errorf("requests %+v, want none", r.f.reqs)
			}
		})
	}
}

func TestActResults(t *testing.T) {
	for _, tt := range []struct{ name, answer, code string }{
		{"refused result", `{"result":"invalid or corrupt torrent file","arguments":{}}`, integration.CodeInvalidResponse},
		{"not RPC", `<html>`, integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.actionAnswer = tt.answer
			info := r.act("queue", "pauseAll")
			if info == nil || info.Code != tt.code {
				t.Errorf("info %+v, want %s", info, tt.code)
			}
		})
	}
}
