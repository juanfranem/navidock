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
	fence      = regexp.MustCompile("(?ms)^```[ \t]*([A-Za-z0-9_-]*)[^\n]*\n(.*?)^```[ \t]*$")
	serviceKey = regexp.MustCompile(`^( +)([A-Za-z0-9_.-]+):\s*$`)
	imageLine  = regexp.MustCompile(`^\s*image:\s*(\S+)`)
)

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
			if !strings.Contains(block, "docker.sock") {
				continue
			}
			if isNaviDockService(name, block) {
				problems = append(problems, file+": the NaviDock service "+name+" mounts docker.sock")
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
	for _, m := range fence.FindAllStringSubmatch(text, -1) {
		check(m[2], strings.ToLower(m[1]))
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
	unixDial     = regexp.MustCompile(`"unix(gram|packet)?"|"npipe"|DialUnix|ListenUnix|ResolveUnixAddr|\bUnixAddr\b|unix://|npipe://`)
	socketInCode = regexp.MustCompile(`docker\.sock|docker_engine`)
)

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
				code := strings.TrimSpace(l)
				if strings.HasPrefix(code, "//") {
					continue
				}
				if unixDial.MatchString(code) || socketInCode.MatchString(code) {
					t.Errorf("%s:%d opens or names a socket: %s", filepath.ToSlash(rel), i+1, code)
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
	for _, m := range fence.FindAllStringSubmatch(page, -1) {
		for name, block := range composeServices(m[2]) {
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
	if strings.Contains(proxy, "ports:") {
		t.Errorf("the proxy is published to the host:\n%s", proxy)
	}
	if strings.Contains(navi, "docker.sock") {
		t.Errorf("the NaviDock service mounts the socket:\n%s", navi)
	}
	for _, want := range []string{"2375", "POST", "daemon"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not mention %q", want)
		}
	}
}
