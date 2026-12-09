package images

import (
	"errors"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestPartialFailureIsWarningRow(t *testing.T) {
	hub := newRegistry(t, map[string]answer{
		"/v2/namespaces/library/repositories/nginx/tags":           {200, fixture(t, "dockerhub-tags-nginx.json"), nil},
		"/v2/namespaces/linuxserver/repositories/no-such-app/tags": {404, fixture(t, "dockerhub-not-found.json"), nil},
		"/v2/namespaces/library/repositories/busy/tags":            {429, nil, map[string]string{"Retry-After": "30", "X-RateLimit-Remaining": "0"}},
		"/v2/namespaces/library/repositories/junk/tags":            {200, []byte(`not json`), nil},
		"/v2/namespaces/library/repositories/plain/tags":           {200, []byte(`{"results":[{"name":"latest"},{"name":"1.0.0-rc1"}]}`), nil},
	})
	g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
	got := rows(t, fetch(t, g, cardFor("nginx", "linuxserver/no-such-app", "busy", "junk", "plain")))
	if len(got) != 5 {
		t.Fatalf("rows = %+v", got)
	}
	if got[0].Source != "1.27.3" || got[0].Level != "" {
		t.Errorf("row 0 = %+v", got[0])
	}
	for i := 1; i < 5; i++ {
		if got[i].Source != "—" || got[i].Level != "warning" || got[i].Time != "" {
			t.Errorf("row %d = %+v", i, got[i])
		}
	}
	if got[1].Title != "linuxserver/no-such-app" {
		t.Errorf("title = %q", got[1].Title)
	}
}

func TestGHCRFailureIsWarningRow(t *testing.T) {
	ghcr := newRegistry(t, map[string]answer{
		"/token": {401, fixture(t, "ghcr-unauthorized.json"), nil},
	})
	hub := newRegistry(t, map[string]answer{
		"/v2/namespaces/library/repositories/nginx/tags": {200, fixture(t, "dockerhub-tags-nginx.json"), nil},
	})
	g := newWithBases(hub.srv.URL, ghcr.srv.URL)
	got := rows(t, fetch(t, g, cardFor("ghcr.io/acme/private", "nginx")))
	if got[0].Level != "warning" || got[0].Source != "—" || got[1].Source != "1.27.3" {
		t.Errorf("rows = %+v", got)
	}
}

func TestAllFailMapsFirstError(t *testing.T) {
	tests := []struct {
		name string
		ans  answer
		code string
	}{
		{"rate limited", answer{429, nil, map[string]string{"Retry-After": "30"}}, integration.CodeUpstreamRateLimited},
		{"invalid body", answer{200, []byte(`{`), nil}, integration.CodeInvalidResponse},
		{"no version tag", answer{200, []byte(`{"results":[{"name":"latest"}]}`), nil}, integration.CodeInvalidResponse},
	}
	for _, tt := range tests {
		hub := newRegistry(t, map[string]answer{
			"/v2/namespaces/library/repositories/a/tags": tt.ans,
			"/v2/namespaces/library/repositories/b/tags": tt.ans,
		})
		g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
		r := fetch(t, g, cardFor("a", "b"))
		if r.Error == nil || r.Error.Code != tt.code {
			t.Errorf("%s: result = %+v", tt.name, r)
		}
	}
}

func TestBodyCap(t *testing.T) {
	big := []byte(`{"results":[{"name":"1.0.0"}],"pad":"` + strings.Repeat("x", 1<<20) + `"}`)
	hub := newRegistry(t, map[string]answer{
		"/v2/namespaces/library/repositories/big/tags": {200, big, nil},
	})
	g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
	r := fetch(t, g, cardFor("big"))
	if r.Error == nil || r.Error.Code != integration.CodeInvalidResponse {
		t.Errorf("result = %+v", r)
	}
}

func TestControlCharsStripped(t *testing.T) {
	// A tag with control characters is not a version tag, so it is never shown.
	body := []byte("{\"results\":[{\"name\":\"9.9.9-a\\u0007b\\u001b[31m\"},{\"name\":\"1.0.0\"}]}")
	hub := newRegistry(t, map[string]answer{"/v2/namespaces/library/repositories/app/tags": {200, body, nil}})
	g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
	got := rows(t, fetch(t, g, cardFor("app")))
	if strings.ContainsAny(got[0].Source, "\x07\x1b") || got[0].Source != "1.0.0" {
		t.Errorf("source = %q", got[0].Source)
	}
}

func TestAtMostThreeAtATime(t *testing.T) {
	ans := map[string]answer{}
	var imgs []string
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		ans["/v2/namespaces/library/repositories/"+n+"/tags"] = answer{200, []byte(`{"results":[{"name":"1.0.0"}]}`), nil}
		imgs = append(imgs, n)
	}
	hub := newRegistry(t, ans)
	g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
	rows(t, fetch(t, g, cardFor(imgs...)))
	if p := hub.peak.Load(); p > 3 || p < 2 {
		t.Errorf("peak in flight = %d", p)
	}
}

func TestNotConfigured(t *testing.T) {
	g := newWithBases("http://127.0.0.1:1", "http://127.0.0.1:1")
	for _, imgs := range [][]string{nil, {"quay.io/x/y"}} {
		_, err := g.Fetch(t.Context(), cardFor(imgs...), env())
		var ie *integration.Error
		if err == nil || !errors.As(err, &ie) || ie.Code != integration.CodeNotConfigured {
			t.Errorf("%v: err = %v", imgs, err)
		}
	}
}
