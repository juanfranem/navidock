package peanut

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// statusCode is the code the host maps an HTTP status onto.
func statusCode(status int) string {
	var e *integration.Error
	if errors.As(integration.StatusError(status), &e) {
		return e.Code
	}
	return ""
}

// AC3
func TestRequests(t *testing.T) {
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ana:"+password))
	for _, prefix := range []string{"", "/pea"} {
		t.Run("no ups: list only "+prefix, func(t *testing.T) {
			r := newRigAt(t, prefix)
			gauges(t, r.fetch(`{"connection":"c1"}`))
			if len(r.f.reqs) != 1 || r.f.reqs[0].method != "GET" || r.f.reqs[0].uri != prefix+"/api/v1/devices?meta=true" || r.f.reqs[0].auth != basic {
				t.Fatalf("requests %+v", r.f.reqs)
			}
		})
		t.Run("ups set: that device only "+prefix, func(t *testing.T) {
			r := newRigAt(t, prefix)
			gauges(t, r.fetch(`{"connection":"c1","ups":"ups"}`))
			if len(r.f.reqs) != 1 || r.f.reqs[0].uri != prefix+"/api/v1/devices/ups" || r.f.reqs[0].auth != basic {
				t.Fatalf("requests %+v", r.f.reqs)
			}
		})
	}
	t.Run("dots and dashes are sent as is", func(t *testing.T) {
		r := newRig(t)
		r.f.devices["my-ups.1_a"] = read(t, "device-online.json")
		gauges(t, r.fetch(`{"connection":"c1","ups":"my-ups.1_a"}`))
		if len(r.f.reqs) != 1 || r.f.reqs[0].uri != "/api/v1/devices/my-ups.1_a" {
			t.Fatalf("requests %+v", r.f.reqs)
		}
	})
	for _, bad := range []string{"..", ".", ".x", "-x", "../x", "a/b", "a b", "ups?x=1", "ups%2f", strings.Repeat("a", 65), "ü"} {
		t.Run("bad name "+bad, func(t *testing.T) {
			r := newRig(t)
			opts, _ := json.Marshal(map[string]string{"connection": "c1", "ups": bad})
			if c := code(r.fetch(string(opts))); c != integration.CodeInvalidOptions {
				t.Fatalf("code %q", c)
			}
			if len(r.f.reqs) != 0 {
				t.Fatalf("requests %+v", r.f.reqs)
			}
		})
	}
	t.Run("wrong password is refused once", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "peanut", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
		for range 4 {
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		}
		if len(r.f.reqs) != 1 {
			t.Fatalf("%d requests after the refusal", len(r.f.reqs))
		}
	})
	t.Run("no secret sends no header", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		gauges(t, r.fetch(`{"connection":"c1"}`))
		for _, q := range r.f.reqs {
			if q.auth != "" {
				t.Fatalf("a header went out without a secret: %q", q.auth)
			}
		}
	})
	t.Run("the password never reaches the value", func(t *testing.T) {
		r := newRig(t)
		if b, _ := json.Marshal(r.fetch(`{"connection":"c1"}`)); strings.Contains(string(b), password) {
			t.Error("the password reached the value")
		}
	})
}

// AC4
func TestEmptyAndBad(t *testing.T) {
	t.Run("empty list is an empty gauge", func(t *testing.T) {
		r := newRig(t)
		r.f.list = `[]`
		res := r.fetch(`{"connection":"c1"}`)
		if g := gauges(t, res); len(g) != 0 || res.Value.Stat != nil {
			t.Errorf("gauges %v, stat %v", g, res.Value.Stat)
		}
	})
	t.Run("404 for the named UPS is an empty gauge", func(t *testing.T) {
		r := newRig(t)
		res := r.fetch(`{"connection":"c1","ups":"missing"}`)
		if g := gauges(t, res); len(g) != 0 {
			t.Errorf("gauges %v", g)
		}
	})
	for status, want := range map[int]string{
		403: statusCode(403), 429: integration.CodeUpstreamRateLimited,
		500: integration.CodeUpstreamStatus, 503: integration.CodeUpstreamStatus, 404: integration.CodeUpstreamStatus,
	} {
		t.Run(fmt.Sprintf("list status %d", status), func(t *testing.T) {
			r := newRig(t)
			r.f.httpStatus = status
			if c := code(r.fetch(`{"connection":"c1"}`)); c != want {
				t.Fatalf("code %q, want %q", c, want)
			}
		})
	}
	t.Run("device status 500 and 401", func(t *testing.T) {
		for status, want := range map[int]string{500: integration.CodeUpstreamStatus, 403: statusCode(403)} {
			r := newRig(t)
			r.f.httpStatus = status
			if c := code(r.fetch(`{"connection":"c1","ups":"ups"}`)); c != want {
				t.Fatalf("%d: code %q, want %q", status, c, want)
			}
		}
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "peanut", Origin: r.conn.Origin, Value: "nope", Rev: "r1"}
		if c := code(r.fetch(`{"connection":"c1","ups":"ups"}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("401: code %q", c)
		}
	})
	for name, body := range map[string]string{
		"not JSON": `<html>`, "object, not array": `{"a":1}`, "null": `null`, "empty": ``, "string": `"x"`,
		"array of numbers": `[1]`, "array of arrays": `[[]]`,
	} {
		t.Run("list: "+name, func(t *testing.T) {
			r := newRig(t)
			r.f.list = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
		t.Run("device: "+name, func(t *testing.T) {
			if name == "object, not array" {
				t.Skip("an object is a device")
			}
			r := newRig(t)
			r.f.devices["ups"] = body
			if c := code(r.fetch(`{"connection":"c1","ups":"ups"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("body over 256 KiB", func(t *testing.T) {
		r := newRig(t)
		big := `{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}`
		r.f.devices["ups"] = big
		r.f.list = `[` + big + `]`
		for _, opts := range []string{`{"connection":"c1","ups":"ups"}`, `{"connection":"c1"}`} {
			if c := code(r.fetch(opts)); c != integration.CodeInvalidResponse {
				t.Fatalf("%s: code %q", opts, c)
			}
		}
	})
	t.Run("test connection", func(t *testing.T) {
		r := newRig(t)
		secret := r.src["c1"]
		secret.Rev = ""
		spec := New().Manifest().Connection.Secret
		run := func() *integration.ErrorInfo { return r.fr.TestConnection(t.Context(), New(), r.conn, spec, &secret) }
		if info := run(); info != nil {
			t.Fatalf("test: %+v", info)
		}
		if len(r.f.reqs) != 1 || r.f.reqs[0].uri != "/api/v1/devices?meta=true" {
			t.Fatalf("requests %+v", r.f.reqs)
		}
		r.f.list = `{"a":1}`
		if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
			t.Errorf("not an array: %+v", info)
		}
		r.f.list = `[]`
		if info := run(); info != nil {
			t.Errorf("empty array: %+v", info)
		}
		r.f.list = read(t, "devices-online.json")
		secret.Value = "not-the-password"
		if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("wrong password: %+v", info)
		}
	})
}
