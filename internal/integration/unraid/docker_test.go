package unraid

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestDockerAndVMsRequests(t *testing.T) {
	for typ, q := range map[string]string{"unraid.docker": dockerQuery, "unraid.vms": vmsQuery} {
		u := newUpstream(t)
		raw := u.srv.URL + "/unraid/"
		r := fetchThroughHost(t, cardOf(t, typ, raw), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%s: result = %+v", typ, r)
		}
		want := request{http.MethodPost, "/unraid/graphql", testKey, "application/json", "application/json", q}
		if reqs := u.requests(); len(reqs) != 1 || reqs[0] != want {
			t.Errorf("%s: requests = %+v, want %+v", typ, reqs, want)
		}
	}
	if dockerQuery != `query { docker { containers { id names state webUiUrl } } info { os { hostname } } }` ||
		vmsQuery != `query { vms { domains { id name state } } info { os { hostname } } }` {
		t.Errorf("queries = %q, %q", dockerQuery, vmsQuery)
	}
}

// checkUnchanged asserts the value passes CheckValue as it is.
func checkUnchanged(t *testing.T, v integration.Value) {
	t.Helper()
	checked, err := integration.CheckValue("status", true, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) || !reflect.DeepEqual(checked.Stat, v.Stat) {
		t.Errorf("CheckValue changed the value:\n%s %+v\n%s %+v", v.Data, v.Stat, checked.Data, checked.Stat)
	}
}

func TestDockerMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.docker", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := integration.StatusData{
		Summary: &integration.StatusRow{Name: "tower", State: "ok"},
		Items: []integration.StatusRow{
			{ID: "4f1c9e2b7a6d:2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b", Name: "adguard", State: "paused"},
			{ID: "4f1c9e2b7a6d:1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d", Name: "mariadb", State: "unknown"},
			// An id outside the status id rule is dropped; the row stays.
			{Name: "nextcloud", State: "running", URL: "https://127.0.0.1:443/login"},
			{ID: "4f1c9e2b7a6d:9d4c3b2a1f0e9d8c7b6a5f4e3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c", Name: "Plex-Media-Server", State: "running", URL: "http://192.168.1.10:32400/web"},
			{ID: "4f1c9e2b7a6d:5b0e8a3c1d2f4e6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b", Name: "sonarr", State: "stopped", URL: "http://127.0.0.1:8989/"},
		},
	}
	if got := statusOf(t, v); !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("data =\n%s\nwant\n%s", gj, wj)
	}
	if want := (integration.Stat{Value: "2/5", Label: "tower"}); v.Stat == nil || *v.Stat != want {
		t.Errorf("stat = %+v, want %+v", v.Stat, want)
	}
	checkUnchanged(t, v)
}

func TestContainerStates(t *testing.T) {
	for in, want := range map[string]string{"RUNNING": "running", "PAUSED": "paused", "EXITED": "stopped", "CREATED": "unknown", "": "unknown"} {
		if got := mapState(containerStates, in); got != want {
			t.Errorf("%q → %s, want %s", in, got, want)
		}
	}
}

func TestWebUILink(t *testing.T) {
	v4, _ := url.Parse("http://192.168.1.10/")
	v6, _ := url.Parse("https://[fd00::10]:8443/unraid")
	name, _ := url.Parse("https://tower.local")
	tests := []struct {
		base *url.URL
		in   string
		want string
	}{
		{v4, "http://[IP]:[PORT:32400]/web", "http://192.168.1.10:32400/web"},
		{v4, "https://[IP]:[PORT:443]", "https://192.168.1.10:443"},
		{v4, "http://[IP]/admin", "http://192.168.1.10/admin"},
		{v6, "http://[IP]:[PORT:8080]/", "http://[fd00::10]:8080/"},
		{name, "http://[IP]:[PORT:8096]", "http://tower.local:8096"},
		{v4, "http://192.168.1.20:8080/", "http://192.168.1.20:8080/"},
		{v4, "  http://plex.lan/web  ", "http://plex.lan/web"},
		{v4, "http://[fd00::20]:8080/", "http://[fd00::20]:8080/"},
		{v4, "", ""},
		{v4, "javascript:alert(1)", ""},
		{v4, "ftp://[IP]/", ""},
		{v4, "//[IP]:[PORT:80]/", ""},
		{v4, "[IP]:[PORT:80]", ""},
		{v4, "http://[IP]:[PORT:0]/", ""},
		{v4, "http://[IP]:[PORT:65536]/", ""},
		{v4, "http://[IP]:[PORT:abc]/", ""},
		{v4, "http://[HOST]:[PORT:80]/", ""},
		{v4, "http://[IP]:[PORT:80]/[x]", ""},
		{v4, "http://user:pass@[IP]:[PORT:80]/", ""},
		{v4, "http:///path", ""},
		{v4, "http://" + strings.Repeat("a", 2050) + ".lan/", ""},
	}
	for _, tt := range tests {
		if got := webUILink(tt.in, tt.base); got != tt.want {
			t.Errorf("webUILink(%q, %s) = %q, want %q", tt.in, tt.base, got, tt.want)
		}
	}
}

func TestVMsMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.vms", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	// macOS has no id in the answer.
	want := `{"summary":{"name":"tower","state":"ok"},"items":[` +
		`{"id":"4f1c9e2b7a6d:5a2d8b6f-7c9e-4d1f-8a4b-5c6d7e8f9a0b","name":"debian-test","state":"error"},` +
		`{"id":"4f1c9e2b7a6d:1c8f4d2b-3e5a-4f7b-9c0d-1e2f3a4b5c6d","name":"home-assistant","state":"running"},` +
		`{"name":"macOS","state":"paused"},` +
		`{"id":"4f1c9e2b7a6d:2d9a5e3c-4f6b-4a8c-8d1e-2f3a4b5c6d7e","name":"Ubuntu","state":"stopped"},` +
		`{"id":"4f1c9e2b7a6d:0b7e3c1a-2d4f-4e6a-8b9c-0d1e2f3a4b5c","name":"Windows 11","state":"running"}]}`
	if string(v.Data) != want {
		t.Errorf("data =\n%s\nwant\n%s", v.Data, want)
	}
	if want := (integration.Stat{Value: "2/5", Label: "tower"}); v.Stat == nil || *v.Stat != want {
		t.Errorf("stat = %+v, want %+v", v.Stat, want)
	}
	checkUnchanged(t, v)
}

func TestVMStates(t *testing.T) {
	for in, want := range map[string]string{
		"RUNNING": "running", "IDLE": "running", "PAUSED": "paused", "PMSUSPENDED": "paused",
		"SHUTOFF": "stopped", "SHUTDOWN": "stopped", "CRASHED": "error", "NOSTATE": "unknown", "NEW": "unknown",
	} {
		if got := mapState(vmStates, in); got != want {
			t.Errorf("%q → %s, want %s", in, got, want)
		}
	}
}

const infoRefused = `{"errors":[{"message":"Forbidden resource","path":["info"],"extensions":{"code":"FORBIDDEN"}}],"data":null}`

func TestDockerAndVMsPartial(t *testing.T) {
	tests := []struct {
		name, typ, fixture string
		body               []byte
		code, data         string
	}{
		{"VMs disabled", "unraid.vms", "vms-disabled.json", nil, "", `{"summary":{"name":"tower","state":"stopped"},"items":[]}`},
		{"vms null", "unraid.vms", "", []byte(`{"data":{"vms":null,"info":{"os":{"hostname":"tower"}}}}`), "", `{"summary":{"name":"tower","state":"stopped"},"items":[]}`},
		{"Docker off", "unraid.docker", "", []byte(`{"errors":[{"message":"Docker is not running"}],"data":{"docker":null,"info":{"os":{"hostname":""}}}}`), "", `{"summary":{"name":"127.0.0.1","state":"stopped"},"items":[]}`},
		{"Docker refused", "unraid.docker", "docker-forbidden.json", nil, integration.CodeUpstreamUnauthorized, ""},
		// info is non-null in the schema: refusing it nulls the whole data.
		{"info refused (docker)", "unraid.docker", "", []byte(infoRefused), integration.CodeUpstreamUnauthorized, ""},
		{"info refused (vms)", "unraid.vms", "", []byte(infoRefused), integration.CodeUpstreamUnauthorized, ""},
		{"nothing usable", "unraid.vms", "", []byte(`{"errors":[{"message":"boom"}],"data":{"vms":null,"info":null}}`), integration.CodeInvalidResponse, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.docker, u.vms, u.body = tt.fixture, tt.fixture, tt.body })
			v, err := New().Fetch(context.Background(), cardOf(t, tt.typ, u.srv.URL), env())
			if c, _ := code(err); c != tt.code {
				t.Fatalf("err = %v, want %q", err, tt.code)
			}
			if tt.code != "" {
				return
			}
			if string(v.Data) != tt.data {
				t.Errorf("data =\n%s\nwant\n%s", v.Data, tt.data)
			}
			if strings.Contains(tt.data, `"stopped"},"items":[]`) && v.Stat != nil {
				t.Errorf("stat = %+v, want none when the service is off", v.Stat)
			}
			checkUnchanged(t, v)
		})
	}
}

func TestDockerAndVMsErrors(t *testing.T) {
	for _, typ := range []string{"unraid.docker", "unraid.vms"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) { u.status, u.body = tt.status, tt.body; u.docker, u.vms = tt.fixture, tt.fixture })
				_, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}
