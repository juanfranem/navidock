package docscheck_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// M14f AC5: NaviDock never reaches the Docker socket (ADR 0061 Q12 = B). The
// Docker integration talks to a socket proxy by URL; nothing mounts the
// socket into NaviDock's container and no code opens a Unix socket.

var (
	fence       = regexp.MustCompile("(?ms)^([ \t]*)```[ \t]*([A-Za-z0-9_-]*)[^\n]*\n(.*?)^[ \t]*```[ \t]*$")
	serviceKey  = regexp.MustCompile(`^( +)([A-Za-z0-9_.-]+):\s*$`)
	imageLine   = regexp.MustCompile(`^\s*image:\s*(\S+)`)
	runMount    = regexp.MustCompile(`(^|[\s"'=:-])/(var/)?run(/|:|\s|"|'|$)`)
	dockerHost  = regexp.MustCompile(`DOCKER_HOST`)
	hostNetwork = regexp.MustCompile(`(?m)^\s*network_mode:\s*["']?host`)
)

// fences returns the language and the dedented text of every fenced block,
// indented fences (inside a list or an admonition) included.
func fences(text string) (langs, bodies []string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, m := range fence.FindAllStringSubmatch(text, -1) {
		var out []string
		for _, l := range strings.Split(m[3], "\n") {
			out = append(out, strings.TrimPrefix(l, m[1]))
		}
		langs = append(langs, strings.ToLower(m[2]))
		bodies = append(bodies, strings.Join(out, "\n"))
	}
	return langs, bodies
}

// naviDockServiceProblems lists what a NaviDock service block must not have:
// the Docker socket, a mount of /var/run or /run (which holds it), or a
// DOCKER_HOST variable.
func naviDockServiceProblems(name, block string) []string {
	var out []string
	for _, l := range strings.Split(block, "\n") {
		code := strings.SplitN(l, "#", 2)[0]
		switch {
		case strings.Contains(code, "docker.sock"):
			out = append(out, "the NaviDock service "+name+" mounts docker.sock: "+strings.TrimSpace(l))
		case runMount.MatchString(code):
			out = append(out, "the NaviDock service "+name+" mounts /var/run or /run: "+strings.TrimSpace(l))
		case dockerHost.MatchString(code):
			out = append(out, "the NaviDock service "+name+" sets DOCKER_HOST: "+strings.TrimSpace(l))
		}
	}
	return out
}

// proxyServiceProblems lists what the proxy block of the docker page must not
// have: a published port or the host network.
func proxyServiceProblems(block string) []string {
	var out []string
	if strings.Contains(block, "ports:") {
		out = append(out, "the proxy is published to the host")
	}
	if hostNetwork.MatchString(block) {
		out = append(out, "the proxy uses network_mode: host")
	}
	return out
}

// composeServices splits the `services:` block of a compose document into
// service name → its text. Indentation decides: the first key under
// `services:` sets the level.
func composeServices(doc string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	in, level := false, 0
	name := ""
	for _, l := range lines {
		if !in {
			if strings.TrimRight(l, " \t") == "services:" {
				in = true
			}
			continue
		}
		trimmed := strings.TrimSpace(l)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if name != "" {
				out[name] += l + "\n"
			}
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " "))
		if indent == 0 {
			in, name = false, ""
			continue
		}
		if m := serviceKey.FindStringSubmatch(l); m != nil && (level == 0 || len(m[1]) == level) {
			level, name = len(m[1]), m[2]
			out[name] = ""
			continue
		}
		if name != "" {
			out[name] += l + "\n"
		}
	}
	return out
}

func isNaviDockService(name, block string) bool {
	if strings.Contains(strings.ToLower(name), "navidock") {
		return true
	}
	for _, l := range strings.Split(block, "\n") {
		if m := imageLine.FindStringSubmatch(l); m != nil && strings.Contains(strings.ToLower(m[1]), "navidock") {
			return true
		}
	}
	return false
}

// socketProblems lists what is wrong with the Docker socket in the snippets
// of one document: a NaviDock service that mounts it, or a `docker run` of
// the NaviDock image that does. Any other service may mount it, read-only.
func socketProblems(file, text string, yamlWhole bool) []string {
	var problems []string
	check := func(snippet, lang string) {
		for name, block := range composeServices(snippet) {
			if isNaviDockService(name, block) {
				for _, p := range naviDockServiceProblems(name, block) {
					problems = append(problems, file+": "+p)
				}
				continue
			}
			if !strings.Contains(block, "docker.sock") {
				continue
			}
			for _, l := range strings.Split(block, "\n") {
				if strings.Contains(l, "docker.sock") && !strings.HasSuffix(strings.TrimSpace(strings.SplitN(l, "#", 2)[0]), ":ro") {
					problems = append(problems, file+": service "+name+" mounts docker.sock without :ro: "+strings.TrimSpace(l))
				}
			}
		}
		if lang != "yaml" && lang != "yml" && strings.Contains(snippet, "docker.sock") &&
			strings.Contains(strings.ToLower(snippet), "juanfranem/navidock") {
			problems = append(problems, file+": a command runs the NaviDock image with docker.sock")
		}
	}
	if yamlWhole {
		check(text, "yaml")
		return problems
	}
	langs, bodies := fences(text)
	for i := range bodies {
		check(bodies[i], langs[i])
	}
	return problems
}

