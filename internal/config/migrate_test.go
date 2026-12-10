package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const v1File = `{"version":1,"boards":[{"id":"b","slug":"home","title":"Home","sections":[{"id":"s","title":"","span":1,"cards":[` +
	`{"id":"c","type":"link","w":1,"h":1,"options":{"label":"A","url":"https://a.lan"}}]}]}]}`

func TestDecodeVersions(t *testing.T) {
	type test struct {
		name    string
		in      string
		code    string
		version int
	}
	var tests []test
	for v := 1; v < CurrentVersion; v++ {
		tests = append(tests, test{fmt.Sprintf("v%d is migrated", v), fmt.Sprintf(`{"version":%d,"boards":[]}`, v), "", CurrentVersion})
	}
	tests = append(tests,
		test{"current", fmt.Sprintf(`{"version":%d,"boards":[]}`, CurrentVersion), "", CurrentVersion},
		test{"newer", fmt.Sprintf(`{"version":%d,"boards":[]}`, CurrentVersion+1), CodeUnsupportedVersion, 0},
		test{"zero", `{"version":0,"boards":[]}`, CodeUnsupportedVersion, 0},
		test{"missing", `{"boards":[]}`, CodeUnsupportedVersion, 0},
	)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Decode(strings.NewReader(tt.in))
			var de *DecodeError
			switch {
			case tt.code == "" && err != nil:
				t.Fatalf("unexpected error %v", err)
			case tt.code != "" && (!errors.As(err, &de) || de.Code != tt.code):
				t.Fatalf("got %v, want code %s", err, tt.code)
			case tt.code == "" && doc.Version != tt.version:
				t.Fatalf("version %d, want %d", doc.Version, tt.version)
			}
		})
	}
}

func TestLoadMigratesOlderFiles(t *testing.T) {
	for v := 1; v < CurrentVersion; v++ {
		t.Run(fmt.Sprintf("v%d", v), func(t *testing.T) {
			file := strings.Replace(v1File, `"version":1`, fmt.Sprintf(`"version":%d`, v), 1)
			dir := t.TempDir()
			path := filepath.Join(dir, FileName)
			if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := s.Get()
			var got Document
			if err := json.Unmarshal(body, &got); err != nil || got.Version != CurrentVersion {
				t.Fatalf("served version %d (%v), want %d", got.Version, err, CurrentVersion)
			}
			onDisk, _ := os.ReadFile(path)
			if !bytes.Equal(onDisk, body) {
				t.Errorf("config.json was not rewritten as v%d", CurrentVersion)
			}
			name := fmt.Sprintf("config.v%d.bak", v)
			bak, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || string(bak) != file {
				t.Errorf("%s = %q, %v; want the original file", name, bak, err)
			}
		})
	}
}

func TestLoadCurrentVersionMakesNoVersionBackup(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err != nil { // creates a fresh current-version file
		t.Fatal(err)
	}
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "config.v*.bak"))
	if len(matches) != 0 {
		t.Errorf("unexpected backups %v", matches)
	}
}

func TestLinkStatusOptionsRoundTrip(t *testing.T) {
	raw := `{"label":"A","url":"https://a.lan","status":true,"insecureTls":true}`
	if p := validateLink(json.RawMessage(raw), "o"); len(p) != 0 {
		t.Fatalf("problems %v", p)
	}
	out, err := canonicalLink(json.RawMessage(raw))
	if err != nil || string(out) != raw {
		t.Fatalf("canonical = %s, %v", out, err)
	}
	// Defaults (false) are omitted, so v1 cards stay byte-for-byte the same.
	out, _ = canonicalLink(json.RawMessage(`{"label":"A","url":"https://a.lan","status":false}`))
	if string(out) != `{"label":"A","url":"https://a.lan"}` {
		t.Fatalf("canonical = %s", out)
	}
	lo, ok := Card{Type: "link", Options: json.RawMessage(raw)}.Link()
	if !ok || !lo.Status || !lo.InsecureTLS || lo.URL != "https://a.lan" {
		t.Fatalf("Link() = %+v, %v", lo, ok)
	}
}

func TestSettings(t *testing.T) {
	doc, err := Decode(strings.NewReader(`{"version":3,"settings":{"blockRemoteIcons":true},"boards":[]}`))
	if err != nil || !doc.Settings.BlockRemoteIcons {
		t.Fatalf("decode: %+v, %v", doc.Settings, err)
	}
	body, err := marshal(doc, integrationTypes{})
	if err != nil || !strings.Contains(string(body), `"blockRemoteIcons": true`) {
		t.Fatalf("marshal = %s, %v", body, err)
	}

	var de *DecodeError
	_, err = Decode(strings.NewReader(`{"version":3,"settings":{"nope":1},"boards":[]}`))
	if !errors.As(err, &de) || de.Code != CodeUnknownField || de.Field != "nope" {
		t.Fatalf("unknown setting: %v", err)
	}

	// Default settings are left out, so older documents keep their shape.
	for _, in := range []string{`{"version":3,"settings":{},"boards":[]}`, `{"version":2,"boards":[]}`} {
		doc, err := Decode(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := marshal(doc, integrationTypes{})
		if strings.Contains(string(body), "settings") {
			t.Errorf("%s: canonical form has settings: %s", in, body)
		}
	}
}

// v17 only adds the words glass, aurora and dots (M22b, ADR 0089): a v16
// document comes out unchanged except for its version.
func TestMigrationV16ToV17LeavesDocumentUnchanged(t *testing.T) {
	const in = `{"version":16,"settings":{"theme":{"style":{"cards":"raised"}}},` + `"boards":[]}`
	doc, err := Decode(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != CurrentVersion {
		t.Fatalf("version %d, want %d", doc.Version, CurrentVersion)
	}
	doc.Version = 16
	got, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != in {
		t.Fatalf("got %s, want %s", got, in)
	}
}
