package sabnzbd

import (
	"net/http"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

func TestRead(t *testing.T) {
	tests := []struct {
		name      string
		limit     int
		wantItems int
		wantErr   bool
	}{
		{name: "limit cuts the queue", limit: 3, wantItems: 3},
		{name: "whole queue", limit: 50, wantItems: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			conn := r.conn
			// The fake wants the key in the query: read through a client that adds it.
			env := integration.Env{HTTP: withKey(r.srv.Client())}
			snap, err := Read(t.Context(), &conn, env, downloads.Query{Show: "ignored", Limit: tt.limit, Now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatal(err)
			}
			if snap.Down != 5120*1024 || snap.Up != 0 {
				t.Errorf("down/up = %v/%v, want %v/0", snap.Down, snap.Up, 5120*1024)
			}
			if tt.wantItems >= 0 && len(snap.Items) != tt.wantItems || len(snap.Items) == 0 {
				t.Errorf("%d items, want %d", len(snap.Items), tt.wantItems)
			}
		})
	}
}

type keyAdder struct{ next http.RoundTripper }

func (k keyAdder) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	q := req.URL.Query()
	q.Set("apikey", apiKey)
	req.URL.RawQuery = q.Encode()
	return k.next.RoundTrip(req)
}

func withKey(c *http.Client) *http.Client {
	return &http.Client{Transport: keyAdder{c.Transport}}
}
