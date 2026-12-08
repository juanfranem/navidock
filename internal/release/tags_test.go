package release

import (
	"strings"
	"testing"
)

func TestParseTag(t *testing.T) {
	tests := []struct {
		tag  string
		want string // "" = refused
	}{
		{"v1.0.0", "1.0.0"},
		{"v0.0.0-dryrun.1", "0.0.0-dryrun.1"},
		{"v1.1.0-rc.1", "1.1.0-rc.1"},
		{"v10.20.30", "10.20.30"},
		{"1.0.0", ""},
		{"vv1.0.0", ""},
		{"V1.0.0", ""},
		{"v1.0", ""},
		{"v1.0.0+build.1", ""},
		{"v01.0.0", ""},
		{"v1.0.0-rc.01", ""},
		{"v1.0.0-", ""},
		{"v1.0.0 ", ""},
		{"", ""},
	}
	for _, tt := range tests {
		v, err := ParseTag(tt.tag)
		switch {
		case tt.want == "" && err == nil:
			t.Errorf("ParseTag(%q) = %s, want error", tt.tag, v)
		case tt.want != "" && (err != nil || v.String() != tt.want):
			t.Errorf("ParseTag(%q) = %s, %v; want %s", tt.tag, v, err, tt.want)
		}
	}
}

func TestImageTags(t *testing.T) {
	tests := []struct {
		name, version string
		existing      []string
		want          string
	}{
		{"first release", "1.0.0", nil, "1.0.0 1.0 1 latest"},
		{"first release, own tag listed", "1.0.0", []string{"v1.0.0"}, "1.0.0 1.0 1 latest"},
		{"next minor", "1.1.0", []string{"v1.0.0", "v1.0.1"}, "1.1.0 1.1 1 latest"},
		{"patch of an older line", "1.0.1", []string{"v1.0.0", "v1.1.0"}, "1.0.1 1.0"},
		{"older patch of the same line", "1.0.1", []string{"v1.0.0", "v1.0.2"}, "1.0.1"},
		{"older major line", "1.2.0", []string{"v1.0.0", "v2.0.0"}, "1.2.0 1.2 1"},
		{"pre-release gets only its tag", "1.1.0-rc.1", []string{"v1.0.0"}, "1.1.0-rc.1"},
		{"pre-releases do not block", "1.1.0", []string{"v1.0.0", "v1.1.1-rc.1", "v2.0.0-rc.1"}, "1.1.0 1.1 1 latest"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(ImageTags(mustParse(t, tt.version), Versions(tt.existing)), " ")
			if got != tt.want {
				t.Fatalf("ImageTags(%s, %v) = %q, want %q", tt.version, tt.existing, got, tt.want)
			}
		})
	}
}
