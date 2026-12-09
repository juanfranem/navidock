package dockerapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// AC1: every State, (unhealthy), names with and without a slash, a bad Id,
// sorting and show: running.
func TestRowsStates(t *testing.T) {
	rows, running, total, err := Rows(fixture(t, "containers-all.json"), "all")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var order []string
	for _, r := range rows {
		got[r.Name] = r.State
		order = append(order, r.Name)
	}
	want := map[string]string{
		"authelia":     "running",
		"Bookstack":    "warning", // running but unhealthy
		"cadvisor":     "paused",
		"db-1":         "warning", // restarting
		"gitea":        "stopped", // exited
		"homepage":     "stopped", // created
		"nginx":        "running", // no leading slash
		"old-proxy":    "error",   // dead
		"purger":       "unknown", // removing: no Start button
		"mystery":      "unknown",
		"abcdef012345": "running", // no names: first 12 characters of the Id
	}
	for n, s := range want {
		if got[n] != s {
			t.Errorf("%s = %q, want %q", n, got[n], s)
		}
	}
	if len(rows) != len(want) {
		t.Errorf("rows = %v, want %d (the bad Id is skipped)", order, len(want))
	}
	if running != 4 || total != len(want) {
		t.Errorf("running/total = %d/%d, want 4/%d", running, total, len(want))
	}
	for i := 1; i < len(order); i++ {
		if strings.ToLower(order[i-1]) > strings.ToLower(order[i]) {
			t.Errorf("not sorted: %v", order)
			break
		}
	}
	for _, r := range rows {
		if !integration.StatusIDPattern.MatchString(r.ID) {
			t.Errorf("%s: id %q", r.Name, r.ID)
		}
	}
}

func TestRowsShowRunning(t *testing.T) {
	rows, running, total, err := Rows(fixture(t, "containers-all.json"), ShowRunning)
	if err != nil {
		t.Fatal(err)
	}
	// Unhealthy ones stay: their upstream State is running.
	names := []string{}
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if got := strings.Join(names, ","); got != "abcdef012345,authelia,Bookstack,nginx" {
		t.Errorf("rows = %s", got)
	}
	if running != 4 || total != 11 {
		t.Errorf("running/total = %d/%d, want 4/11 (counted before show)", running, total)
	}
}

func TestRowsCutAt50(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < 70; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"Id":"%064x","Names":["/c%02d"],"State":"running","Status":"Up"}`, i, i)
	}
	b.WriteString("]")
	rows, running, total, err := Rows([]byte(b.String()), "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != MaxRows || running != 70 || total != 70 {
		t.Errorf("rows %d, running/total %d/%d, want 50 and 70/70", len(rows), running, total)
	}
	if rows[0].Name != "c00" || rows[49].Name != "c49" {
		t.Errorf("cut keeps the first by name: %s .. %s", rows[0].Name, rows[49].Name)
	}
}

func TestRowsInvalid(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":   "<html>login</html>",
		"an object":  `{"message":"x"}`,
		"null":       `null`,
		"wrong type": `[1,2]`,
		"empty":      ``,
	} {
		if _, _, _, err := Rows([]byte(body), "all"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	rows, running, total, err := Rows([]byte(`[]`), "all")
	if err != nil || rows == nil || len(rows) != 0 || running != 0 || total != 0 {
		t.Errorf("empty array: %v %d %d %v", rows, running, total, err)
	}
}

func TestIDMustBeHex(t *testing.T) {
	for id, ok := range map[string]bool{
		"abcdef012345":          true,
		"ABCDEF012345":          true,
		"abcdef01234":           false, // 11
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
		"abcdef01234g":          false,
		"../../etc/passwd":      false,
		"abcdef012345/../x":     false,
		"":                      false,
	} {
		rows, _, _, err := Rows([]byte(`[{"Id":"`+id+`","Names":["/x"],"State":"running"}]`), "all")
		if err != nil {
			t.Fatal(err)
		}
		if (len(rows) == 1) != ok {
			t.Errorf("id %q: kept = %v, want %v", id, len(rows) == 1, ok)
		}
	}
}
