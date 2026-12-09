package images

import (
	"math/rand"
	"testing"
	"time"
)

func names(ns ...string) []tag {
	out := make([]tag, len(ns))
	for i, n := range ns {
		out[i] = tag{name: n}
	}
	return out
}

func TestNewest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		tags []tag
		want string // "" = none
	}{
		{"plain semver", names("1.2.3", "1.10.0", "1.9.9", "latest"), "1.10.0"},
		{"v prefix", names("v1.2.3", "v1.3.0", "v1.2.9"), "v1.3.0"},
		{"plain over variant", names("1.27.3-alpine", "1.27.3", "1.27.2"), "1.27.3"},
		{"variant of newer wins", names("1.28.0-alpine", "1.27.3"), "1.28.0-alpine"},
		{"linuxserver build number", names("4.0.11.2680-ls99", "4.0.11.2680-ls263", "4.0.10.2544-ls300", "latest"), "4.0.11.2680-ls263"},
		{"linuxserver ubuntu", names("10.10.2ubu2404-ls44", "10.10.3ubu2404-ls45", "10.10.3ubu2404-ls9"), "10.10.3ubu2404-ls45"},
		{"rc skipped", names("1.28.0-rc1", "1.27.3"), "1.27.3"},
		{"beta skipped", names("2.0.0-beta.2", "1.9.0"), "1.9.0"},
		{"pep440 skipped", names("3.14.0a3", "3.14.0b1", "3.13.1"), "3.13.1"},
		{"nightly suffix skipped", names("1.5.0-nightly", "1.4.0"), "1.4.0"},
		{"nightly not a version", names("nightly", "1.4.0"), "1.4.0"},
		{"alpine3 is a variant", names("1.0.0-alpine3.20"), "1.0.0-alpine3.20"},
		{"non versions ignored", names("latest", "sha-1a2b3c", "pr-1234", "main", "edge"), ""},
		{"date loses to dotted", names("20241201", "1.2.3", "20250101"), "1.2.3"},
		{"single numbers only", names("20241201", "20250101", "latest"), "20250101"},
		{"missing component is zero", names("2.0", "1.9.9"), "2.0"},
		{"more components first", names("1.2", "1.2.0"), "1.2.0"},
		{"v and plain tie by name", names("v1.2.3", "1.2.3"), "v1.2.3"},
		{"only prereleases", names("1.0.0-rc1", "latest"), ""},
		{"empty", nil, ""},
		{"too many digits", names("12345678901234"), ""},
		{"bad suffix", names("1.2.3-", "1.2.3~x"), ""},
		{"hub push time breaks ties", []tag{
			{name: "1.2.3-alpine", pushed: t0}, {name: "1.2.3-slim", pushed: t0.Add(time.Hour)}}, "1.2.3-slim"},
		{"push time after suffix presence", []tag{
			{name: "1.2.3", pushed: t0}, {name: "1.2.3-slim", pushed: t0.Add(time.Hour)}}, "1.2.3"},
		{"no push time falls to suffix", names("1.2.3-ls9", "1.2.3-ls10"), "1.2.3-ls10"},
	}
	for _, tt := range tests {
		got, ok := newest(tt.tags)
		if tt.want == "" {
			if ok {
				t.Errorf("%s: got %q, want none", tt.name, got.name)
			}
			continue
		}
		if !ok || got.name != tt.want {
			t.Errorf("%s: got %q (%v), want %q", tt.name, got.name, ok, tt.want)
		}
	}
}

func TestNewestIgnoresOrder(t *testing.T) {
	in := names("1.2.3", "v1.2.3", "1.2.3-ls1", "1.2.3-ls2", "1.2.3-alpine", "1.2", "latest", "2", "1.2.3.0")
	want, _ := newest(in)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 50; i++ {
		rng.Shuffle(len(in), func(a, b int) { in[a], in[b] = in[b], in[a] })
		if got, _ := newest(in); got.name != want.name {
			t.Fatalf("order changed the result: %q vs %q", got.name, want.name)
		}
	}
}