func TestSocketProblems(t *testing.T) {
	bad := "```yaml\nservices:\n  navidock:\n    image: ghcr.io/juanfranem/navidock:1\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro\n```\n"
	if got := socketProblems("x.md", bad, false); len(got) != 1 {
		t.Errorf("navidock service: %q", got)
	}
	renamed := "```yaml\nservices:\n  dash:\n    image: ghcr.io/juanfranem/navidock:1\n    volumes:\n      - /var/run/docker.sock:/s\n```\n"
	if got := socketProblems("x.md", renamed, false); len(got) != 1 {
		t.Errorf("renamed navidock service: %q", got)
	}
	rw := "services:\n  proxy:\n    image: tecnativa/docker-socket-proxy\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n"
	if got := socketProblems("x.yml", rw, true); len(got) != 1 {
		t.Errorf("proxy without :ro: %q", got)
	}
	run := "```bash\ndocker run -v /var/run/docker.sock:/var/run/docker.sock ghcr.io/juanfranem/navidock:1\n```\n"
	if got := socketProblems("x.md", run, false); len(got) != 1 {
		t.Errorf("docker run: %q", got)
	}
	navi := "```yaml\nservices:\n  navidock:\n    image: ghcr.io/juanfranem/navidock:1\n"
	for name, extra := range map[string]string{
		"/var/run mount": "    volumes:\n      - /var/run:/host-run\n",
		"/run mount":     "    volumes:\n      - /run:/host-run:ro\n",
		"DOCKER_HOST":    "    environment:\n      DOCKER_HOST: tcp://docker-proxy:2375\n",
		"DOCKER_HOST -":  "    environment:\n      - DOCKER_HOST=unix:///x\n",
	} {
		if got := socketProblems("x.md", navi+extra+"```\n", false); len(got) != 1 {
			t.Errorf("%s: %q", name, got)
		}
	}
	// An indented fence (in a list or an admonition) is parsed too.
	indented := "!!! note\n    ```yaml\n    services:\n      navidock:\n        image: ghcr.io/juanfranem/navidock:1\n        volumes:\n          - /var/run/docker.sock:/s\n    ```\n"
	if got := socketProblems("x.md", indented, false); len(got) != 1 {
		t.Errorf("indented fence: %q", got)
	}
	if _, bodies := fences(indented); len(bodies) != 1 || !strings.HasPrefix(bodies[0], "services:\n  navidock:") {
		t.Errorf("fences did not dedent: %q", bodies)
	}
	if got := proxyServiceProblems("    image: p\n    network_mode: host\n"); len(got) != 1 {
		t.Errorf("host network: %q", got)
	}
	if got := proxyServiceProblems("    image: p\n    ports:\n      - \"2375:2375\"\n"); len(got) != 1 {
		t.Errorf("published port: %q", got)
	}
	if got := proxyServiceProblems("    image: p\n    networks:\n      - socket\n"); len(got) != 0 {
		t.Errorf("good proxy: %q", got)
	}
	good := "```yaml\nservices:\n  navidock:\n    image: ghcr.io/juanfranem/navidock:1\n    environment:\n      A: b\n  docker-proxy:\n    image: tecnativa/docker-socket-proxy\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro   # read-only\n```\n"
	if got := socketProblems("x.md", good, false); len(got) != 0 {
		t.Errorf("good: %q", got)
	}
}

// TestNoDockerSocketForNaviDock: the Dockerfile, every compose file and every
// Markdown snippet under docs/, the README and the examples.
func TestNoDockerSocketForNaviDock(t *testing.T) {
	root := repoRoot(t)
	var files []string
	for _, dir := range []string{"docs", "examples", "deploy", "."} {
		base := filepath.Join(root, dir)
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case "node_modules", ".git", ".venv-docs", "site", "worktrees", ".claude":
					return fs.SkipDir
				}
				if dir == "." && p != base {
					return fs.SkipDir // the top level only
				}
				return nil
			}
			name := d.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if strings.HasPrefix(name, "Dockerfile") || ext == ".yml" || ext == ".yaml" || ext == ".md" {
				files = append(files, p)
			}
			return nil
		})
	}
	seen := map[string]bool{}
	for _, f := range files {
		if seen[f] {
			continue
		}
		seen[f] = true
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, f)
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(f))
		switch {
		case strings.HasPrefix(filepath.Base(f), "Dockerfile"):
			if strings.Contains(string(b), "docker.sock") {
				t.Errorf("%s mentions docker.sock", rel)
			}
		case ext == ".md":
			for _, p := range socketProblems(rel, string(b), false) {
				t.Error(p)
			}
		default:
			for _, p := range socketProblems(rel, string(b), true) {
				t.Error(p)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("no file was checked")
	}
}

