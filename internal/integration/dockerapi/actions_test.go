package dockerapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

const hexID = "0123456789ab"

func TestTargetsByState(t *testing.T) {
	stopRestart := []string{"stop", "restart"}
	tests := []struct {
		name, data string
		nilLast    bool
		want       []integration.ActionTarget
	}{
		{"running", `{"items":[{"id":"` + hexID + `","name":"a","state":"running"}]}`, false, []integration.ActionTarget{{ID: hexID, Actions: stopRestart}}},
		{"warning", `{"items":[{"id":"` + hexID + `","name":"a","state":"warning"}]}`, false, []integration.ActionTarget{{ID: hexID, Actions: stopRestart}}},
		{"stopped", `{"items":[{"id":"` + hexID + `","name":"a","state":"stopped"}]}`, false, []integration.ActionTarget{{ID: hexID, Actions: []string{"start"}}}},
		{"paused, error, unknown", `{"items":[{"id":"` + hexID + `","state":"paused"},{"id":"` + hexID + `1","state":"error"},{"id":"` + hexID + `2","state":"unknown"}]}`, false, nil},
		{"bad ids", `{"items":[{"id":"zz","state":"running"},{"id":"","state":"running"},{"id":"` + hexID + `/../x","state":"running"},{"state":"stopped"}]}`, false, nil},
		{"not status data", `[1]`, false, nil},
		{"no value", ``, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var last *integration.Value
			if !tt.nilLast {
				last = &integration.Value{Data: []byte(tt.data)}
			}
			if got := Targets(last); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerb(t *testing.T) {
	tests := []struct {
		target, action, want string
		ok                   bool
	}{
		{hexID, "start", "start", true},
		{hexID, "stop", "stop", true},
		{hexID, "restart", "restart", true},
		{hexID, "pause", "", false},
		{hexID, "delete", "", false},
		{"name", "start", "", false},
		{"abc", "start", "", false},
		{hexID + "/../x", "stop", "", false},
		{"", "stop", "", false},
	}
	for _, tt := range tests {
		got, ok := Verb(tt.target, tt.action)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Verb(%q,%q) = %q,%v want %q,%v", tt.target, tt.action, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPostStatuses(t *testing.T) {
	tests := []struct {
		status int
		perm   string
		code   string
	}{
		{204, "", ""}, {304, "", ""}, {200, "", ""},
		{403, "", integration.CodeUpstreamUnauthorized},
		{403, "POST", integration.CodeMissingPermission},
		{404, "", integration.CodeUpstreamStatus},
		{500, "POST", integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		var method, path string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method, path = r.Method, r.URL.Path
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(tt.status)
		}))
		u, _ := url.Parse(srv.URL + "/p/containers/" + hexID + "/stop")
		err := Post(context.Background(), integration.Env{HTTP: srv.Client()}, u, tt.perm)
		srv.Close()
		code := ""
		var e *integration.Error
		if errors.As(err, &e) {
			code = e.Code
			if e.Permission != "" && e.Permission != tt.perm {
				t.Errorf("permission %q", e.Permission)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if code != tt.code || method != "POST" || path != "/p/containers/"+hexID+"/stop" {
			t.Errorf("status %d: code %q %s %s", tt.status, code, method, path)
		}
	}
}
