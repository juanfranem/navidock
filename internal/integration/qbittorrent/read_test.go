package qbittorrent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

func TestRead(t *testing.T) {
	tests := []struct {
		name     string
		transfer string // raw JSON; empty means the fixture
		wantDown float64
		wantUp   float64
		wantErr  bool
	}{
		{name: "fixture", wantDown: 5345280, wantUp: 1024},
		{name: "negative upload counts as 0", transfer: `{"dl_info_speed": 10, "up_info_speed": -5}`, wantDown: 10},
		{name: "missing upload counts as 0", transfer: `{"dl_info_speed": 10}`, wantDown: 10},
		{name: "missing download is invalid", transfer: `{"up_info_speed": 10}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			torrents, transfer := read(t, "torrents-info.json"), read(t, "transfer-info.json")
			if tt.transfer != "" {
				transfer = tt.transfer
			}
			mux := http.NewServeMux()
			mux.HandleFunc("/api/v2/torrents/info", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(torrents)) })
			mux.HandleFunc("/api/v2/transfer/info", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(transfer)) })
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			conn := &integration.Connection{Options: json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL))}
			now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
			snap, err := Read(t.Context(), conn, integration.Env{HTTP: srv.Client()}, downloads.Query{Show: "downloading", Limit: 50, Now: now})
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}
				return
			}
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
