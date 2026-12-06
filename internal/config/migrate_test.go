package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const v1File = `{"version":1,"boards":[{"id":"b","slug":"home","title":"Home","sections":[{"id":"s","title":"","span":1,"cards":[` +
	`{"id":"c","type":"link","w":1,"h":1,"options":{"label":"A","url":"https://a.lan"}}]}]}]}`

func TestDecodeVersions(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		code    string
		version int
	}{
		{"v1 is migrated", `{"version":1,"boards":[]}`, "", CurrentVersion},
		{"current", `{"version":2,"boards":[]}`, "", CurrentVersion},
		{"newer", `{"version":3,"boards":[]}`, CodeUnsupportedVersion, 0},
		{"zero", `{"version":0,"boards":[]}`, CodeUnsupportedVersion, 0},
		{"missing", `{"boards":[]}`, CodeUnsupportedVersion, 0},
	}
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

func TestLoadMigratesV1File(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte(v1File), 0o600); err != nil {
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
	bak, err := os.ReadFile(filepath.Join(dir, "config.v1.bak"))
	if err != nil || string(bak) != v1File {
		t.Errorf("config.v1.bak = %q, %v; want the original file", bak, err)
	}
}

func TestLoadCurrentVersionMakesNoVersionBackup(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err != nil { // creates a fresh v2 file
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
