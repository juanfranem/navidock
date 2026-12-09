package unraid

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func forbidden(path string) []byte {
	return []byte(`{"errors":[{"message":"Forbidden resource","path":` + path + `,"extensions":{"code":"FORBIDDEN"}}],"data":null}`)
}

// permissionOf is the missing permission an error names ("" for none).
func permissionOf(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Permission
	}
	return ""
}

// ADR 0066: a refused root field names the permission it needs, from the
// constant table; FORBIDDEN without a known field names the card's own.
func TestMissingPermission(t *testing.T) {
	tests := []struct {
		name, typ string
		body      []byte
		code      string
		perm      string
	}{
		{"array refused", "unraid.array", forbidden(`["array"]`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"info refused on the array card", "unraid.array", forbidden(`["info"]`), integration.CodeMissingPermission, "INFO:READ_ANY"},
		{"docker refused", "unraid.docker", forbidden(`["docker"]`), integration.CodeMissingPermission, "DOCKER:READ_ANY"},
		{"vms refused", "unraid.vms", forbidden(`["vms"]`), integration.CodeMissingPermission, "VMS:READ_ANY"},
		{"info refused on the docker card", "unraid.docker", forbidden(`["info"]`), integration.CodeMissingPermission, "INFO:READ_ANY"},
		{"nested path names its root", "unraid.array", forbidden(`["array","disks",0,"temp"]`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"unknown root: the card's own", "unraid.docker", forbidden(`["somethingNew"]`), integration.CodeMissingPermission, "DOCKER:READ_ANY"},
		{"no path: the card's own", "unraid.vms", []byte(`{"errors":[{"message":"Forbidden resource","extensions":{"code":"FORBIDDEN"}}],"data":null}`), integration.CodeMissingPermission, "VMS:READ_ANY"},
		{"empty path: the card's own", "unraid.array", forbidden(`[]`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"path starts with a number", "unraid.array", forbidden(`[0]`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"message only", "unraid.array", []byte(`{"errors":[{"message":"Forbidden resource","path":["array"]}],"data":null}`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"root named like a prototype", "unraid.array", forbidden(`["__proto__"]`), integration.CodeMissingPermission, "ARRAY:READ_ANY"},
		{"UNAUTHENTICATED stays", "unraid.array", []byte(`{"errors":[{"message":"Unauthorized","path":["array"],"extensions":{"code":"UNAUTHENTICATED"}}],"data":null}`), integration.CodeUpstreamUnauthorized, ""},
		{"unauthorized message stays", "unraid.docker", []byte(`{"errors":[{"message":"API key is unauthorized"}],"data":null}`), integration.CodeUpstreamUnauthorized, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = tt.body })
			_, err := New().Fetch(context.Background(), cardOf(t, tt.typ, u.srv.URL), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v (%q, %q), want %s %q", err, func() string { c, _ := code(err); return c }(), permissionOf(err), tt.code, tt.perm)
			}
		})
	}
}

// A refused HTTP status is not a missing permission: it names no field.
func TestHTTPRefusalIsNotAMissingPermission(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.status, u.body = http.StatusForbidden, []byte(`{}`) })
	_, err := New().Fetch(context.Background(), card(t, u.srv.URL), env())
	if c, s := code(err); c != integration.CodeUpstreamUnauthorized || s != 403 || permissionOf(err) != "" {
		t.Fatalf("err = %v", err)
	}
}

// The test connection asks for info only: its permission is INFO:READ_ANY.
func TestTestConnectionNamesInfoPermission(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.body = []byte(`{"errors":[{"message":"Forbidden resource","extensions":{"code":"FORBIDDEN"}}],"data":null}`)
	})
	err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
	if c, _ := code(err); c != integration.CodeMissingPermission || permissionOf(err) != "INFO:READ_ANY" {
		t.Fatalf("err = %v", err)
	}
}

// Every name the table can produce is one the host keeps (ADR 0066).
func TestPermissionTableNames(t *testing.T) {
	want := map[string]string{
		"array": "ARRAY:READ_ANY", "info": "INFO:READ_ANY", "metrics": "INFO:READ_ANY",
		"docker": "DOCKER:READ_ANY", "vms": "VMS:READ_ANY", "shares": "SHARE:READ_ANY",
		"upsDevices": "CONFIG:READ_ANY", "notifications": "NOTIFICATIONS:READ_ANY",
	}
	if len(permissions) != len(want) {
		t.Fatalf("table = %v", permissions)
	}
	for k, v := range want {
		if permissions[k] != v {
			t.Errorf("%s = %q, want %q", k, permissions[k], v)
		}
	}
}

// The recorded answers of a key without ARRAY or DOCKER read access.
func TestMissingPermissionFixtures(t *testing.T) {
	for _, tt := range []struct{ typ, fixture, perm string }{
		{"unraid.array", "errors-forbidden.json", "ARRAY:READ_ANY"},
		{"unraid.docker", "docker-forbidden.json", "DOCKER:READ_ANY"},
	} {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.body = fixture(t, tt.fixture) })
		_, err := New().Fetch(context.Background(), cardOf(t, tt.typ, u.srv.URL), env())
		if c, _ := code(err); c != integration.CodeMissingPermission || permissionOf(err) != tt.perm {
			t.Errorf("%s: err = %v, want %s", tt.fixture, err, tt.perm)
		}
	}
}
