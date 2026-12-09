package qbittorrent

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const hashA = "0000000000000000000000000000000000000001"

func (r *rig) act(target, action string) *integration.ErrorInfo {
	r.t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		r.t.Fatal(err)
	}
	actor, ok := reg.Actor("qbittorrent.torrents")
	if !ok {
		r.t.Fatal("qbittorrent has no actor")
	}
	conn := r.conn
	card := integration.Card{Type: "qbittorrent.torrents", Options: json.RawMessage(`{}`), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	return r.fr.Act(ctx, reg, card, actor, target, action)
}

func TestActionSwitchAndPolicy(t *testing.T) {
	m := New().Manifest()
	if m.Connection == nil {
		t.Fatal("no connection")
	}
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := reg.Integration("qbittorrent")
	if !got.Connection.ActionSwitch {
		t.Error("connection has no actionSwitch")
	}
	a, ok := reg.Actor("qbittorrent.torrents")
	if !ok || a.ActionPolicy() != integration.ActOptIn {
		t.Errorf("actor %v ok=%v, want ActOptIn", a, ok)
	}
}

func TestActionsFromLastValue(t *testing.T) {
	last := &integration.Value{Data: json.RawMessage(`{"items":[
		{"id":"` + hashA + `","title":"a","state":"active"},
		{"id":"0000000000000000000000000000000000000004","title":"b","state":"paused"},
		{"id":"not a hash","title":"c","state":"active"}]}`)}
	got := QBittorrent{}.Actions(integration.Card{Type: "qbittorrent.torrents"}, last)
	want := []integration.ActionTarget{
		{ID: hashA, Actions: []string{"pause"}},
		{ID: "0000000000000000000000000000000000000004", Actions: []string{"resume"}},
		{ID: "queue", Actions: []string{"pauseAll", "resumeAll"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (QBittorrent{}).Actions(integration.Card{Type: "qbittorrent.other"}, last); got != nil {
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
		name, webapi, target, action string
		path, body                   string
	}{
		{"pause 5.x", "2.11.2", hashA, "pause", "/api/v2/torrents/stop", "hashes=" + hashA},
		{"resume 5.x", "2.11.0", hashA, "resume", "/api/v2/torrents/start", "hashes=" + hashA},
		{"pause 4.x", "2.9.3", hashA, "pause", "/api/v2/torrents/pause", "hashes=" + hashA},
		{"resume 4.x", "2.10.4", hashA, "resume", "/api/v2/torrents/resume", "hashes=" + hashA},
		{"pause all", "2.11.2", "queue", "pauseAll", "/api/v2/torrents/stop", "hashes=all"},
		{"resume all 4.x", "2.8.19", "queue", "resumeAll", "/api/v2/torrents/resume", "hashes=all"},
		{"next major", "3.0", "queue", "pauseAll", "/api/v2/torrents/stop", "hashes=all"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.webapi = tt.webapi
			if info := r.act(tt.target, tt.action); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			if len(r.f.posts) != 1 {
				t.Fatalf("posts %+v, want 1", r.f.posts)
			}
			p := r.f.posts[0]
			if p.path != tt.path || p.body != tt.body || p.contentType != "application/x-www-form-urlencoded" {
				t.Errorf("post %+v, want %s %q", p, tt.path, tt.body)
			}
		})
	}
}

func TestActRefusesWithoutRequest(t *testing.T) {
	tests := []struct {
		name, webapi, target, action string
	}{
		{"unknown action", "2.11.2", hashA, "delete"},
		{"toggle", "2.11.2", hashA, "toggle"},
		{"path in target", "2.11.2", "../app/shutdown", "pause"},
		{"several hashes", "2.11.2", hashA + "|" + hashA, "pause"},
		{"all as an id", "2.11.2", "all", "pause"},
		{"queue with an item action", "2.11.2", "queue", "pause"},
		{"item with a queue action", "2.11.2", hashA, "pauseAll"},
		{"no version", "", "queue", "pauseAll"},
		{"bad version", "<html>", "queue", "pauseAll"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.webapi = tt.webapi
			if info := r.act(tt.target, tt.action); info == nil {
				t.Fatal("Act succeeded")
			}
			if len(r.f.posts) != 0 {
				t.Errorf("posts %+v, want none", r.f.posts)
			}
		})
	}
}
