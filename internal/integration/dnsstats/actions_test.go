package dnsstats

import (
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestBlockingTargets(t *testing.T) {
	last := &integration.Value{}
	want := []integration.ActionTarget{{ID: "blocking", Actions: []string{"pause5m", "pause30m", "pauseIndef", "resumeBlocking"}}}
	if got := BlockingTargets(last); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := BlockingTargets(nil); got != nil {
		t.Errorf("without a value: %+v", got)
	}
}

func TestBlockingChange(t *testing.T) {
	tests := []struct {
		target, action string
		want           Change
		ok             bool
	}{
		{"blocking", "pause5m", Change{Enabled: false, For: 5 * time.Minute}, true},
		{"blocking", "pause30m", Change{Enabled: false, For: 30 * time.Minute}, true},
		{"blocking", "pauseIndef", Change{Enabled: false}, true},
		{"blocking", "resumeBlocking", Change{Enabled: true}, true},
		{"blocking", "pause", Change{}, false},
		{"blocking", "resume", Change{}, false},
		{"blocking", "delete", Change{}, false},
		{"queue", "pause5m", Change{}, false},
		{"", "pause5m", Change{}, false},
	}
	for _, tt := range tests {
		got, ok := BlockingChange(tt.target, tt.action)
		if ok != tt.ok || got != tt.want {
			t.Errorf("BlockingChange(%q, %q) = %+v, %v; want %+v, %v", tt.target, tt.action, got, ok, tt.want, tt.ok)
		}
	}
}
