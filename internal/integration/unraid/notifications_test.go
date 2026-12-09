package unraid

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	wantNotificationsQuery = `query { notifications { overview { unread { info warning alert total } } list(filter: { type: UNREAD, offset: 0, limit: 20 }) { id title subject description importance timestamp } } }`
	wantWarningsQuery      = `query { notifications { overview { unread { warning alert } } warningsAndAlerts { id title subject description importance timestamp } } }`
)

func notifCard(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := cardOf(t, "unraid.notifications", rawURL)
	c.Options = json.RawMessage(options)
	return c
}

func listOf(t *testing.T, v integration.Value) []map[string]string {
	t.Helper()
	var d struct {
		Items []map[string]string `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestNotificationsRequestAndMapping(t *testing.T) {
	tests := []struct {
		name, options, wantQuery, wantStat string
	}{
		{"all, by default", `{"connection":"c1"}`, wantNotificationsQuery, "5"},
		{"all, explicit", `{"connection":"c1","show":"all","limit":10}`, wantNotificationsQuery, "5"},
		{"warnings", `{"connection":"c1","show":"warnings","limit":10}`, wantWarningsQuery, "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, tt.options), env())
			if err != nil {
				t.Fatal(err)
			}
			reqs := u.requests()
			if len(reqs) != 1 || reqs[0].query != tt.wantQuery || reqs[0].key != testKey || reqs[0].method != "POST" {
				t.Fatalf("requests = %+v", reqs)
			}
			if v.Stat == nil || v.Stat.Value != tt.wantStat || v.Stat.Unit != "" || v.Stat.Label != "" {
				t.Errorf("stat = %+v, want %s", v.Stat, tt.wantStat)
			}
			if _, err := integration.CheckValueWith("list", true, v, nil); err != nil {
				t.Errorf("host check: %v", err)
			}
		})
	}
}

func TestNotificationsMappingAndOrder(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	// Newest first, the undated one last. The subject is the title and the
	// original title the source; with no subject the title stands alone.
	want := []map[string]string{
		{"title": "Disk 3 in error state", "source": "Disk 3 error", "summary": "Disk 3 (sdc) reports read errors", "time": "2026-12-09T09:30:00Z", "level": "error"},
		{"title": "Flash drive usage high", "source": "Flash drive", "summary": "Flash is 87% full", "time": "2026-12-08T20:00:00Z", "level": "warning"},
		{"title": "Docker update", "summary": "Container plex has an update", "time": "2026-12-08T10:15:00Z", "level": "warning"},
		{"title": "Array started", "source": "Unraid Status", "summary": "Array has started with all disks present", "time": "2026-12-07T08:00:00Z", "level": "info"},
		{"title": "Parity check finished", "source": "Parity check", "summary": "Duration 9 hours, 0 errors", "level": "info"},
	}
	got := listOf(t, v)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("items =\n%v\nwant\n%v", got, want)
	}
}

func TestNotificationsLimitCutsAfterSorting(t *testing.T) {
	for limit, want := range map[int]string{1: "Disk 3 in error state", 2: "Disk 3 in error state,Flash drive usage high", 20: ""} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			u := newUpstream(t)
			v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, fmt.Sprintf(`{"connection":"c1","limit":%d}`, limit)), env())
			if err != nil {
				t.Fatal(err)
			}
			var titles []string
			for _, it := range listOf(t, v) {
				titles = append(titles, it["title"])
			}
			if limit == 20 {
				if len(titles) != 5 {
					t.Errorf("titles = %v", titles)
				}
			} else if strings.Join(titles, ",") != want {
				t.Errorf("titles = %v, want %s", titles, want)
			}
			// The stat is the upstream count, not the shown items.
			if v.Stat == nil || v.Stat.Value != "5" {
				t.Errorf("stat = %+v", v.Stat)
			}
			// The constant query asks for 20 whatever the limit is.
			if q := u.requests()[0].query; q != wantNotificationsQuery {
				t.Errorf("query = %q", q)
			}
		})
	}
}

func TestNotificationsFieldsAndSort(t *testing.T) {
	tests := []struct {
		name, list string
		want       []map[string]string
	}{
		{"unparsable timestamp is dropped", `[{"title":"t","subject":"s","importance":"INFO","timestamp":"yesterday"}]`,
			[]map[string]string{{"title": "s", "source": "t", "level": "info"}}},
		{"offset is normalised to UTC", `[{"title":"t","importance":"INFO","timestamp":"2026-12-08T12:15:00.5+02:00"}]`,
			[]map[string]string{{"title": "t", "time": "2026-12-08T10:15:00Z", "level": "info"}}},
		{"unknown importance has no level", `[{"title":"t","importance":"DEBUG"}]`,
			[]map[string]string{{"title": "t"}}},
		{"title only, subject equal to title: no source", `[{"title":"same","subject":"same","importance":"ALERT"}]`,
			[]map[string]string{{"title": "same", "level": "error"}}},
		{"blank subject falls back to the title", `[{"title":"t","subject":"  ","importance":"WARNING"}]`,
			[]map[string]string{{"title": "t", "level": "warning"}}},
		{"nothing to show is skipped", `[{"title":"","subject":"","description":"d","importance":"INFO"},{"title":"ok"}]`,
			[]map[string]string{{"title": "ok"}}},
		{"equal times keep the upstream order", `[{"title":"a","timestamp":"2026-12-08T10:00:00Z"},{"title":"b","timestamp":"2026-12-08T10:00:00Z"},{"title":"c"},{"title":"d"}]`,
			[]map[string]string{{"title": "a", "time": "2026-12-08T10:00:00Z"}, {"title": "b", "time": "2026-12-08T10:00:00Z"}, {"title": "c"}, {"title": "d"}}},
		{"empty", `[]`, []map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			body := `{"data":{"notifications":{"overview":{"unread":{"total":0}},"list":` + tt.list + `}}}`
			u.set(func(u *upstream) { u.body = []byte(body) })
			v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, `{"connection":"c1"}`), env())
			if err != nil {
				t.Fatal(err)
			}
			if got := listOf(t, v); fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}
			if !strings.Contains(string(v.Data), `"items":[`) {
				t.Errorf("data = %s", v.Data)
			}
		})
	}
}

// Upstream text is cleaned and capped before it leaves the integration, and
// stays text: markup is kept as the characters it is.
func TestNotificationsTextIsCleanedAndCapped(t *testing.T) {
	u := newUpstream(t)
	n := map[string]string{
		"title":       "T\u0007itle " + strings.Repeat("t", 400),
		"subject":     "<img src=x onerror=alert(1)> " + string(rune(0x202e)) + "subject\x00 " + strings.Repeat("s", 400),
		"description": "line1\nline2\u0085" + string(rune(0x202d)) + " " + strings.Repeat("d", 700),
		"importance":  "INFO",
	}
	raw, _ := json.Marshal(map[string]any{"data": map[string]any{"notifications": map[string]any{
		"overview": map[string]any{"unread": map[string]int{"total": 1}},
		"list":     []map[string]string{n},
	}}})
	u.set(func(u *upstream) { u.body = raw })
	v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	it := listOf(t, v)[0]
	if !strings.HasPrefix(it["title"], "<img src=x onerror=alert(1)> subject") || len([]rune(it["title"])) != 300 {
		t.Errorf("title = %q (%d)", it["title"], len([]rune(it["title"])))
	}
	if !strings.HasPrefix(it["source"], "Title ttt") || len([]rune(it["source"])) != 100 {
		t.Errorf("source = %q (%d)", it["source"], len([]rune(it["source"])))
	}
	if !strings.HasPrefix(it["summary"], "line1\nline2 ddd") || len([]rune(it["summary"])) != 500 {
		t.Errorf("summary = %q (%d)", it["summary"], len([]rune(it["summary"])))
	}
	for _, s := range it {
		for _, r := range s {
			if r != '\n' && (r < 0x20 || r == 0x7f || r == 0x85 || r == 0x202e || r == 0x202d) {
				t.Errorf("%q has the character %U", s, r)
			}
		}
	}
}

func TestNotificationsStat(t *testing.T) {
	tests := []struct {
		name, options, body string
		stat                string
	}{
		{"all uses total", `{"connection":"c1"}`, `{"data":{"notifications":{"overview":{"unread":{"info":1,"warning":2,"alert":3,"total":6}},"list":[]}}}`, "6"},
		{"warnings add warning and alert", `{"connection":"c1","show":"warnings"}`, `{"data":{"notifications":{"overview":{"unread":{"warning":2,"alert":3}},"warningsAndAlerts":[]}}}`, "5"},
		{"zero is shown", `{"connection":"c1"}`, `{"data":{"notifications":{"overview":{"unread":{"total":0}},"list":[]}}}`, "0"},
		{"no overview: no stat", `{"connection":"c1"}`, `{"data":{"notifications":{"overview":null,"list":[]}}}`, ""},
		{"warnings: only one count: no stat", `{"connection":"c1","show":"warnings"}`, `{"data":{"notifications":{"overview":{"unread":{"warning":2}},"warningsAndAlerts":[]}}}`, ""},
		{"negative count: no stat", `{"connection":"c1"}`, `{"data":{"notifications":{"overview":{"unread":{"total":-1}},"list":[]}}}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = []byte(tt.body) })
			v, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, tt.options), env())
			if err != nil {
				t.Fatal(err)
			}
			if tt.stat == "" && v.Stat != nil || tt.stat != "" && (v.Stat == nil || v.Stat.Value != tt.stat) {
				t.Errorf("stat = %+v, want %q", v.Stat, tt.stat)
			}
		})
	}
}

