package adguard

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
	actor, ok := r.reg.Actor(typ)
	if !ok {
		r.t.Fatalf("%s has no actor", typ)
	}
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	return r.fr.Act(ctx, r.reg, card, actor, target, action)
}

func TestActionSwitchAndPolicy(t *testing.T) {
	r := newRig(t)
	m, _, _ := r.reg.Integration("adguard")
	if !m.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := r.reg.Actor("adguard.blocked")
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
		{"blocked with a value", "adguard.blocked", last, want},
		{"blocked without a value", "adguard.blocked", nil, nil},
		{"summary", "adguard.summary", last, nil},
		{"activity", "adguard.activity", last, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AdGuard{}.Actions(integration.Card{Type: tt.typ}, tt.last)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestActRequests(t *testing.T) {
	tests := []struct {
		prefix, action, body string
	}{
		{"", "pause5m", `{"enabled":false,"duration":300000}`},
		{"", "pause30m", `{"enabled":false,"duration":1800000}`},
		{"", "pauseIndef", `{"enabled":false}`},
		{"", "resumeBlocking", `{"enabled":true}`},
		{"/adguard", "pause5m", `{"enabled":false,"duration":300000}`},
	}
	for _, tt := range tests {
		t.Run(tt.prefix+tt.action, func(t *testing.T) {
			r := newRigAt(t, tt.prefix)
			if info := r.act("adguard.blocked", "blocking", tt.action); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			if len(r.f.posts) != 1 {
				t.Fatalf("posts %+v, want 1", r.f.posts)
			}
			p := r.f.posts[0]
			if p.path != tt.prefix+"/control/protection" || p.body != tt.body || p.contentType != "application/json" || p.auth != wantBasic {
				t.Errorf("post %+v, want %s/control/protection %s with the host's Basic", p, tt.prefix, tt.body)
			}
		})
	}
}

func TestActUpstreamFailure(t *testing.T) {
	r := newRig(t)
	r.f.status = 500
	if info := r.act("adguard.blocked", "blocking", "pause5m"); info == nil {
		t.Fatal("Act succeeded on a 500")
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct {
		name, target, action string
	}{
		{"other target", "other", "pause5m"},
		{"empty target", "", "pause5m"},
		{"download action", "blocking", "pause"},
		{"all action", "blocking", "pauseAll"},
		{"toggle", "blocking", "toggle"},
		{"unknown", "blocking", "delete"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if info := r.act("adguard.blocked", tt.target, tt.action); info == nil {
				t.Fatal("Act succeeded")
			}
			if len(r.f.posts) != 0 {
				t.Errorf("posts %+v, want none", r.f.posts)
			}
		})
	}
}
