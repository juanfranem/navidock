package plugin

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/outbound"
)

const (
	weatherSource = "github.com/acme/navidock-weather"
	assetPrefix   = "/github-production-release-asset/"
)

func readGitHub(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "github", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fakeGitHub stands in for api.github.com, github.com and its object
// storage; the upstream client sends every host to it.
type fakeGitHub struct {
	*upstream
	list     []byte
	listHook func(w http.ResponseWriter) bool // answers instead of the list when it returns true
	assets   map[string][]byte                // by tag
	redirect func(tag string) string          // where github.com sends a download
	requests atomic.Int32
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{list: readGitHub(t, "releases.json"), assets: weatherAssets(t)}
	f.redirect = func(tag string) string { return "https://objects.githubusercontent.com" + assetPrefix + tag }
	f.upstream = newUpstream(t, true, func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		switch r.Host {
		case "api.github.com":
			if !strings.EqualFold(r.URL.Path, "/repos/acme/navidock-weather/releases") {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(readGitHub(t, "not-found.json"))
				return
			}
			if f.listHook != nil && f.listHook(w) {
				return
			}
			jsonHandler(f.list)(w, r)
		case "github.com":
			tag, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/acme/navidock-weather/releases/download/"), "/"+AssetName)
			if !ok {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, f.redirect(tag), http.StatusFound)
		case "objects.githubusercontent.com":
			data, ok := f.assets[strings.TrimPrefix(r.URL.Path, assetPrefix)]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(data)
		default:
			http.Error(w, "unexpected host "+r.Host, http.StatusTeapot)
		}
	})
	return f
}

func (f *fakeGitHub) gh() GitHub {
	return GitHub{UserAgent: "NaviDock/test", NewClient: f.client}
}

// weatherAssets are the packages of the fixture's releases: 1.3.0 needs a
// newer host, 1.2.0 is valid.json (whose digest the fixture lists).
func weatherAssets(t *testing.T) map[string][]byte {
	t.Helper()
	newer := validDoc(t)
	newer["minHost"] = "9.0.0"
	newer.manifest()["version"] = "1.3.0"
	first := validDoc(t)
	first.manifest()["version"] = "1.0.0"
	return map[string][]byte{
		"v1.3.0": newer.bytes(t),
		"v1.2.0": readPackage(t, "valid.json"),
		"1.0.0":  first.bytes(t),
	}
}

// wantRemote checks err is a RemoteError with code and returns its reset.
func wantRemote(t *testing.T, err error, code string) time.Time {
	t.Helper()
	var re *RemoteError
	if !errors.As(err, &re) || re.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return re.Reset
}

func TestReleases(t *testing.T) {
	f := newFakeGitHub(t)
	rels, err := f.gh().Releases(t.Context(), "https://github.com/Acme/navidock-weather.git")
	if err != nil {
		t.Fatal(err)
	}
	r := f.last(t)
	if r.Host != "api.github.com" || r.URL.Path != "/repos/Acme/navidock-weather/releases" {
		t.Errorf("request to %s%s", r.Host, r.URL.Path)
	}
	if r.URL.RawQuery != "per_page=30" || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("User-Agent") != "NaviDock/test" {
		t.Errorf("query %q, headers %v", r.URL.RawQuery, r.Header)
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		t.Error("credentials sent to GitHub")
	}
	want := []Release{
		{Version: "1.3.0", PublishedAt: "2026-11-20T10:00:00Z", AssetURL: "https://github.com/acme/navidock-weather/releases/download/v1.3.0/navidock-plugin.json"},
		{Version: "1.2.0", PublishedAt: "2026-11-01T09:30:00Z", AssetURL: "https://github.com/acme/navidock-weather/releases/download/v1.2.0/navidock-plugin.json",
			Digest: "f8250d898431140f82cc90881f6f76263c56e9f1fc2a69fba1e2d70db014111f"},
		{Version: "1.0.0", PublishedAt: "2026-10-01T09:10:00Z", AssetURL: "https://github.com/acme/navidock-weather/releases/download/1.0.0/navidock-plugin.json"},
	}
	if !reflect.DeepEqual(rels, want) {
		t.Fatalf("releases = %+v\nwant %+v", rels, want)
	}
}

