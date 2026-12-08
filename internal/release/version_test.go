package release

import (
	"testing"

	"github.com/juanfranem/navidock/internal/semver"
)

func mustParse(t *testing.T, s string) semver.Version {
	t.Helper()
	v, err := semver.Parse(s)
	if err != nil {
		t.Fatalf("semver.Parse(%q): %v", s, err)
	}
	return v
}

func commits(msgs ...string) []Commit {
	cs := make([]Commit, len(msgs))
	for i, m := range msgs {
		cs[i] = ParseCommit(m)
	}
	return cs
}

func TestNext(t *testing.T) {
	tests := []struct {
		name, last string
		msgs       []string
		want       string // "" = no release
	}{
		{"only chore and docs", "1.2.3", []string{"chore: deps (#1)", "docs: typo", "test: more"}, ""},
		{"non-conventional only", "1.2.3", []string{"Merge branch 'x'", "Update README"}, ""},
		{"no commits", "1.2.3", nil, ""},
		{"fix", "1.2.3", []string{"chore: a", "fix: b"}, "1.2.4"},
		{"perf", "1.2.3", []string{"perf: a"}, "1.2.4"},
		{"revert type", "1.2.3", []string{"revert: a"}, "1.2.4"},
		{"git revert", "1.2.3", []string{`Revert "feat: a"`}, "1.2.4"},
		{"feat beats fix", "1.2.3", []string{"fix: a", "feat: b", "fix: c"}, "1.3.0"},
		{"bang", "1.2.3", []string{"feat: a", "fix!: b"}, "2.0.0"},
		{"footer", "1.2.3", []string{"fix: a\n\nBREAKING CHANGE: b"}, "2.0.0"},
		{"breaking chore still major", "1.2.3", []string{"chore!: drop config v1"}, "2.0.0"},
		{"breaking in squash body ignored", "1.2.3", []string{"fix: a\n\n* feat!: inner"}, "1.2.4"},
		{"major zero: breaking bumps minor", "0.4.1", []string{"feat!: a"}, "0.5.0"},
		{"major zero: feat bumps minor", "0.4.1", []string{"feat: a"}, "0.5.0"},
		{"major zero: fix bumps patch", "0.4.1", []string{"fix: a"}, "0.4.2"},
		{"no tag yet", "0.0.0", []string{"feat: a"}, "0.1.0"},
		{"pre-release last ignored", "1.3.0-rc.1", []string{"fix: a"}, "1.3.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Next(mustParse(t, tt.last), commits(tt.msgs...))
			switch {
			case tt.want == "" && ok:
				t.Fatalf("Next = %s, want no release", got)
			case tt.want != "" && (!ok || got.String() != tt.want):
				t.Fatalf("Next = %s, %v; want %s", got, ok, tt.want)
			}
		})
	}
}

func TestLastStable(t *testing.T) {
	tests := []struct {
		name    string
		tags    []string
		want    string // "" = none
		wantTag string
	}{
		{"none", nil, "", ""},
		{"only pre-releases", []string{"v1.0.0-rc.1", "v1.0.0-rc.2"}, "", ""},
		{"greatest stable, pre-releases ignored", []string{"v1.0.0", "v1.10.0", "v1.2.0", "v2.0.0-rc.1"}, "1.10.0", "v1.10.0"},
		{"junk ignored", []string{"v1.0.0", "1.5.0", "v1.5", "v01.6.0", "vnext", "v1.4.0+meta"}, "1.0.0", "v1.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, tag, ok := LastStable(tt.tags)
			if tt.want == "" {
				if ok {
					t.Fatalf("LastStable = %s, want none", got)
				}
				return
			}
			if !ok || got.String() != tt.want || tag != tt.wantTag {
				t.Fatalf("LastStable = %s %q %v; want %s %q", got, tag, ok, tt.want, tt.wantTag)
			}
		})
	}
}
