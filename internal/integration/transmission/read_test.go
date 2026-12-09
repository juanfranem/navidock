package transmission

import (
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

func TestRead(t *testing.T) {
	tests := []struct {
		name     string
		torrents string // raw JSON; empty means the fixture
		wantDown float64
		wantUp   float64
	}{
		// The upload is the sum over every torrent, a negative value counting as 0.
		{name: "fixture", wantDown: 5242880 + 102400, wantUp: 2048 + 4096 + 512},
		{name: "missing upload counts as 0", torrents: `{"result":"success","arguments":{"torrents":[{"name":"a","rateDownload":10}]}}`, wantDown: 10},
		{name: "negative upload counts as 0", torrents: `{"result":"success","arguments":{"torrents":[{"name":"a","rateDownload":10,"rateUpload":-3},{"name":"b","rateUpload":7}]}}`, wantDown: 10, wantUp: 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.f.needAuth = false
			if tt.torrents != "" {
				r.f.torrents = tt.torrents
			}
			conn := r.conn
			env := integration.Env{HTTP: r.srv.Client()}
			snap, err := Read(t.Context(), &conn, env, downloads.Query{Show: "all", Limit: 50, Now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatal(err)
			}
			if snap.Down != tt.wantDown || snap.Up != tt.wantUp {
				t.Errorf("down/up = %v/%v, want %v/%v", snap.Down, snap.Up, tt.wantDown, tt.wantUp)
			}
			if len(snap.Items) == 0 {
				t.Error("no items")
			}
		})
	}
}