func TestReleasesErrors(t *testing.T) {
	reset := time.Now().Add(time.Hour).Unix()
	big := "[" + strings.Repeat(`{"tag_name":"x"},`, maxListBytes/16) + `{"tag_name":"x"}]`
	for _, c := range []struct {
		name, source, code string
		hook               func(w http.ResponseWriter) bool
		reset              bool
	}{
		{name: "unknown repository", source: "acme/nope", code: CodeSourceNotFound},
		{name: "rate limit", source: weatherSource, code: CodeRateLimited, reset: true, hook: func(w http.ResponseWriter) bool {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write(readGitHub(t, "rate-limited.json"))
			return true
		}},
		{name: "secondary rate limit", source: weatherSource, code: CodeRateLimited, reset: true, hook: func(w http.ResponseWriter) bool {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			return true
		}},
		{name: "forbidden", source: weatherSource, code: CodeGitHubUnavailable, hook: func(w http.ResponseWriter) bool {
			w.WriteHeader(http.StatusForbidden)
			return true
		}},
		{name: "server error", source: weatherSource, code: CodeGitHubUnavailable, hook: func(w http.ResponseWriter) bool {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}},
		{name: "list over 1 MiB", source: weatherSource, code: CodeGitHubUnavailable, hook: func(w http.ResponseWriter) bool {
			_, _ = w.Write([]byte(big))
			return true
		}},
		{name: "not json", source: weatherSource, code: CodeGitHubUnavailable, hook: func(w http.ResponseWriter) bool {
			_, _ = w.Write([]byte("<html>"))
			return true
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeGitHub(t)
			f.listHook = c.hook
			_, err := f.gh().Releases(t.Context(), c.source)
			reset := wantRemote(t, err, c.code)
			if c.reset != !reset.IsZero() {
				t.Fatalf("reset = %v", reset)
			}
		})
	}
	var perr *Error
	if _, err := (GitHub{}).Releases(t.Context(), "https://gitlab.com/a/b"); !errors.As(err, &perr) || perr.Code() != CodeInvalidSource {
		t.Fatalf("err = %v, want invalid_source", err)
	}
}

func TestDownload(t *testing.T) {
	f := newFakeGitHub(t)
	rels, err := f.gh().Releases(t.Context(), weatherSource)
	if err != nil {
		t.Fatal(err)
	}
	f.last(t) // the list
	data, err := f.gh().Download(t.Context(), rels[1])
	if err != nil || string(data) != string(readPackage(t, "valid.json")) {
		t.Fatalf("download = %d bytes, %v", len(data), err)
	}
	if r := f.last(t); r.Host != "github.com" || r.Header.Get("Accept") != "application/octet-stream" {
		t.Fatalf("first hop %s %v", r.Host, r.Header)
	}
	if r := f.last(t); r.Host != "objects.githubusercontent.com" {
		t.Fatalf("second hop %s", r.Host)
	}

	f.assets["v1.2.0"] = append(readPackage(t, "valid.json"), ' ')
	_, err = f.gh().Download(t.Context(), rels[1])
	wantRemote(t, err, CodeDigestMismatch)

	f.assets["v1.3.0"] = make([]byte, MaxSize+1)
	var perr *Error
	if _, err := f.gh().Download(t.Context(), rels[0]); !errors.As(err, &perr) || perr.Code() != CodeTooLarge {
		t.Fatalf("err = %v, want too_large", err)
	}

	for name, target := range map[string]string{
		"other host":         "https://evil.example.com/asset",
		"look-alike host":    "https://githubusercontent.com.evil.example/asset",
		"plain http":         "http://objects.githubusercontent.com" + assetPrefix + "v1.0.0",
		"port on a GH host":  "https://objects.githubusercontent.com:8443" + assetPrefix + "v1.0.0",
		"loop to the API":    "https://api.github.com/repos/acme/navidock-weather/releases",
		"userinfo trickery":  "https://github.com@evil.example.com/asset",
		"scheme-less escape": "//evil.example.com/asset",
	} {
		t.Run(name, func(t *testing.T) {
			f.redirect = func(string) string { return target }
			before := f.requests.Load()
			_, err := f.gh().Download(t.Context(), rels[2])
			wantRemote(t, err, CodeDownloadBlocked)
			if n := f.requests.Load() - before; n != 1 {
				t.Fatalf("%d requests reached the upstream, want only the first hop", n)
			}
		})
	}
	if _, err := f.gh().Download(t.Context(), Release{AssetURL: "https://evil.example.com/" + AssetName}); err == nil {
		t.Fatal("download from a host that is not GitHub's")
	}
}

