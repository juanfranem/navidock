package semver

import "testing"

// The full grammar and precedence tables live in internal/plugin's
// version_test.go, which goes through this package; this covers the
// difference: Parse takes no "v" prefix.
func TestParseRefusesPrefix(t *testing.T) {
	tests := []struct {
		in string
		ok bool
	}{
		{"1.2.3", true},
		{"1.2.3-rc.1", true},
		{"v1.2.3", false},
		{"1.2.3+build", false},
		{"01.2.3", false},
	}
	for _, tt := range tests {
		v, err := Parse(tt.in)
		if (err == nil) != tt.ok {
			t.Errorf("Parse(%q) = %v, %v; ok want %v", tt.in, v, err, tt.ok)
		}
		if tt.ok && v.String() != tt.in {
			t.Errorf("Parse(%q).String() = %q", tt.in, v.String())
		}
	}
}
