package pihole

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// M18b AC1: Read gives the numbers the summary card shows.
func TestRead(t *testing.T) {
	tests := []struct {
		name         string
		summary      string // raw JSON; empty means the fixture
		wantQ, wantB int64
		wantShare    float64
		wantErr      bool
	}{
		{name: "fixture", wantQ: 18342, wantB: 4021, wantShare: 21.9},
		{name: "no percent is computed", summary: `{"queries":{"total":200,"blocked":50}}`, wantQ: 200, wantB: 50, wantShare: 25},
		{name: "no queries is 0 percent", summary: `{"queries":{"total":0,"blocked":0}}`},
		{name: "missing blocked", summary: `{"queries":{"total":10}}`, wantErr: true},
		{name: "negative total", summary: `{"queries":{"total":-1,"blocked":0}}`, wantErr: true},
		{name: "no queries object", summary: `{}`, wantErr: true},
		{name: "not json", summary: `<html>`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := read(t, "summary.json")
			if tt.summary != "" {
				body = tt.summary
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/stats/summary" || r.Method != http.MethodGet {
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

// M18b AC1: Read gives the numbers the summary card shows for the same body.
func TestReadMatchesSummaryCard(t *testing.T) {
	r := newRig(t)
	var data integration.CountsData
	if err := json.Unmarshal(r.value("pihole.summary", `{}`), &data); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, it := range data.Items {
		got[it.LabelKey] = it.Value
	}
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(read(t, "summary.json")))
	}))
	t.Cleanup(plain.Close)
	conn := &integration.Connection{Options: json.RawMessage(fmt.Sprintf(`{"url":%q}`, plain.URL))}
	snap, err := Read(t.Context(), conn, integration.Env{HTTP: plain.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Queries != got["queries"] || snap.Blocked != got["blocked"] {
		t.Errorf("read %+v, card %v", snap, got)
	}
}
