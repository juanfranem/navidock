package emby

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
)

// M18d AC1: Read returns the sessions of the now-playing card's value for the
// merged card.
func TestReadSessions(t *testing.T) {
	u := newUpstream(t)
	for _, opts := range []string{`{"connection":"c1"}`, `{"connection":"c1","showUsers":true}`} {
		c := cardOf(t, "emby.now-playing", u.srv.URL, opts)
		v, err := New().Fetch(context.Background(), c, nowEnv())
		if err != nil {
			t.Fatal(err)
		}
		var want []nowplaying.Session
		for _, it := range sessionsOf(t, v) {
			want = append(want, nowplaying.Session{Title: it.Title, Subtitle: it.Subtitle, Summary: it.Summary,
				URL: it.URL, Progress: it.Progress, State: it.State, ETA: it.ETA})
		}
		got, err := Read(context.Background(), c.Connection, nowEnv(), opts != `{"connection":"c1"}`)
		if err != nil {
			t.Fatal(err)
		}
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: Read =\n%+v\nwant\n%+v", opts, got, want)
		}
	}
	var ie *integration.Error
	if _, err := Read(context.Background(), nil, nowEnv(), false); !errors.As(err, &ie) || ie.Code != integration.CodeNotConfigured {
		t.Errorf("no connection: err = %v", err)
	}
}
