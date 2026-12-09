package unifi

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func countsOf(t *testing.T, v integration.Value) []string {
	t.Helper()
	var d struct {
		Items []struct {
			LabelKey string
			Label    string
			Value    int64
		}
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range d.Items {
		if i.Label != "" {
			t.Errorf("unexpected label text %q", i.Label)
		}
		got = append(got, i.LabelKey+"="+strconv.FormatInt(i.Value, 10))
	}
	return got
}

func TestClients(t *testing.T) {
	u := newUpstream(t)
	u.delay = 40 * time.Millisecond
	v, err := fetch(t, "unifi.clients", u, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"total=41", "wired=12", "wireless=27", "vpn=2"}
	if got := countsOf(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %q, want %q", got, want)
	}
	if v.Stat == nil || v.Stat.Value != "41" || v.Stat.Label != "" {
		t.Errorf("stat = %+v, want 41 with no label", v.Stat)
	}
	if m := u.maxInFlight.Load(); m > 2 {
		t.Errorf("%d requests in flight, want at most 2", m)
	}
	filters := map[string]bool{}
	for _, r := range u.requests() {
		if strings.HasSuffix(r.path, "/clients") {
			filters[r.query.Get("filter")] = true
		}
	}
	for _, f := range []string{"", "type.eq('WIRED')", "type.eq('WIRELESS')", "type.in('VPN','TELEPORT')"} {
		if !filters[f] {
			t.Errorf("filter %q was not requested (%v)", f, filters)
		}
	}
	for _, leak := range []string{"Alice", "00:00:5e", "192.0.2.77"} {
		if strings.Contains(string(v.Data), leak) {
			t.Errorf("value holds %q: %s", leak, v.Data)
		}
	}
}

func TestClientsFailedFilterIsLeftOut(t *testing.T) {
	u := newUpstream(t)
	u.failing["type.eq('WIRED')"] = 500
	v, err := fetch(t, "unifi.clients", u, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"total=41", "wireless=27", "vpn=2"}
	if got := countsOf(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %q, want %q", got, want)
	}
}

func TestClientsFailedTotalIsTheError(t *testing.T) {
	u := newUpstream(t)
	u.failing[""] = 503
	_, err := fetch(t, "unifi.clients", u, "")
	if c, st := code(err); c != integration.CodeUpstreamStatus || st != 503 {
		t.Errorf("code = %q %d (%v)", c, st, err)
	}
}

func TestClientsInvalidTotal(t *testing.T) {
	u := newUpstream(t)
	u.noTotal = true
	_, err := fetch(t, "unifi.clients", u, "")
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("code = %q (%v)", c, err)
	}
}
