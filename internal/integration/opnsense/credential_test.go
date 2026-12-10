package opnsense

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// AC2
func TestBasicCredential(t *testing.T) {
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(testKey+":"+testSecret))

	t.Run("the host builds the header", func(t *testing.T) {
		r := newRig(t)
		if res := r.fetch("opnsense.gateways", `{"connection":"c1"}`); res.Error != nil {
			t.Fatalf("error %+v", res.Error)
		}
		reqs := r.f.requests()
		if len(reqs) != 1 || reqs[0].auth != wantAuth || reqs[0].method != http.MethodGet {
			t.Fatalf("requests %+v", reqs)
		}
	})

	t.Run("a redirect to another server arrives without it", func(t *testing.T) {
		r := newRig(t)
		var mu sync.Mutex
		var got []string
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			mu.Lock()
			got = append(got, req.Header.Get("Authorization"))
			mu.Unlock()
			_, _ = w.Write(fixture(t, "gateways.json"))
		}))
		t.Cleanup(other.Close)
		r.f.redirect = strings.Replace(other.URL, "127.0.0.1", "localhost", 1) + gatewaysPath
		r.fetch("opnsense.gateways", `{"connection":"c1"}`)
		mu.Lock()
		defer mu.Unlock()
		if len(got) == 0 {
			t.Fatal("the redirect was not followed, the test proves nothing")
		}
		for _, a := range got {
			if a != "" {
				t.Fatalf("the second server received %q", a)
			}
		}
	})

	t.Run("no secret, no request", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		if c := code(r.fetch("opnsense.gateways", `{"connection":"c1"}`)); c != integration.CodeMissingSecret {
			t.Fatalf("code %q", c)
		}
		if n := len(r.f.requests()); n != 0 {
			t.Fatalf("%d requests without a secret", n)
		}
	})

	t.Run("a 401 closes the gate", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "opnsense", Origin: r.conn.Origin, Value: "wrong", Rev: "r1"}
		for range 4 {
			if c := code(r.fetch("opnsense.gateways", `{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		}
		if n := len(r.f.requests()); n > 2 {
			t.Fatalf("%d requests after the refusal", n)
		}
	})

	t.Run("the secret never reaches a value", func(t *testing.T) {
		r := newRig(t)
		res := r.fetch("opnsense.gateways", `{"connection":"c1"}`)
		if res.Value == nil || strings.Contains(string(res.Value.Data), testSecret) {
			t.Fatal("the secret reached the value")
		}
	})
}

// AC2: the test passes only on status ok.
func TestTestConnection(t *testing.T) {
	run := func(r *rig, secret string) *integration.ErrorInfo {
		s := r.src["c1"]
		s.Rev, s.Value = "", secret
		return r.fr.TestConnection(t.Context(), New(), r.conn, New().Manifest().Connection.Secret, &s)
	}
	r := newRig(t)
	if info := run(r, testSecret); info != nil {
		t.Fatalf("test: %+v", info)
	}
	if reqs := r.f.requests(); len(reqs) != 1 || reqs[0].path != gatewaysPath {
		t.Fatalf("requests %+v", reqs)
	}
	if info := run(newRig(t), "nope"); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong secret: %+v", info)
	}
	for name, body := range map[string][]byte{
		"failed":     fixture(t, "gateways-failed.json"),
		"login page": fixture(t, "login-page.html"),
		"no status":  []byte(`{"items":[]}`),
	} {
		r := newRig(t)
		r.f.set(gatewaysPath, 200, body)
		if info := run(r, testSecret); info == nil || info.Code != integration.CodeInvalidResponse {
			t.Errorf("%s: %+v", name, info)
		}
	}
}

func TestBaseURLDropsUserinfo(t *testing.T) {
	for _, in := range []string{"https://user:pw@fw.lan/", "https://user@fw.lan:8443/x/?a=1#f"} {
		u, err := baseURL(&integration.Connection{Options: json.RawMessage(fmt.Sprintf(`{"url":%q}`, in))})
		if err != nil {
			t.Fatal(err)
		}
		if u.User != nil || strings.Contains(u.String(), "user") || strings.Contains(u.String(), "pw") {
			t.Errorf("%s kept userinfo: %s", in, u)
		}
	}
}
