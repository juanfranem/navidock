package downloads

import (
	"encoding/json"
	"reflect"
	"regexp"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestTargets(t *testing.T) {
	pat := regexp.MustCompile(`^[0-9a-f]{4}$`)
	val := func(s string) *integration.Value { return &integration.Value{Data: json.RawMessage(s)} }
	pa, re := []string{integration.ActionPause}, []string{integration.ActionResume}
	all := []string{integration.ActionPauseAll, integration.ActionResumeAll}

	tests := []struct {
		name string
		last *integration.Value
		want []integration.ActionTarget
	}{
		{"no value", nil, nil},
		{"not JSON", val(`nope`), nil},
		{"empty list still has the queue", val(`{"items":[]}`), []integration.ActionTarget{{ID: "queue", Actions: all}}},
		{"states", val(`{"items":[
			{"id":"aaaa","state":"active"},{"id":"bbbb","state":"queued"},{"id":"cccc","state":"paused"},
			{"id":"dddd","state":"done"},{"id":"eeee","state":"error"},{"title":"no id","state":"active"}]}`),
			[]integration.ActionTarget{
				{ID: "aaaa", Actions: pa}, {ID: "bbbb", Actions: pa}, {ID: "cccc", Actions: re},
				{ID: "queue", Actions: all},
			}},
		{"bad ids dropped", val(`{"items":[{"id":"../x","state":"active"},{"id":"AAAA","state":"active"},{"id":"queue","state":"active"}]}`),
			[]integration.ActionTarget{{ID: "queue", Actions: all}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Targets(tt.last, pat); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