var (
	// A network name "unix" in an interpreted or a raw string, the Unix and
	// named-pipe APIs, and a Windows pipe path as written in either kind of
	// string (\\.\pipe or \\\\.\\pipe).
	unixDial = regexp.MustCompile("[\"`]unix(gram|packet)?[\"`]|[\"`]npipe[\"`]|" +
		`DialUnix|ListenUnix|ResolveUnixAddr|\bUnixAddr\b|\bUnixConn\b|\bUnixListener\b|AF_UNIX|DialPipe|ListenPipe|unix://|npipe://|` +
		`\\\\\.\\pipe|\\\\\\\\\.\\\\pipe`)
	socketInCode = regexp.MustCompile(`docker\.sock|docker_engine`)

	// forbiddenModules would give NaviDock a Docker client or a pipe dialer.
	forbiddenModules = []string{"github.com/docker/", "github.com/moby/", "github.com/Microsoft/go-winio"}
)

// socketInGoLine says whether a line of Go code (not a comment) opens or
// names a socket.
func socketInGoLine(code string) bool {
	code = strings.TrimSpace(code)
	return !strings.HasPrefix(code, "//") && (unixDial.MatchString(code) || socketInCode.MatchString(code))
}

func TestSocketInGoLine(t *testing.T) {
	for _, l := range []string{
		`c, err := net.Dial("unix", "/x")`, "net.Dial(`unix`, p)", `net.Dial("unixgram", p)`, `d.DialContext(ctx, "unixpacket", p)`,
		`var f = syscall.AF_UNIX`, `var c *net.UnixConn`, `winio.DialPipe(p, nil)`, `p := "\\\\.\\pipe\\docker_engine"`,
		"p := `\\\\.\\pipe\\x`", `u := "unix:///var/run/docker.sock"`, `const s = "/var/run/docker.sock"`, `l := net.ListenUnix("unix", a)`,
	} {
		if !socketInGoLine(l) {
			t.Errorf("not caught: %s", l)
		}
	}
	for _, l := range []string{`// net.Dial("unix", p) is never used`, `x := "unixtime"`, `return nil`} {
		if socketInGoLine(l) {
			t.Errorf("false positive: %s", l)
		}
	}
}

// TestNoDockerModules: go.mod has no Docker client, moby or pipe module.
func TestNoDockerModules(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range forbiddenModules {
		if strings.Contains(string(b), m) {
			t.Errorf("go.mod requires %s", m)
		}
	}
}

// TestNoUnixSocketInCode: no Go file of NaviDock (tests aside) opens a Unix
// socket or a named pipe, and none names the Docker socket outside a comment.
func TestNoUnixSocketInCode(t *testing.T) {
	root := repoRoot(t)
	n := 0
	for _, dir := range []string{"cmd", "internal"} {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				t.Fatal(rerr)
			}
			n++
			rel, _ := filepath.Rel(root, p)
			for i, l := range strings.Split(string(b), "\n") {
				if socketInGoLine(l) {
					t.Errorf("%s:%d opens or names a socket: %s", filepath.ToSlash(rel), i+1, strings.TrimSpace(l))
				}
			}
			return nil
		})
	}
	if n == 0 {
		t.Fatal("no Go file was checked")
	}
}

// TestDockerPageSocketProxy: the setup of docs/user/integrations/docker.md
// puts the socket in the proxy only, read-only, containers only, POST off,
// and not published to the host (M14f AC6).
func TestDockerPageSocketProxy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "user", "integrations", "docker.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	var proxy, navi string
	_, bodies := fences(page)
	for _, body := range bodies {
		for name, block := range composeServices(body) {
			switch {
			case isNaviDockService(name, block):
				navi = block
			case strings.Contains(block, "docker.sock"):
				proxy = block
			}
		}
	}
	if proxy == "" || navi == "" {
		t.Fatalf("no compose example with a NaviDock service (%v) and a proxy that mounts the socket (%v)", navi != "", proxy != "")
	}
	for _, want := range []string{":ro", "CONTAINERS: 1", "POST: 0"} {
		if !strings.Contains(proxy, want) {
			t.Errorf("the proxy service lacks %q:\n%s", want, proxy)
		}
	}
	for _, p := range proxyServiceProblems(proxy) {
		t.Errorf("%s:\n%s", p, proxy)
	}
	for _, p := range naviDockServiceProblems("navidock", navi) {
		t.Error(p)
	}
	for _, want := range []string{"2375", "POST", "daemon"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not mention %q", want)
		}
	}
}
