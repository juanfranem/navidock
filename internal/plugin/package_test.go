package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// fakeRuntime records what Parse hands it and returns fixed problems.
type fakeRuntime struct {
	problems []Problem
	calls    int
	perms    json.RawMessage
	cards    map[string]json.RawMessage
	manifest integration.Manifest
}

func (*fakeRuntime) Name() string { return "fake" }

func (f *fakeRuntime) Check(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest) []Problem {
	f.calls++
	f.perms, f.cards, f.manifest = perms, cards, m
	return f.problems
}

func readPackage(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "packages", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func expectFor(rt Runtime) Expect {
	return Expect{
		Source:      "https://github.com/acme/navidock-weather",
		Version:     "v1.2.0",
		HostVersion: "1.5.0",
		BuiltinIDs:  []string{"news"},
		Runtimes:    map[string]Runtime{"fake": rt},
	}
}

// problemsOf returns the problems of a Parse error, failing on other errors.
func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	if err == nil {
		return nil
	}
	var perr *Error
	if !errors.As(err, &perr) {
		t.Fatalf("error %v is not a *plugin.Error", err)
	}
	return perr.Problems
}

func TestParseEnvelope(t *testing.T) {
	tests := []struct {
		file   string
		data   []byte // instead of file
		expect func(e *Expect)
		want   []Problem // nil = valid
	}{
		{file: "valid.json"},
		{file: "minimal.json"},
		{data: append(append([]byte(`{"format":1,"x":"`), bytes.Repeat([]byte("a"), MaxSize)...), `"}`...),
			want: []Problem{{Code: "too_large"}}},
		{file: "truncated.json", want: []Problem{{Code: "invalid_json"}}},
		{data: []byte(`null`), want: []Problem{{Code: "invalid_json"}}},
		{data: []byte(`[1]`), want: []Problem{{Code: "invalid_json"}}},
		{file: "runtime-number.json", want: []Problem{{Path: "runtime", Code: "invalid_json"}}},
		{file: "format-2.json", want: []Problem{{Path: "format", Code: "unsupported_format"}}},
		{file: "format-missing.json", want: []Problem{{Path: "format", Code: "unsupported_format"}}},
		{file: "unknown-key.json", want: []Problem{{Path: "homepage", Code: "unknown_field"}}},
		{file: "version-mismatch.json", want: []Problem{{Path: "manifest.version", Code: "version_mismatch"}}},
		{file: "minimal.json", expect: func(e *Expect) { e.Version = "1.3.0" },
			want: []Problem{{Path: "manifest.version", Code: "version_mismatch"}}},
		{file: "contract-2.json", want: []Problem{{Path: "manifest.contract", Code: "unsupported_contract"}}},
		{file: "min-host-2.json", want: []Problem{{Path: "minHost", Code: "host_too_old"}}},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "2.0.0" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "v2.1.0" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "2.0.0-rc.1" },
			want: []Problem{{Path: "minHost", Code: "host_too_old"}}},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "dev" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "" }},
		{file: "min-host-invalid.json", want: []Problem{{Path: "minHost", Code: "invalid_format"}}},
		{file: "runtime-wasm.json", want: []Problem{{Path: "runtime", Code: "unsupported_runtime"}}},
		{file: "minimal.json", expect: func(e *Expect) { e.Runtimes = nil },
			want: []Problem{{Path: "runtime", Code: "unsupported_runtime"}}},
	}
	for _, tt := range tests {
		name := tt.file
		if name == "" {
			name = string(tt.data[:min(len(tt.data), 12)])
		}
		t.Run(name, func(t *testing.T) {
			data := tt.data
			if data == nil {
				data = readPackage(t, tt.file)
			}
			e := expectFor(&fakeRuntime{})
			if tt.expect != nil {
				tt.expect(&e)
			}
			_, err := Parse(data, e)
			if got := problemsOf(t, err); !slices.Equal(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}
