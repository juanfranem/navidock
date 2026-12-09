package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// now is Tuesday 10 March 2026, 12:00 UTC (13:00 in Madrid).
var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

const token = "private-0123456789abcdefTOKEN"

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// calendarServer serves body (or fn) at /<token>/basic.ics and counts requests.
type calendarServer struct {
	*httptest.Server
	hits atomic.Int32
	addr string
}

func serve(t *testing.T, h http.HandlerFunc) *calendarServer {
	t.Helper()
	cs := &calendarServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.hits.Add(1)
		h(w, r)
	}))
	t.Cleanup(cs.Close)
	cs.addr = cs.URL + "/" + token + "/basic.ics"
	return cs
}

func serveBody(t *testing.T, ctype string, body []byte) *calendarServer {
	return serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", ctype)
		_, _ = w.Write(body)
	})
}

func conn() *integration.Connection {
	return &integration.Connection{ID: "cal1", Integration: "calendar", Options: json.RawMessage(`{}`), SecretRev: "r1"}
}

func newFetcher(t *testing.T, addr string) *integration.Fetcher {
	t.Helper()
	addrs := map[string]string{}
	if addr != "" {
		addrs["cal1"] = addr
	}
	return newFetcherFor(t, addrs)
}

// newFetcherFor saves the address of each connection id (none for an empty one).
func newFetcherFor(t *testing.T, addrs map[string]string) *integration.Fetcher {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	src := secrets{}
	for id, addr := range addrs {
		if addr != "" {
			src[id] = integration.Secret{Integration: "calendar", In: integration.SecretInAddress, Value: addr, Rev: "r1"}
		}
	}
	return integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now },
	})
}

func card(options string) integration.Card {
	return integration.Card{Type: eventsType, Options: json.RawMessage(options), Connections: map[string]integration.Connection{"calendar": *conn()}}
}

func fetch(t *testing.T, addr, options string) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := newFetcher(t, addr).Start(card(options)).Wait(ctx)
	if !ok {
		t.Fatal("no result")
	}
	return r
}

type row struct{ Title, TitleKey, Source, Time, TimeStyle string }

func rows(t *testing.T, r integration.Result) []row {
	t.Helper()
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result: %v", r)
	}
	var d struct{ Items []row }
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// madrid is the card's zone in the tests, so the result does not depend on the
// machine's.
const opts = `{"calendar":"cal1","timeZone":"Europe/Madrid"}`

func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if ps := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); len(ps) != 0 {
		t.Fatalf("problems: %v", ps)
	}
	if !m.Private || m.Connection == nil || len(m.Connection.Fields) != 0 || m.Connection.Secret == nil ||
		m.Connection.Secret.In != integration.SecretInAddress || m.Connection.URLField != "" || m.Connection.Origin != "" {
		t.Errorf("connection / private: %+v", m)
	}
	if b, _ := json.Marshal(m.Connection); !strings.Contains(string(b), `"fields":[]`) {
		t.Errorf("the catalog must say fields: [] and not null: %s", b)
	}
	if _, ok := any(New()).(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	if !reg.Manifests()[0].Connection.Testable {
		t.Error("registry does not mark the connection testable")
	}
	if len(m.Cards) != 1 {
		t.Fatalf("%d cards", len(m.Cards))
	}
	c := m.Cards[0]
	if c.Type != "calendar.events" || c.View != "list" || !c.Stat || c.TTL != 15*time.Minute || c.W != 2 || c.H != 3 {
		t.Errorf("card: %+v", c)
	}
	byKey := map[string]integration.Field{}
	for _, f := range c.Fields {
		byKey[f.Key] = f
	}
	for _, k := range []string{"calendar", "calendar2", "calendar3", "calendar4", "calendar5"} {
		if f := byKey[k]; f.Type != integration.FieldConnection || f.Integration != "calendar" || f.Required != (k == "calendar") {
			t.Errorf("field %s: %+v", k, f)
		}
	}
	if byKey["hideName"].Type != integration.FieldBoolean {
		t.Errorf("hideName: %+v", byKey["hideName"])
	}
	if len(byKey) != 9 || byKey["calendar"].Type != integration.FieldConnection || !byKey["calendar"].Required ||
		byKey["timeZone"].Type != integration.FieldText || byKey["timeZone"].Required {
		t.Errorf("fields: %+v", c.Fields)
	}
	if d, l := byKey["days"], byKey["limit"]; *d.Min != 1 || *d.Max != 30 || string(d.Default) != "7" || *l.Min != 1 || *l.Max != 30 || string(l.Default) != "8" {
		t.Errorf("days / limit: %+v %+v", d, l)
	}
}

