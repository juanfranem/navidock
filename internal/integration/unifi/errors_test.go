package unifi

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.url()), env()); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != prefix+"/info" || reqs[0].method != "GET" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestTestConnectionNeedsApplicationVersion(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty object": []byte(`{}`),
		"array":        []byte(`[]`),
		"empty":        []byte(`{"applicationVersion":""}`),
		"login page":   fixture(t, "login-page.html"),
	} {
		u := newUpstream(t)
		u.answer("/info", 200, body)
		err := New().TestConnection(context.Background(), conn(t, u.url()), env())
		if c, _ := code(err); c != integration.CodeInvalidResponse {
			t.Errorf("%s: code = %q, want invalid_response (%v)", name, c, err)
		}
	}
}

func TestStatusMapping(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       []byte
		wantCode   string
		wantStatus int
		wantPerm   string
	}{
		{"401", 401, nil, integration.CodeUpstreamUnauthorized, 401, ""},
		{"401 with the API's error body", 401, nil, integration.CodeUpstreamUnauthorized, 401, ""},
		{"403", 403, []byte(`{}`), integration.CodeMissingPermission, 403, permAPI},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, 404, ""},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, 500, ""},
		{"503", 503, []byte(`{}`), integration.CodeUpstreamStatus, 503, ""},
		{"HTML login page", 200, nil, integration.CodeInvalidResponse, 0, ""},
		{"not JSON", 200, []byte(`plain text`), integration.CodeInvalidResponse, 0, ""},
		{"over 2 MiB", 200, append([]byte(`{"x":"`), append(bytes.Repeat([]byte("a"), 2<<20), []byte(`"}`)...)...), integration.CodeInvalidResponse, 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == nil && tc.status == 401 {
				body = fixture(t, "error-401.json")
			}
			if body == nil {
				body = fixture(t, "login-page.html")
			}
			// Every path of every card goes through the same helper: try the
			// test request and the sites request of a card.
			for _, path := range []string{"/info", "/sites"} {
				u := newUpstream(t)
				u.answer(path, tc.status, body)
				var err error
				if path == "/info" {
					err = New().TestConnection(context.Background(), conn(t, u.url()), env())
				} else {
					_, err = fetch(t, "unifi.devices", u, "")
				}
				var ie *integration.Error
				c, st := code(err)
				if c != tc.wantCode || st != tc.wantStatus {
					t.Errorf("%s: code = %q status = %d (%v), want %q %d", path, c, st, err, tc.wantCode, tc.wantStatus)
				}
				if errors.As(err, &ie) && ie.Permission != tc.wantPerm {
					t.Errorf("%s: permission = %q, want %q", path, ie.Permission, tc.wantPerm)
				}
			}
		})
	}
}
