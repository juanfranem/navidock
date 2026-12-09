package jellyfin

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
)

// M18d AC1: Read returns the sessions of the now-playing card's value, without
// covers, for the merged card.
func TestReadSessions(t *testing.T) {
	u := newUpstream(t)
	for _, showUsers := range []bool{false, true} {
		opts := `{"connection":"c1","showUsers":false}`
		if showUsers {
			opts = `{"connection":"c1","showUsers":true}`
		}
		c := playingCard(t, u.srv.URL, opts)
		v, err := New().Fetch(context.Background(), c, fixedEnv())
		if err != nil {
			t.Fatal(err)
		}
		var want []nowplaying.Session
		for _, it := range progressOf(t, v) {
			want = append(want, nowplaying.Session{Title: it.Title, Subtitle: it.Subtitle, Summary: it.Summary,
				URL: it.URL, Progress: it.Progress, State: it.State, ETA: it.ETA})
		}
		got, err := Read(context.Background(), c.Connection, fixedEnv(), showUsers)
		if err != nil {
			t.Fatal(err)
		}
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("showUsers=%v: Read =\n%+v\nwant\n%+v", showUsers, got, want)
		}
	}
	var ie *integration.Error
	if _, err := Read(context.Background(), nil, fixedEnv(), false); !errors.As(err, &ie) || ie.Code != integration.CodeNotConfigured {
		t.Errorf("no connection: err = %v", err)
	}
}
