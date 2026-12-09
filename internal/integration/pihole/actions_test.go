package pihole

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func (r *rig) act(typ, target, action string) *integration.ErrorInfo {
	r.t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		r.t.Fatal(err)
	}
	actor, ok := reg.Actor(typ)
	if !ok {
		r.t.Fatalf("%s has no actor", typ)
	}
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	return r.fr.Act(ctx, reg, card, actor, target, action)
}

func TestActionSwitchAndPolicy(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("pihole")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := reg.Actor("pihole.blocked")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: json.RawMessage(`{"items":[]}`)}
	want := []integration.ActionTarget{{ID: "blocking", Actions: []string{"pause5m", "pause30m", "pauseIndef", "resumeBlocking"}}}
	tests := []struct {
		name string
		typ  string
		last *integration.Value
		want []integration.ActionTarget
	}{
		{"blocked with a value", "pihole.blocked", last, want},
		{"blocked without a value", "pihole.blocked", nil, nil},
		{"summary", "pihole.summary", last, nil},
		{"activity", "pihole.activity", last, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Pihole{}.Actions(integration.Card{Type: tt.typ}, tt.last)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestActRequests(t *testing.T) {
	tests := []struct {
		action, body string
	}{
		{"pause5m", `{"blocking":false,"timer":300}`},
		{"pause30m", `{"blocking":false,"timer":1800}`},
		{"pauseIndef", `{"blocking":false,"timer":null}`},
		{"resumeBlocking", `{"blocking":true,"timer":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			r := newRig(t)
			if info := r.act("pihole.blocked", "blocking", tt.action); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			if len(r.f.posts) != 1 {
				t.Fatalf("posts %+v, want 1", r.f.posts)
			}
			p := r.f.posts[0]
			if p.path != "/api/dns/blocking" || p.body != tt.body || p.contentType != "application/json" {
				t.Errorf("post %+v, want /api/dns/blocking %s", p, tt.body)
			}
		})
	}
}

func TestActUpstreamFailure(t *testing.T) {
	r := newRig(t)
	r.f.status = map[string]int{"dns/blocking": 500}
	if info := r.act("pihole.blocked", "blocking", "pause5m"); info == nil {
		t.Fatal("Act succeeded on a 500")
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct {
		name, typ, target, action string
	}{
		{"other target", "pihole.blocked", "other", "pause5m"},
		{"empty target", "pihole.blocked", "", "pause5m"},
		{"download action", "pihole.blocked", "blocking", "pause"},
		{"all action", "pihole.blocked", "blocking", "pauseAll"},
		{"toggle", "pihole.blocked", "blocking", "toggle"},
		{"unknown", "pihole.blocked", "blocking", "delete"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act(tt.typ, tt.target, tt.action); info == nil {
				t.Fatal("Act succeeded")
			}
			if len(r.f.posts) != 0 {
				t.Errorf("posts %+v, want none", r.f.posts)
			}
		})
	}
}
