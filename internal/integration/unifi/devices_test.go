package unifi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

type statusOut struct {
	Items []integration.StatusRow
}

func devicesOf(t *testing.T, v integration.Value) []string {
	t.Helper()
	var d statusOut
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range d.Items {
		got = append(got, r.Name+"="+r.State)
	}
	return got
}

func TestDevices(t *testing.T) {
	all := []string{
		"AP Attic=warning", "AP Cellar=error", "AP Garage=error", "AP Garden=warning", "AP Hall=warning",
		"AP Kitchen=warning", "AP Porch=error", "AP Shed=error", "Camera Future=unknown", "LTE Backup=error",
		"Gateway Main=ok", "Switch Rack=ok", "USW-Flex=ok",
	}
	tests := []struct {
		name, opts string
		want       []string
	}{
		{"every state, ordered, default limit", "", all},
		{"limit cuts after ordering", `{"connection":"c1","limit":3}`, all[:3]},
		{"limit past the end", `{"connection":"c1","limit":50}`, all},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := newUpstream(t)
			v, err := fetch(t, "unifi.devices", u, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := devicesOf(t, v); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("rows = %q\nwant %q", got, tc.want)
			}
			if v.Stat == nil || v.Stat.Value != "3/13" {
				t.Errorf("stat = %+v, want 3/13", v.Stat)
			}
			if strings.Contains(string(v.Data), "192.0.2.1") || strings.Contains(string(v.Data), "00:00:5e") {
				t.Errorf("value holds an address: %s", v.Data)
			}
		})
	}
}

func TestDevicesRequestsStayInTheSite(t *testing.T) {
	u := newUpstream(t)
	if _, err := fetch(t, "unifi.devices", u, ""); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, r := range u.requests() {
		paths = append(paths, r.path)
	}
	want := []string{prefix + "/sites", prefix + "/sites/" + siteID + "/devices"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %q, want %q", paths, want)
	}
}

func TestDevicesInvalid(t *testing.T) {
	for name, body := range map[string]string{
		"not a list":  `{"data":{}}`,
		"bad element": `{"data":["x"]}`,
	} {
		u := newUpstream(t)
		u.answer("/sites/"+siteID+"/devices", 200, []byte(body))
		_, err := fetch(t, "unifi.devices", u, "")
		if c, _ := code(err); c != integration.CodeInvalidResponse {
			t.Errorf("%s: code = %q (%v)", name, c, err)
		}
	}
}

func TestDevicesEmpty(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices", 200, []byte(`{"data":[]}`))
	v, err := fetch(t, "unifi.devices", u, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "0/0" {
		t.Errorf("stat = %+v", v.Stat)
	}
}

func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, key: r.Header.Get("X-API-KEY")})
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/sites") {
			_, _ = w.Write(fixture(t, "sites-one.json"))
			return
		}
		_, _ = w.Write(fixture(t, "devices.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "unifi.devices", u.url(), ""), keyFor(t, u.url()))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) == 0 {
		t.Fatal("the other host saw nothing")
	}
	for _, q := range foreign {
		if q.key != "" {
			t.Errorf("other host saw the key on %+v", q)
		}
	}
}

func TestBadIDsNeverReachAPath(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites", 200, []byte(`{"data":[{"id":"../../x","internalReference":"default","name":"D"}]}`))
	if _, err := fetch(t, "unifi.devices", u, ""); err == nil {
		t.Fatal("want invalid_response")
	}
	if n := len(u.requests()); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

func TestHostInjectsTheKey(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, "unifi.devices", u.url(), ""), keyFor(t, u.url()))
	if r.Error != nil {
		t.Fatalf("error = %+v", r.Error)
	}
	reqs := u.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v", reqs)
	}
	for _, q := range reqs {
		if q.method != "GET" || q.key != testKey || !strings.HasPrefix(q.path, prefix+"/") {
			t.Errorf("request = %+v", q)
		}
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": keyFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, card(t, "unifi.devices", u.url(), ""), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}
