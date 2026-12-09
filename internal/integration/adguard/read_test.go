package adguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// M18b AC1: Read gives the numbers the summary card shows for the same body.
func TestRead(t *testing.T) {
	fixture, err := os.ReadFile("testdata/stats-hours.json")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		stats        string // raw JSON; empty means the fixture
		wantQ, wantB int64
		wantShare    float64
		wantErr      bool
	}{
		{name: "fixture", wantQ: 12345, wantB: 2469, wantShare: 20},
		{name: "no queries is 0 percent", stats: `{"num_dns_queries":0,"num_blocked_filtering":0}`},
		{name: "missing blocked", stats: `{"num_dns_queries":10}`, wantErr: true},
		{name: "missing queries", stats: `{"num_blocked_filtering":10}`, wantErr: true},
		{name: "negative blocked", stats: `{"num_dns_queries":10,"num_blocked_filtering":-1}`, wantErr: true},
		{name: "not json", stats: `<html>`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := string(fixture)
			if tt.stats != "" {
				body = tt.stats
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/control/stats" || r.Method != http.MethodGet {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)
			conn := &integration.Connection{Options: json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL))}
			snap, err := Read(t.Context(), conn, integration.Env{HTTP: srv.Client()})
			if tt.wantErr {
				var e *integration.Error
				if !errors.As(err, &e) || e.Code != integration.CodeInvalidResponse {
					t.Errorf("error %v, want invalid_response", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if snap.Queries != tt.wantQ || snap.Blocked != tt.wantB || snap.Share != tt.wantShare {
				t.Errorf("snapshot %+v, want %d/%d/%v", snap, tt.wantQ, tt.wantB, tt.wantShare)
			}
		})
	}
}