func TestPreview(t *testing.T) {
	f := newFakeGitHub(t)
	expect := expectFor(&fakeRuntime{})
	cands, got, err := f.gh().Preview(t.Context(), weatherSource, "", expect)
	if err != nil {
		t.Fatal(err)
	}
	want := []Candidate{
		{Version: "1.3.0", PublishedAt: "2026-11-20T10:00:00Z", Error: CodeHostTooOld},
		{Version: "1.2.0", PublishedAt: "2026-11-01T09:30:00Z"},
		{Version: "1.0.0", PublishedAt: "2026-10-01T09:10:00Z"},
	}
	if !reflect.DeepEqual(cands, want) {
		t.Fatalf("candidates = %+v", cands)
	}
	if got == nil || got.Package.Version != "1.2.0" || got.Package.Source != weatherSource ||
		got.Package.SHA256 != "f8250d898431140f82cc90881f6f76263c56e9f1fc2a69fba1e2d70db014111f" {
		t.Fatalf("fetched = %+v", got)
	}
	if n := f.requests.Load(); n != 5 { // list + two hops for each of two releases
		t.Fatalf("%d requests, want 5", n)
	}

	var perr *Error
	if _, _, err := f.gh().Preview(t.Context(), weatherSource, "v1.3.0", expect); !errors.As(err, &perr) || perr.Code() != CodeHostTooOld {
		t.Fatalf("specific version err = %v, want host_too_old", err)
	}
	if _, got, err := f.gh().Preview(t.Context(), weatherSource, "1.0.0", expect); err != nil || got.Package.Version != "1.0.0" {
		t.Fatalf("specific version = %+v %v", got, err)
	}
	_, _, err = f.gh().Preview(t.Context(), weatherSource, "1.2.1", expect)
	wantRemote(t, err, CodeVersionNotFound)

	expect.HostVersion = "0.1.0" // every release needs a newer host
	f.assets["v1.2.0"] = []byte("{")
	cands, got, err = f.gh().Preview(t.Context(), weatherSource, "", expect)
	if err != nil || got != nil || cands[0].Error != CodeHostTooOld || cands[1].Error != CodeDigestMismatch || cands[2].Error != CodeHostTooOld {
		t.Fatalf("no compatible version: %+v %+v %v", cands, got, err)
	}

	f.listHook = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusTooManyRequests); return true }
	_, _, err = f.gh().Preview(t.Context(), weatherSource, "", expect)
	wantRemote(t, err, CodeRateLimited)
}

func TestNewer(t *testing.T) {
	f := newFakeGitHub(t)
	got, err := f.gh().Newer(t.Context(), weatherSource, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Version != "1.3.0" || got[1].Version != "1.2.0" {
		t.Fatalf("newer = %+v", got)
	}
	if n := f.requests.Load(); n != 1 {
		t.Fatalf("%d requests, want one", n)
	}
	if got, err := f.gh().Newer(t.Context(), weatherSource, "1.3.0"); err != nil || len(got) != 0 || got == nil {
		t.Fatalf("newest installed: %#v %v", got, err)
	}
}

// TestGitHubThroughOutbound uses the host's outbound client: a redirect to a
// link-local address is refused even when the host list would allow it.
func TestGitHubThroughOutbound(t *testing.T) {
	var hits atomic.Int32
	up := newUpstream(t, true, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "https://169.254.169.254/latest/meta-data", http.StatusFound)
	})
	u, _ := url.Parse(up.URL)
	gh := GitHub{
		API:           up.URL,
		DownloadHosts: []string{u.Host, "169.254.169.254"},
		NewClient: func() *http.Client {
			return outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 5, NoLocalAfterPublic: true, InsecureTLS: true})
		},
	}
	_, err := gh.Download(t.Context(), Release{AssetURL: up.URL + "/asset"})
	wantRemote(t, err, CodeDownloadBlocked)
	if !errors.Is(err, outbound.ErrBlocked) || hits.Load() != 1 {
		t.Fatalf("err = %v, hits %d", err, hits.Load())
	}
}
