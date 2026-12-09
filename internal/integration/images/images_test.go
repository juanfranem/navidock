package images

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseEntry(t *testing.T) {
	tests := []struct {
		in       string
		registry string
		path     string
		ok       bool
	}{
		{"nginx", "hub", "library/nginx", true},
		{"docker.io/nginx", "hub", "library/nginx", true},
		{"linuxserver/jellyfin", "hub", "linuxserver/jellyfin", true},
		{"docker.io/linuxserver/jellyfin", "hub", "linuxserver/jellyfin", true},
		{"ghcr.io/home-assistant/home-assistant", "ghcr", "home-assistant/home-assistant", true},
		{"ghcr.io/a/b/c", "ghcr", "a/b/c", true},
		{"a_b/c__d", "hub", "a_b/c__d", true},
		{"a-b/c.d", "hub", "a-b/c.d", true},
		{"quay.io/x/y", "", "", false},
		{"lscr.io/x/y", "", "", false},
		{"quay.io/x", "", "", false},
		{"localhost:5000/x", "", "", false},
		{"Nginx", "", "", false},
		{"nginx:latest", "", "", false},
		{"nginx@sha256:abcd", "", "", false},
		{"a/../b", "", "", false},
		{"a//b", "", "", false},
		{"", "", "", false},
		{"/nginx", "", "", false},
		{"nginx/", "", "", false},
		{"a/b/c", "", "", false},
		{"docker.io/a/b/c", "", "", false},
		{"ghcr.io/onlyowner", "", "", false},
		{"ghcr.io/", "", "", false},
		{"-a/b", "", "", false},
		{"a/b_", "", "", false},
		{strings.Repeat("a", 256), "", "", false},
	}
	for _, tt := range tests {
		e, ok := parseEntry(tt.in)
		if ok != tt.ok || (ok && (e.registry != tt.registry || e.path != tt.path)) {
			t.Errorf("parseEntry(%q) = %+v, %v; want %s %s %v", tt.in, e, ok, tt.registry, tt.path, tt.ok)
		}
	}
	long := "ghcr.io/a/" + strings.Repeat("a", 245) // 255 bytes
	if _, ok := parseEntry(long); !ok {
		t.Error("255 bytes refused")
	}
	if _, ok := parseEntry(long + "a"); ok {
		t.Error("256 bytes accepted")
	}
}

func TestValidateOptions(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"ok", `{"images":["nginx","ghcr.io/a/b"]}`, nil},
		{"bad", `{"images":["nginx","quay.io/x/y","Foo"]}`, []string{"p.images[1]", "p.images[2]"}},
		{"not json", `[`, []string{"p"}},
	}
	for _, tt := range tests {
		got := Images{}.ValidateOptions("", json.RawMessage(tt.raw), "p")
		if len(got) != len(tt.want) {
			t.Errorf("%s: got %+v", tt.name, got)
			continue
		}
		for i, p := range got {
			if p.Path != tt.want[i] || p.Code != "invalid_format" {
				t.Errorf("%s: problem %d = %+v", tt.name, i, p)
			}
		}
	}
}