// The options choose between two constant documents; nothing else about them
// can reach the request.
func TestNotificationsBadOptions(t *testing.T) {
	for _, o := range []string{
		`{"connection":"c1","show":"everything"}`,
		`{"connection":"c1","show":"all) { id } } mutation { x"}`,
		`{"connection":"c1","limit":0}`,
		`{"connection":"c1","limit":21}`,
		`{"connection":"c1","limit":-1}`,
		`{"connection":"c1","limit":"5"}`,
		`not json`,
	} {
		t.Run(o, func(t *testing.T) {
			u := newUpstream(t)
			_, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, o), env())
			if c, _ := code(err); c != integration.CodeNotConfigured {
				t.Errorf("err = %v, want not_configured", err)
			}
			if n := len(u.requests()); n != 0 {
				t.Errorf("%d requests were made", n)
			}
		})
	}
}

func TestNotificationsErrors(t *testing.T) {
	tests := []struct {
		name, show string
		body       []byte
		fx         string
		code       string
		perm       string
	}{
		{"refused", "all", nil, "notifications-forbidden.json", integration.CodeMissingPermission, "NOTIFICATIONS:READ_ANY"},
		{"refused, warnings", "warnings", nil, "notifications-forbidden.json", integration.CodeMissingPermission, "NOTIFICATIONS:READ_ANY"},
		{"refused, no path", "all", []byte(`{"errors":[{"message":"Forbidden resource","extensions":{"code":"FORBIDDEN"}}],"data":null}`), "", integration.CodeMissingPermission, "NOTIFICATIONS:READ_ANY"},
		// The permission comes from the constant table, never from the message.
		{"refused, hostile message", "all", []byte(`{"errors":[{"message":"Forbidden: missing evil:read_any","path":["notifications"],"extensions":{"code":"FORBIDDEN"}}],"data":null}`), "", integration.CodeMissingPermission, "NOTIFICATIONS:READ_ANY"},
		{"UNAUTHENTICATED", "all", nil, "errors-unauthenticated.json", integration.CodeUpstreamUnauthorized, ""},
		{"null notifications", "all", []byte(`{"data":{"notifications":null}}`), "", integration.CodeInvalidResponse, ""},
		{"no list", "all", []byte(`{"data":{"notifications":{"overview":null}}}`), "", integration.CodeInvalidResponse, ""},
		{"all asked, warnings answered", "all", []byte(`{"data":{"notifications":{"warningsAndAlerts":[]}}}`), "", integration.CodeInvalidResponse, ""},
		{"wrong type", "all", []byte(`{"data":{"notifications":{"list":"x"}}}`), "", integration.CodeInvalidResponse, ""},
		{"older API", "all", nil, "errors-validation.json", integration.CodeInvalidResponse, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body, u.notifications, u.warnings = tt.body, tt.fx, tt.fx })
			_, err := New().Fetch(context.Background(), notifCard(t, u.srv.URL, fmt.Sprintf(`{"connection":"c1","show":%q}`, tt.show)), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v, want %q %q", err, tt.code, tt.perm)
			}
		})
	}
}