func TestValidateOptions(t *testing.T) {
	spec := New().Manifest().Cards[0]
	tests := []struct {
		name, options string
		bad           bool
	}{
		{"defaults", `{"calendar":"c1"}`, false},
		{"a known zone", `{"calendar":"c1","timeZone":"America/New_York"}`, false},
		{"UTC", `{"calendar":"c1","timeZone":"UTC"}`, false},
		{"unknown zone", `{"calendar":"c1","timeZone":"Mars/Olympus"}`, true},
		{"not a zone name", `{"calendar":"c1","timeZone":"../etc/passwd"}`, true},
		{"days out of range", `{"calendar":"c1","days":31}`, true},
		{"limit out of range", `{"calendar":"c1","limit":0}`, true},
		{"two calendars", `{"calendar":"c1","calendar2":"c2"}`, false},
		{"five calendars", `{"calendar":"c1","calendar2":"c2","calendar3":"c3","calendar4":"c4","calendar5":"c5"}`, false},
		{"the same one twice", `{"calendar":"c1","calendar2":"c1"}`, true},
		{"the same one in the 2nd and 5th", `{"calendar":"c1","calendar2":"c2","calendar5":"c2"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.options), "options")
			if (len(ps) > 0) != tt.bad {
				t.Errorf("problems = %v, want bad=%v", ps, tt.bad)
			}
			for _, p := range ps {
				if tt.name == "the same one twice" && (p.Path != "options.calendar2" || p.Code != "duplicate") {
					t.Errorf("problem = %+v", p)
				}
				if tt.name == "unknown zone" && (p.Path != "options.timeZone" || p.Code != "invalid_format") {
					t.Errorf("problem = %+v", p)
				}
			}
		})
	}
}

func TestEventsList(t *testing.T) {
	srv := serveBody(t, "text/calendar", fixture(t, "upcoming.ics"))
	want := []row{
		{Title: "Ana's birthday", Time: "2026-03-10T00:00:00Z", TimeStyle: "day"},
		{Title: "Now meeting", Source: "Room 1", Time: "2026-03-10T11:00:00Z", TimeStyle: "dayTime"},
		{Title: "Evening call", Time: "2026-03-10T18:00:00Z", TimeStyle: "dayTime"},
		{Title: "Stand-up", Source: "Main St, 4 Second floor", Time: "2026-03-11T08:00:00Z", TimeStyle: "dayTime"},
		{Title: "Weekly sync", Time: "2026-03-12T10:00:00Z", TimeStyle: "dayTime"},
		{Title: "Untitled", TitleKey: "untitled", Time: "2026-03-13T10:00:00Z", TimeStyle: "dayTime"},
		{Title: "<b>Bold</b> <img src=x onerror=alert(1)>", Time: "2026-03-13T14:00:00Z", TimeStyle: "dayTime"},
	}
	tests := []struct {
		name, options string
		rows          []row
		stat          string
	}{
		{"7 days, default limit", opts, want, "3"},
		{"limit cuts the list, not the stat", `{"calendar":"cal1","timeZone":"Europe/Madrid","limit":2}`, want[:2], "3"},
		{"days 1 keeps the going-on and today's", `{"calendar":"cal1","timeZone":"Europe/Madrid","days":1}`, want[:4], "3"},
		{"far events with 30 days", `{"calendar":"cal1","timeZone":"Europe/Madrid","days":30,"limit":30}`,
			// the weekly sync repeats on Thursdays; the daily series ended on 20 January
			append(append([]row{}, want...),
				row{Title: "Weekly sync", Time: "2026-03-19T10:00:00Z", TimeStyle: "dayTime"},
				row{Title: "Too far ahead", Time: "2026-03-25T10:00:00Z", TimeStyle: "dayTime"},
				row{Title: "Weekly sync", Time: "2026-03-26T10:00:00Z", TimeStyle: "dayTime"},
				row{Title: "Weekly sync", Time: "2026-04-02T10:00:00Z", TimeStyle: "dayTime"},
				row{Title: "Weekly sync", Time: "2026-04-09T10:00:00Z", TimeStyle: "dayTime"}), "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fetch(t, srv.addr, tt.options)
			got := rows(t, r)
			if len(got) != len(tt.rows) {
				t.Fatalf("%d rows %+v, want %d", len(got), got, len(tt.rows))
			}
			for i := range got {
				if got[i] != tt.rows[i] {
					t.Errorf("row %d = %+v, want %+v", i, got[i], tt.rows[i])
				}
			}
			if r.Value.Stat == nil || r.Value.Stat.Value != tt.stat {
				t.Errorf("stat = %+v, want %s", r.Value.Stat, tt.stat)
			}
		})
	}
}

// The value passes the host's checker unchanged and carries nothing but the
// title, the place and the time of an event.
func TestValueShapeAndPlainText(t *testing.T) {
	srv := serveBody(t, "text/calendar", fixture(t, "upcoming.ics"))
	r := fetch(t, srv.addr, opts)
	raw := string(r.Value.Data)
	for _, banned := range []string{"SECRET-DESCRIPTION", "SECRET-ALARM", "elsewhere.example.test", "attachment", "iVBOR", `"url"`, `"summary"`, `"image"`} {
		if strings.Contains(raw, banned) {
			t.Errorf("value holds %q: %s", banned, raw)
		}
	}
	m := New().Manifest()
	checked, err := integration.CheckValueWith("list", true, *r.Value, m.I18n["en"])
	if err != nil {
		t.Fatal(err)
	}
	if string(checked.Data) != string(r.Value.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", r.Value.Data, checked.Data)
	}
}

func TestEventsInZones(t *testing.T) {
	// The same file in another card zone moves all-day events and floating times only.
	body := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;VALUE=DATE:20260311\nSUMMARY:All day\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nDTSTART:20260311T100000\nSUMMARY:Floating\nEND:VEVENT\nEND:VCALENDAR\n"
	srv := serveBody(t, "text/calendar", []byte(body))
	for _, tt := range []struct{ zone, allDay, floating string }{
		{"Europe/Madrid", "2026-03-11T00:00:00Z", "2026-03-11T09:00:00Z"},
		{"Asia/Tokyo", "2026-03-11T00:00:00Z", "2026-03-11T01:00:00Z"},
		{"America/New_York", "2026-03-11T00:00:00Z", "2026-03-11T14:00:00Z"},
	} {
		got := rows(t, fetch(t, srv.addr, `{"calendar":"cal1","timeZone":"`+tt.zone+`"}`))
		if len(got) != 2 || got[0].Time != tt.allDay || got[1].Time != tt.floating {
			t.Errorf("%s: %+v, want all-day %s and floating %s", tt.zone, got, tt.allDay, tt.floating)
		}
	}
}

func TestEmptyZoneUsesServerZone(t *testing.T) {
	old := time.Local
	t.Cleanup(func() { time.Local = old })
	time.Local = time.FixedZone("test", 2*3600)
	srv := serveBody(t, "text/calendar", []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260311T100000\nSUMMARY:Floating\nEND:VEVENT\nEND:VCALENDAR\n"))
	got := rows(t, fetch(t, srv.addr, `{"calendar":"cal1"}`))
	if len(got) != 1 || got[0].Time != "2026-03-11T08:00:00Z" {
		t.Errorf("rows = %+v", got)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		code    string
		status  int
	}{
		{"404", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }, "upstream_status", 404},
		{"500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, "upstream_status", 500},
		{"a web page", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Sign in</body></html>"))
		}, "invalid_response", 0},
		{"empty", func(http.ResponseWriter, *http.Request) {}, "invalid_response", 0},
		{"too big", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\n"))
			_, _ = w.Write([]byte(strings.Repeat("X-PAD:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", 30000)))
		}, "invalid_response", 0},
		{"nested too deep", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\nBEGIN:A\nBEGIN:B\nBEGIN:C\nBEGIN:D\n"))
		}, "invalid_response", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := serve(t, tt.handler)
			r := fetch(t, srv.addr, opts)
			if r.Error == nil || r.Error.Code != tt.code || r.Error.Status != tt.status || r.Value != nil {
				t.Fatalf("result = %v, want %s %d", r, tt.code, tt.status)
			}
			if b, _ := json.Marshal(r); strings.Contains(string(b), token) || strings.Contains(string(b), srv.URL) {
				t.Errorf("the address is in the result: %s", b)
			}
		})
	}
}

func TestMissingSecretSendsNothing(t *testing.T) {
	srv := serveBody(t, "text/calendar", fixture(t, "upcoming.ics"))
	r := fetch(t, "", opts)
	if r.Error == nil || r.Error.Code != "missing_secret" || srv.hits.Load() != 0 {
		t.Errorf("result = %v, %d requests", r, srv.hits.Load())
	}
}

// A calendar that quotes its own address (or its token) in a title is refused
// by the host's echo check, so a value can never carry it (ADR 0063).
func TestAddressInTitleIsInvalidValue(t *testing.T) {
	for _, title := range []string{"{ADDR}", "see {PATH}", "x {TOKEN} y"} {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			addr := "http://" + r.Host + r.URL.Path
			title := strings.NewReplacer("{ADDR}", addr, "{PATH}", r.URL.Path, "{TOKEN}", token).Replace(title)
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260311T100000Z\nSUMMARY:" + title + "\nEND:VEVENT\nEND:VCALENDAR\n"))
		})
		r := fetch(t, srv.addr, opts)
		if r.Error == nil || r.Error.Code != "invalid_value" || r.Value != nil {
			t.Errorf("%q: result = %v", title, r)
		}
	}
}

// Nothing named inside the file is requested: URL, ATTACH and the links in a
// description point at a server that must stay untouched, and Fetch works with
// a client-less Env, so it has no other way to reach the network.
func TestNothingInTheFileIsFetched(t *testing.T) {
	elsewhere := serve(t, func(http.ResponseWriter, *http.Request) {})
	body := strings.ReplaceAll(string(fixture(t, "upcoming.ics")), "https://elsewhere.example.test", elsewhere.URL)
	srv := serveBody(t, "text/calendar", []byte(body))
	if r := fetch(t, srv.addr, opts); r.Error != nil {
		t.Fatal(r)
	}
	if n := elsewhere.hits.Load(); n != 0 {
		t.Errorf("%d requests to a URL named in the file", n)
	}
	if n := srv.hits.Load(); n != 1 {
		t.Errorf("%d requests to the calendar, want 1", n)
	}

	var asked []string
	env := integration.Env{
		Now: func() time.Time { return now },
		ReadAddress: func(_ context.Context, id string, req integration.AddressRequest) ([]byte, error) {
			asked = append(asked, id+" "+req.Accept)
			return []byte(body), nil
		},
	}
	v, err := New().Fetch(context.Background(), card(opts), env)
	if err != nil || v.Data == nil {
		t.Fatalf("Fetch with only ReadAddress: %v", err)
	}
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "cal1 text/calendar") {
		t.Errorf("ReadAddress calls: %q", asked)
	}
}

func TestFetchWithoutConnectionOrReader(t *testing.T) {
	c := card(opts)
	c.Connections = nil
	_, err := New().Fetch(context.Background(), c, integration.Env{})
	var e *integration.Error
	if !asError(err, &e) || e.Code != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
	_, err = New().Fetch(context.Background(), card(opts), integration.Env{})
	if !asError(err, &e) || e.Code != integration.CodeNotConfigured {
		t.Errorf("no reader: err = %v", err)
	}
}

func asError(err error, target **integration.Error) bool { return errors.As(err, target) }

func TestTestConnection(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    *integration.ErrorInfo
	}{
		{"a calendar", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(fixture(t, "upcoming.ics")) }, nil},
		{"a calendar with a BOM and CRLF", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("\xef\xbb\xbfBEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"))
		}, nil},
		{"a web page", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>login</html>")) }, &integration.ErrorInfo{Code: "invalid_response"}},
		{"404", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }, &integration.ErrorInfo{Code: "upstream_status", Status: 404}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := serve(t, tt.handler)
			f := newFetcher(t, srv.addr)
			m := New().Manifest()
			sec := integration.Secret{Integration: "calendar", In: integration.SecretInAddress, Value: srv.addr}
			info := f.TestConnection(context.Background(), New(), *conn(), m.Connection.Secret, &sec)
			switch {
			case tt.want == nil && info != nil:
				t.Errorf("failed: %+v", info)
			case tt.want != nil && (info == nil || info.Code != tt.want.Code || info.Status != tt.want.Status):
				t.Errorf("info = %+v, want %+v", info, tt.want)
			}
		})
	}
}
