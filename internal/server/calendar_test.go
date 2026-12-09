package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/calendar"
	"github.com/juanfranem/navidock/internal/secrets"
)

// Tests of the calendar integration through the HTTP API (M11e2): its events
// are for signed-in users only (ADR 0061 Q3 = B) and its address never leaves
// the host.

const calendarToken = "private-CALENDARTOKEN9876543210"

// newCalendarServer serves a NaviDock with a calendar connection cal1 (its
// address saved, pointing at a fake calendar server that counts requests) and
// a card c1, behind gate.
func newCalendarServer(t *testing.T, gate Gate) (h http.Handler, hits *atomic.Int32, address string) {
	t.Helper()
	hits = &atomic.Int32{}
	start := time.Now().UTC().Add(2 * time.Hour).Format("20060102T150405Z")
	cal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprintf(w, "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:e1\nDTSTART:%s\nSUMMARY:Dentist\nLOCATION:Main St\nEND:VEVENT\nEND:VCALENDAR\n", start)
	}))
	t.Cleanup(cal.Close)
	address = cal.URL + "/cal/" + calendarToken + "/basic.ics"

	reg, err := integration.NewRegistry(calendar.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	dir := t.TempDir()
	store, err := config.Load(dir, config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"cal1","integration":"calendar","name":"Family","options":{}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"calendar.events","w":2,"h":3,"options":{"calendar":"cal1"}}]}]}]}`, config.CurrentVersion)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec, err := secrets.Open(dir + "/" + secrets.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.SetFrom("cal1", "calendar", "", cal.URL, false, secrets.Placement{In: integration.SecretInAddress}, address); err != nil {
		t.Fatal(err)
	}
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Secrets: sec, Gate: gate}), hits, address
}

func cardResult(t *testing.T, h http.Handler) integration.Result {
	t.Helper()
	res := do(t, h, http.MethodGet, "/api/values?cards=c1")
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got["c1"]
}

// AC13: a guest gets sign_in_required and the calendar server sees no request;
// a signed-in user, and everyone while login is off, get the events.
func TestCalendarEventsAreForSignedInUsersOnly(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		h, hits, _ := newCalendarServer(t, &fakeGate{deny: map[Access]bool{AccessWrite: true}})
		r := cardResult(t, h)
		if r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("guest got %+v, want sign_in_required", r)
		}
		if n := hits.Load(); n != 0 {
			t.Errorf("the calendar server saw %d requests for a guest", n)
		}
	})
	for name, gate := range map[string]Gate{"signed in": &fakeGate{}, "login off": nil} {
		t.Run(name, func(t *testing.T) {
			h, hits, _ := newCalendarServer(t, gate)
			r := cardResult(t, h)
			if r.Error != nil || r.Value == nil || !strings.Contains(string(r.Value.Data), "Dentist") || !strings.Contains(string(r.Value.Data), "Main St") {
				t.Fatalf("got %+v, want the event", r)
			}
			if n := hits.Load(); n != 1 {
				t.Errorf("%d requests, want 1", n)
			}
		})
	}
}

// The saved address, its host and its token are in no answer of the API.
func TestCalendarAddressNeverReachesTheBrowser(t *testing.T) {
	h, _, address := newCalendarServer(t, nil)
	_ = cardResult(t, h)
	host := strings.TrimPrefix(strings.SplitN(address, "/cal/", 2)[0], "http://")
	for _, path := range []string{"/api/values?cards=c1", "/api/config", "/api/integrations", "/api/connections/cal1/secret"} {
		res := do(t, h, http.MethodGet, path)
		body := res.Body.String()
		for _, leak := range []string{address, calendarToken, host} {
			if strings.Contains(body, leak) {
				t.Errorf("%s leaks %q", path, leak)
			}
		}
	}
}