// Only the notifications card type is private; its texts are for signed-in
// users (ADR 0061 Q7, ADR 0065).
func TestNotificationsIsPrivate(t *testing.T) {
	m := New().Manifest()
	for _, c := range m.Cards {
		want := c.Type == "unraid.shares" || c.Type == "unraid.notifications"
		if got := integration.PrivateCard(m, c); got != want {
			t.Errorf("%s: private = %v, want %v", c.Type, got, want)
		}
	}
}

func TestNotificationsCardSpec(t *testing.T) {
	var spec integration.CardSpec
	for _, c := range New().Manifest().Cards {
		if c.Type == "unraid.notifications" {
			spec = c
		}
	}
	if len(spec.Fields) != 3 || spec.Fields[1].Key != "show" || spec.Fields[1].Type != integration.FieldSelect || spec.Fields[2].Key != "limit" || spec.Fields[2].Type != integration.FieldNumber {
		t.Fatalf("fields = %+v", spec.Fields)
	}
	if string(spec.Fields[1].Default) != `"all"` || string(spec.Fields[2].Default) != `10` ||
		*spec.Fields[2].Min != 1 || *spec.Fields[2].Max != 20 {
		t.Errorf("show %+v limit %+v", spec.Fields[1], spec.Fields[2])
	}
	if len(spec.Fields[1].Choices) != 2 || spec.Fields[1].Choices[0].Value != "all" || spec.Fields[1].Choices[1].Value != "warnings" {
		t.Errorf("choices = %+v", spec.Fields[1].Choices)
	}
}
