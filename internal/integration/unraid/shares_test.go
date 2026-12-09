package unraid

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

const wantSharesQuery = `query { shares { name free used size } }`

func TestSharesRequestAndMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.shares", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].query != wantSharesQuery || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	d := statusOf(t, v)
	if d.Summary != nil || len(d.Items) != 3 {
		t.Fatalf("data = %s", v.Data)
	}
	// Sorted by name, ignoring case; KB become bytes; total = used + free.
	want := []struct {
		name  string
		usage *integration.Usage
	}{
		{"Appdata", &integration.Usage{Used: 3000 * 1024, Total: 4000 * 1024}},
		{"backups", nil},
		{"media", &integration.Usage{Used: 1500 * 1024, Total: 2000 * 1024}},
	}
	for i, w := range want {
		got := d.Items[i]
		if got.Name != w.name || got.State != "ok" || got.ID != "" || fmt.Sprint(got.Usage) != fmt.Sprint(w.usage) {
			t.Errorf("item %d = %+v (usage %v), want %s %v", i, got, got.Usage, w.name, w.usage)
		}
	}
	if v.Stat == nil || v.Stat.Value != "3" || v.Stat.Unit != "" || v.Stat.Label != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	if _, err := integration.CheckValueWith("status", true, v, nil); err != nil {
		t.Errorf("host check: %v", err)
	}
}

func TestSharesEdgeCases(t *testing.T) {
	many := make([]string, 0, 60)
	for i := range 60 {
		many = append(many, fmt.Sprintf(`{"name":"s%02d","free":1,"used":1,"size":2}`, 59-i))
	}
	tests := []struct {
		name  string
		body  string
		names string
		stat  string
	}{
		{"empty", `{"data":{"shares":[]}}`, "", "0"},
		{"blank and long names are skipped", `{"data":{"shares":[{"name":"","free":1,"used":1},{"name":"  ","free":1,"used":1},{"name":"` + strings.Repeat("x", 101) + `","free":1,"used":1},{"name":"ok","free":1,"used":1}]}}`, "ok", "1"},
		{"a name of 100 characters is kept", `{"data":{"shares":[{"name":"` + strings.Repeat("x", 100) + `","free":1,"used":1}]}}`, strings.Repeat("x", 100), "1"},
		{"at most 50 rows, all 60 counted", `{"data":{"shares":[` + strings.Join(many, ",") + `]}}`, func() string {
			var n []string
			for i := range 50 {
				n = append(n, fmt.Sprintf("s%02d", i))
			}
			return strings.Join(n, ",")
		}(), "60"},
		{"same name in another case keeps the given order", `{"data":{"shares":[{"name":"b","free":1,"used":1},{"name":"B","free":1,"used":1},{"name":"a","free":1,"used":1}]}}`, "a,b,B", "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = []byte(tt.body) })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.shares", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, r := range statusOf(t, v).Items {
				names = append(names, r.Name)
			}
			if strings.Join(names, ",") != tt.names || v.Stat == nil || v.Stat.Value != tt.stat {
				t.Errorf("names %v stat %+v, want %q %s", names, v.Stat, tt.names, tt.stat)
			}
			if !strings.Contains(string(v.Data), `"items":[`) {
				t.Errorf("data = %s", v.Data)
			}
		})
	}
}

func TestSharesUsage(t *testing.T) {
	tests := []struct {
		name, share string
		want        *integration.Usage
	}{
		{"numbers", `{"name":"a","free":1,"used":3}`, &integration.Usage{Used: 3 * 1024, Total: 4 * 1024}},
		{"strings", `{"name":"a","free":"1","used":"3"}`, &integration.Usage{Used: 3 * 1024, Total: 4 * 1024}},
		{"all used", `{"name":"a","free":0,"used":5}`, &integration.Usage{Used: 5 * 1024, Total: 5 * 1024}},
		{"all free", `{"name":"a","free":5,"used":0}`, &integration.Usage{Used: 0, Total: 5 * 1024}},
		{"nothing", `{"name":"a","free":0,"used":0}`, nil},
		{"null sizes", `{"name":"a","free":null,"used":null}`, nil},
		{"missing sizes", `{"name":"a"}`, nil},
		{"only used", `{"name":"a","used":5}`, nil},
		{"negative", `{"name":"a","free":-1,"used":5}`, nil},
		{"fraction", `{"name":"a","free":1.5,"used":5}`, nil},
		{"text", `{"name":"a","free":"lots","used":5}`, nil},
		{"too large", `{"name":"a","free":"9007199254740991","used":"9007199254740991"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = []byte(`{"data":{"shares":[` + tt.share + `]}}`) })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.shares", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			items := statusOf(t, v).Items
			if len(items) != 1 || fmt.Sprint(items[0].Usage) != fmt.Sprint(tt.want) {
				t.Errorf("items = %+v (usage %v), want %v", items, items[0].Usage, tt.want)
			}
		})
	}
}

// Share names are for signed-in users only; the other cards stay public.
func TestOnlySharesIsPrivate(t *testing.T) {
	m := New().Manifest()
	for _, c := range m.Cards {
		if got, want := integration.PrivateCard(m, c), c.Type == "unraid.shares"; got != want {
			t.Errorf("%s: private = %v, want %v", c.Type, got, want)
		}
	}
}

func TestSharesErrors(t *testing.T) {
	tests := []struct {
		name string
		body []byte
		fx   string
		code string
		perm string
	}{
		{"refused", nil, "shares-forbidden.json", integration.CodeMissingPermission, "SHARE:READ_ANY"},
		{"refused, no path", []byte(`{"errors":[{"message":"Forbidden resource","extensions":{"code":"FORBIDDEN"}}],"data":null}`), "", integration.CodeMissingPermission, "SHARE:READ_ANY"},
		{"UNAUTHENTICATED", nil, "errors-unauthenticated.json", integration.CodeUpstreamUnauthorized, ""},
		{"null shares", []byte(`{"data":{"shares":null}}`), "", integration.CodeInvalidResponse, ""},
		{"wrong type", []byte(`{"data":{"shares":"x"}}`), "", integration.CodeInvalidResponse, ""},
		{"older API", nil, "errors-validation.json", integration.CodeInvalidResponse, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body, u.shares = tt.body, tt.fx })
			_, err := New().Fetch(context.Background(), cardOf(t, "unraid.shares", u.srv.URL), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v, want %q %q", err, tt.code, tt.perm)
			}
		})
	}
}
