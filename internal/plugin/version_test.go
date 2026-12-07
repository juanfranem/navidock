package plugin

import "testing"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in, want string // want "" = refused
	}{
		{"1.0.0", "1.0.0"},
		{"v1.2.3", "1.2.3"},
		{"0.0.0", "0.0.0"},
		{"10.20.30", "10.20.30"},
		{"1.0.0-alpha", "1.0.0-alpha"},
		{"1.0.0-alpha.1", "1.0.0-alpha.1"},
		{"1.0.0-0.3.7", "1.0.0-0.3.7"},
		{"1.0.0-x.7.z.92", "1.0.0-x.7.z.92"},
		{"1.0.0-x-y-z.--", "1.0.0-x-y-z.--"},
		{"v2.0.0-rc.1", "2.0.0-rc.1"},
		{"18446744073709551615.0.0", "18446744073709551615.0.0"},
		{"", ""},
		{"v", ""},
		{"V1.0.0", ""},
		{"vv1.0.0", ""},
		{"1", ""},
		{"1.0", ""},
		{"1.0.0.0", ""},
		{"01.0.0", ""},
		{"1.02.0", ""},
		{"1.0.00", ""},
		{"1.0.0-01", ""},
		{"1.0.0-alpha.01", ""},
		{"1.0.0+build", ""},
		{"1.0.0-alpha+001", ""},
		{"1.0.0-", ""},
		{"1.0.0-alpha.", ""},
		{"1.0.0-alpha..1", ""},
		{"1.0.0-al_pha", ""},
		{"-1.0.0", ""},
		{"1.-1.0", ""},
		{"+1.0.0", ""},
		{"1.0.0 ", ""},
		{" 1.0.0", ""},
		{"a.b.c", ""},
		{"18446744073709551616.0.0", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			v, err := ParseVersion(tt.in)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("ParseVersion(%q) = %v, want error", tt.in, v)
				}
				return
			}
			if err != nil || v.String() != tt.want {
				t.Fatalf("ParseVersion(%q) = %v, %v; want %s", tt.in, v, err, tt.want)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	// Each list is in ascending precedence (semver.org §11).
	chains := [][]string{
		{"1.0.0", "2.0.0", "2.1.0", "2.1.1"},
		{"1.0.0-alpha", "1.0.0"},
		{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
			"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0"},
		{"0.9.9", "1.0.0-0", "1.0.0-1", "1.0.0-9", "1.0.0-10", "1.0.0-a", "1.0.0"},
		{"1.0.0-99999999999999999999", "1.0.0-100000000000000000000", "1.0.0--"},
		{"9.9.9", "10.0.0"},
	}
	for _, chain := range chains {
		vs := make([]Version, len(chain))
		for i, s := range chain {
			v, err := ParseVersion(s)
			if err != nil {
				t.Fatal(err)
			}
			vs[i] = v
		}
		for i := range vs {
			for j := range vs {
				want := 0
				if i < j {
					want = -1
				} else if i > j {
					want = 1
				}
				if got := Compare(vs[i], vs[j]); got != want {
					t.Errorf("Compare(%s, %s) = %d, want %d", chain[i], chain[j], got, want)
				}
			}
		}
	}
	a, _ := ParseVersion("v1.2.3")
	b, _ := ParseVersion("1.2.3")
	if Compare(a, b) != 0 {
		t.Error("leading v changes precedence")
	}
}
