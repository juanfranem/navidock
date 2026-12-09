package downloads

import (
	"encoding/json"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestSpeed(t *testing.T) {
	for _, tt := range []struct {
		bps  float64
		want string
	}{
		{0, "0 B/s"}, {512, "512 B/s"}, {1023, "1023 B/s"}, {1024, "1.0 KiB/s"}, {1536, "1.5 KiB/s"},
		{102399, "100 KiB/s"}, {5 * 1024 * 1024, "5.0 MiB/s"}, {99.96 * 1024 * 1024, "100 MiB/s"},
		{123.4 * 1024 * 1024, "123 MiB/s"}, {3.2 * 1024 * 1024 * 1024, "3.2 GiB/s"},
		{5000 * 1024 * 1024 * 1024, "5000 GiB/s"}, {-5, "0 B/s"},
	} {
		if got := SpeedText(tt.bps); got != tt.want {
			t.Errorf("SpeedText(%v) = %q, want %q", tt.bps, got, tt.want)
		}
	}
}

func p(n int64) *int64 { return &n }

func TestRank(t *testing.T) {
	items := []Item{
		{Title: "done", State: "done", Progress: p(100)},
		{Title: "paused", State: "paused", Progress: p(90)},
		{Title: "b", State: "active", Progress: p(10)},
		{Title: "a", State: "active", Progress: p(10)},
		{Title: "fast", State: "active", Progress: p(70)},
		{Title: "queued", State: "queued", Progress: p(5)},
		{Title: "nostate"},
		{Title: "err", State: "error", Progress: p(1)},
		{Title: "warn", State: "warning"},
	}
	var got []string
	for _, it := range Rank(items, 8) {
		got = append(got, it.Title)
	}
	want := []string{"fast", "a", "b", "err", "warn", "queued", "paused", "done"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if len(items) != 9 || items[0].Title != "done" {
		t.Fatal("Rank changed its input")
	}
}

func TestPercent(t *testing.T) {
	for in, want := range map[float64]int64{0: 0, 0.004: 0, 0.005: 1, 0.5: 50, 0.999: 100, 1: 100, 1.5: 100, -1: 0} {
		if got := Percent(in); got == nil || *got != want {
			t.Errorf("Percent(%v) = %v, want %d", in, got, want)
		}
	}
}

func TestValuePassesCheck(t *testing.T) {
	v, err := Value([]Item{{Title: "x", Progress: p(3), State: "active", Subtitle: "1.0 KiB/s"}}, 2048)
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "2.0" || v.Stat.Unit != "KiB/s" || v.Stat.Label != "" {
		t.Fatalf("stat %+v", v.Stat)
	}
	got, err := integration.CheckValue("progress", true, v)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != string(v.Data) {
		t.Fatalf("CheckValue changed the data: %s vs %s", got.Data, v.Data)
	}
	empty, _ := Value(nil, 0)
	if string(empty.Data) != `{"items":[]}` {
		t.Fatalf("empty = %s", empty.Data)
	}
}

func TestLimitOf(t *testing.T) {
	for raw, want := range map[string]int{`{}`: 10, `{"limit":3}`: 3, `{"limit":50,"show":"all"}`: 50} {
		if l, _, err := LimitOf(json.RawMessage(raw)); err != nil || l != want {
			t.Errorf("%s: %d, %v", raw, l, err)
		}
	}
	for _, raw := range []string{`{"limit":51}`, `{"limit":-1}`, `[]`} {
		if _, _, err := LimitOf(json.RawMessage(raw)); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
}
