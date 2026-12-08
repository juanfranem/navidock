package release

import "testing"

func TestParseCommit(t *testing.T) {
	tests := []struct {
		name, msg string
		want      Commit
	}{
		{"feat with PR", "feat: M6e live camera view (#85)",
			Commit{Conventional: true, Type: "feat", Description: "M6e live camera view", PR: 85}},
		{"scope", "fix(auth): x",
			Commit{Conventional: true, Type: "fix", Scope: "auth", Description: "x"}},
		{"bang", "feat!: y",
			Commit{Conventional: true, Type: "feat", Breaking: true, Description: "y"}},
		{"scope and bang", "refactor(api)!: z (#7)",
			Commit{Conventional: true, Type: "refactor", Scope: "api", Breaking: true, Description: "z", PR: 7}},
		{"breaking footer", "feat: a (#3)\n\nLonger body.\n\nBREAKING CHANGE: config v2 only",
			Commit{Conventional: true, Type: "feat", Breaking: true, Description: "a", PR: 3}},
		{"breaking-change footer", "fix: b\n\nBREAKING-CHANGE: flag removed\n",
			Commit{Conventional: true, Type: "fix", Breaking: true, Description: "b"}},
		{"CRLF", "fix: c\r\n\r\nBREAKING CHANGE: d\r\n",
			Commit{Conventional: true, Type: "fix", Breaking: true, Description: "c"}},
		{"squash body lists other commits", "fix: d (#9)\n\n* feat!: inner breaking\n* feat: inner feature\n\nCo-authored-by: x <x@example.com>",
			Commit{Conventional: true, Type: "fix", Description: "d", PR: 9}},
		{"footer must start the line", "fix: e\n\n* mentions BREAKING CHANGE: in a list",
			Commit{Conventional: true, Type: "fix", Description: "e"}},
		{"git revert", "Revert \"feat: x\" (#12)\n\nThis reverts commit abc.",
			Commit{Conventional: true, Type: "revert", Description: "Revert \"feat: x\"", PR: 12}},
		{"revert type", "revert: x",
			Commit{Conventional: true, Type: "revert", Description: "x"}},
		{"merge commit", "Merge pull request #5 from a/b\n\nfeat: hidden",
			Commit{Description: "Merge pull request #5 from a/b"}},
		{"merge branch", "Merge branch 'main' into x",
			Commit{Description: "Merge branch 'main' into x"}},
		{"free text", "Update README.md",
			Commit{Description: "Update README.md"}},
		{"uppercase type", "Feat: x",
			Commit{Description: "Feat: x"}},
		{"no space after colon", "feat:x",
			Commit{Description: "feat:x"}},
		{"PR not at the end", "fix: see (#12) later",
			Commit{Conventional: true, Type: "fix", Description: "see (#12) later"}},
		{"leading newline", "\nchore: deps (#4)",
			Commit{Conventional: true, Type: "chore", Description: "deps", PR: 4}},
		{"non-conventional with breaking footer", "Update\n\nBREAKING CHANGE: x",
			Commit{Description: "Update"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseCommit(tt.msg); got != tt.want {
				t.Fatalf("ParseCommit(%q)\n got %+v\nwant %+v", tt.msg, got, tt.want)
			}
		})
	}
}

func TestParseLog(t *testing.T) {
	out := "aaa\x1ffeat: one (#2)\n\nbody\n\x1e\nbbb\x1ffix(x): two\n\x1e\n"
	got := ParseLog(out)
	if len(got) != 2 {
		t.Fatalf("ParseLog = %d commits, want 2: %+v", len(got), got)
	}
	if got[0].Hash != "aaa" || got[0].Type != "feat" || got[0].PR != 2 {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Hash != "bbb" || got[1].Scope != "x" {
		t.Errorf("second = %+v", got[1])
	}
	if n := len(ParseLog("")); n != 0 {
		t.Errorf("ParseLog(\"\") = %d commits", n)
	}
}
