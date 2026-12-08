package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration/builtin"
	"github.com/juanfranem/navidock/internal/plugin"
)

// checkSource stands in for the GitHub repository of a package checked with
// -check-plugin: no release is involved, so the source (and the tag, which
// is taken from manifest.version) are only checked at install.
const checkSource = "github.com/example/plugin"

// checkPlugin is -check-plugin (M9c AC7): it reads a navidock-plugin.json
// and checks it as an install on this host would, with this host's version
// and built-in ids, the source and tag aside. It prints "ok <id> <version>"
// and returns 0, or prints one "<path>: <code>" line per problem, sorted, and
// returns 1. It opens no data directory, sends no request and starts no
// server.
func checkPlugin(path, authHeader string, out, stderr io.Writer) int {
	data, err := readPackage(path)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "check-plugin:", err)
		return 1
	}
	rt := plugin.Declarative{DeniedHeaders: nonEmpty(authHeader)}
	pkg, err := plugin.Parse(data, plugin.Expect{
		Source:      checkSource,
		Version:     manifestVersion(data),
		HostVersion: version,
		BuiltinIDs:  builtinIDs(),
		Runtimes:    map[string]plugin.Runtime{plugin.RuntimeDeclarative: rt},
	})
	if err == nil {
		_, err = rt.New(pkg)
	}
	var perr *plugin.Error
	switch {
	case err == nil:
		_, _ = fmt.Fprintln(out, printable("ok "+pkg.Manifest.ID+" "+pkg.Version))
		return 0
	case errors.As(err, &perr):
		lines := make([]string, 0, len(perr.Problems))
		for _, p := range perr.Problems {
			line := p.Code
			if p.Path != "" {
				line = p.Path + ": " + p.Code
			}
			lines = append(lines, printable(line))
		}
		slices.Sort(lines)
		for _, l := range slices.Compact(lines) {
			_, _ = fmt.Fprintln(out, l)
		}
	default:
		_, _ = fmt.Fprintln(stderr, "check-plugin:", err)
	}
	return 1
}

// printable returns s, or s quoted when it holds a character that is not
// printable: a package from someone else must not send terminal escape codes.
func printable(s string) string {
	for _, r := range s {
		if !strconv.IsPrint(r) {
			return strconv.Quote(s)
		}
	}
	return s
}

// readPackage reads at most plugin.MaxSize+1 bytes of the file, so Parse
// refuses a larger one without it being read whole.
func readPackage(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a file the operator names on the command line
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, plugin.MaxSize+1))
}

// manifestVersion is the package's own manifest.version, "" if it has none:
// it stands for the release tag.
func manifestVersion(data []byte) string {
	var v struct {
		Manifest struct {
			Version string `json:"version"`
		} `json:"manifest"`
	}
	_ = json.Unmarshal(data, &v)
	return v.Manifest.Version
}

// builtinIDs are the ids of the built-in integrations, which plugins cannot
// use.
func builtinIDs() []string {
	all := builtin.All()
	ids := make([]string, 0, len(all))
	for _, in := range all {
		ids = append(ids, in.Manifest().ID)
	}
	return ids
}
