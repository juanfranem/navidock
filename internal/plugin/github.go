package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/outbound"
)

// GitHub releases as the plugin source (ADR 0021 Decision 1, Q8 = A).
const (
	AssetName    = "navidock-plugin.json"
	GitHubAPI    = "https://api.github.com"
	maxReleases  = 30
	maxListBytes = 1 << 20
	ghTimeout    = 10 * time.Second
	ghRedirects  = 5
)

// GitHubDownloadHosts are the hosts a release asset is downloaded from: the
// browser_download_url and its redirect to GitHub's object storage.
var GitHubDownloadHosts = []string{"github.com", "*.githubusercontent.com"}

// Codes of GitHub and download problems.
const (
	CodeSourceNotFound    = "source_not_found"
	CodeVersionNotFound   = "version_not_found"
	CodeRateLimited       = "github_rate_limited"
	CodeGitHubUnavailable = "github_unavailable"
	CodeDownloadBlocked   = "download_blocked"
	CodeDigestMismatch    = "digest_mismatch"
)

// RemoteError is a problem talking to GitHub, not with a package. Reset is
// when a rate limit ends (zero when unknown); for digest_mismatch, Listed
// is the digest GitHub listed and Actual the downloaded bytes' one.
type RemoteError struct {
	Code           string
	Reset          time.Time
	Listed, Actual string
	Err            error
}

func (e *RemoteError) Error() string {
	if e.Err != nil {
		return "plugin: " + e.Code + ": " + e.Err.Error()
	}
	return "plugin: " + e.Code
}

func (e *RemoteError) Unwrap() error { return e.Err }

// GitHub lists a repository's releases and downloads their package. It is
// unauthenticated and sends every request through the host's outbound client
// (ADR 0018), to https hosts only: API's for the list, DownloadHosts for
// the asset and each redirect hop.
type GitHub struct {
	API           string   // "" means GitHubAPI; tests use an httptest server
	DownloadHosts []string // nil means GitHubDownloadHosts; "*." entries match subdomains
	UserAgent     string
	// NewClient returns the client of one operation; nil means an outbound
	// client that refuses local addresses after a public one.
	NewClient func() *http.Client //nolint:forbidigo // host code: the host's outbound client is injected here, never built by a plugin
}

// Release is one installable release: published, not a pre-release, with a
// semantic version tag and the package asset.
type Release struct {
	Version     string // without a leading "v"
	PublishedAt string
	AssetURL    string
	Digest      string // lower-case hex SHA-256 GitHub lists for the asset; "" if none
}

type ghRelease struct {
	TagName     string  `json:"tag_name"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	PublishedAt *string `json:"published_at"`
	Assets      []struct {
		Name               string  `json:"name"`
		BrowserDownloadURL string  `json:"browser_download_url"`
		Digest             *string `json:"digest"`
	} `json:"assets"`
}

// Releases lists the installable releases of source (any ParseSource form),
// newest first, from one API request.
func (g GitHub) Releases(ctx context.Context, source string) ([]Release, error) {
	canon, err := ParseSource(source)
	if err != nil {
		return nil, err
	}
	api, err := url.Parse(strings.TrimSuffix(orDefault(g.API, GitHubAPI), "/"))
	if err != nil {
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: err}
	}
	repo := strings.TrimPrefix(canon, githubHost)
	u := api.String() + "/repos/" + repo + "/releases?per_page=" + strconv.Itoa(maxReleases)
	apiHost := strings.ToLower(api.Host)
	body, err := g.get(ctx, u, "application/vnd.github+json", maxListBytes, CodeSourceNotFound, func(u *url.URL) bool {
		return strings.ToLower(u.Host) == apiHost
	})
	if err != nil {
		return nil, err
	}
	var list []ghRelease
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: err}
	}
	return selectReleases(list), nil
}

// selectReleases keeps the installable releases, newest first.
func selectReleases(list []ghRelease) []Release {
	var out []Release
	var versions []Version
	for _, r := range list {
		v, err := ParseVersion(r.TagName)
		if r.Draft || r.Prerelease || err != nil || len(v.Pre) > 0 {
			continue
		}
		if slices.ContainsFunc(versions, func(o Version) bool { return Compare(o, v) == 0 }) {
			continue // "v1.0.0" and "1.0.0": the first listed (newest) wins
		}
		for _, a := range r.Assets {
			if a.Name != AssetName {
				continue
			}
			rel := Release{Version: v.String(), AssetURL: a.BrowserDownloadURL}
			if r.PublishedAt != nil {
				rel.PublishedAt = *r.PublishedAt
			}
			if a.Digest != nil {
				if hexSum, ok := strings.CutPrefix(*a.Digest, "sha256:"); ok {
					rel.Digest = strings.ToLower(hexSum)
				}
			}
			out = append(out, rel)
			versions = append(versions, v)
			break
		}
	}
	slices.SortStableFunc(out, func(a, b Release) int {
		va, _ := ParseVersion(a.Version)
		vb, _ := ParseVersion(b.Version)
		return Compare(vb, va)
	})
	return out
}

// Download fetches a release's package (at most MaxSize bytes) and checks
// it against the digest GitHub listed, if any. It does not parse it.
func (g GitHub) Download(ctx context.Context, rel Release) ([]byte, error) {
	hosts := g.DownloadHosts
	if hosts == nil {
		hosts = GitHubDownloadHosts
	}
	data, err := g.get(ctx, rel.AssetURL, "application/octet-stream", MaxSize, CodeGitHubUnavailable, func(u *url.URL) bool {
		return hostAllowed(u, hosts)
	})
	if err != nil {
		return nil, err
	}
	if rel.Digest != "" {
		sum := sha256.Sum256(data)
		if actual := hex.EncodeToString(sum[:]); actual != rel.Digest {
			return nil, &RemoteError{Code: CodeDigestMismatch, Listed: rel.Digest, Actual: actual}
		}
	}
	return data, nil
}

// Fetch finds version among source's releases and downloads its package:
// two GitHub requests.
func (g GitHub) Fetch(ctx context.Context, source, version string) (Release, []byte, error) {
	rels, err := g.Releases(ctx, source)
	if err != nil {
		return Release{}, nil, err
	}
	rel, ok := findRelease(rels, version)
	if !ok {
		return Release{}, nil, &RemoteError{Code: CodeVersionNotFound}
	}
	data, err := g.Download(ctx, rel)
	return rel, data, err
}

func findRelease(rels []Release, version string) (Release, bool) {
	want, err := ParseVersion(version)
	if err != nil {
		return Release{}, false
	}
	for _, r := range rels {
		if v, _ := ParseVersion(r.Version); Compare(v, want) == 0 {
			return r, true
		}
	}
	return Release{}, false
}

// Candidate is one installable version in a preview; Error is the code it
// was refused with, empty when it was not checked or is the one previewed.
type Candidate struct {
	Version     string `json:"version"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Fetched is a downloaded package that Parse accepted.
type Fetched struct {
	Release Release
	Data    []byte
	Package Package
}

// Preview lists source's installable versions and fetches one: version, or
// when empty the newest one that Parse accepts against expect (newer ones
// are downloaded too and listed with the code they were refused with; older
// ones are not checked). Fetched is nil when no version is compatible. With
// a version, a package Parse refuses is returned as its *Error.
func (g GitHub) Preview(ctx context.Context, source, version string, expect Expect) ([]Candidate, *Fetched, error) {
	rels, err := g.Releases(ctx, source)
	if err != nil {
		return nil, nil, err
	}
	cands := make([]Candidate, len(rels))
	for i, r := range rels {
		cands[i] = Candidate{Version: r.Version, PublishedAt: r.PublishedAt}
	}
	expect.Source = source
	if version != "" {
		rel, ok := findRelease(rels, version)
		if !ok {
			return cands, nil, &RemoteError{Code: CodeVersionNotFound}
		}
		f, err := g.fetchAndParse(ctx, rel, expect)
		return cands, f, err
	}
	for i, rel := range rels {
		f, err := g.fetchAndParse(ctx, rel, expect)
		if err == nil {
			return cands, f, nil
		}
		code, ok := packageCode(err)
		if !ok {
			return nil, nil, err
		}
		cands[i].Error = code
	}
	return cands, nil, nil
}

func (g GitHub) fetchAndParse(ctx context.Context, rel Release, expect Expect) (*Fetched, error) {
	data, err := g.Download(ctx, rel)
	if err != nil {
		return nil, err
	}
	expect.Version = rel.Version
	pkg, err := Parse(data, expect)
	if err != nil {
		return nil, err
	}
	return &Fetched{Release: rel, Data: data, Package: pkg}, nil
}

// packageCode is the code of a problem with one release's package (as
// opposed to a problem reaching GitHub, which stops a preview).
func packageCode(err error) (string, bool) {
	var perr *Error
	if errors.As(err, &perr) {
		return perr.Code(), true
	}
	var rerr *RemoteError
	if errors.As(err, &rerr) && rerr.Code == CodeDigestMismatch {
		return rerr.Code, true
	}
	return "", false
}

// Newer lists the installable versions of source newer than current: one
// API request, nothing downloaded.
func (g GitHub) Newer(ctx context.Context, source, current string) ([]Candidate, error) {
	cur, err := ParseVersion(current)
	if err != nil {
		return nil, err
	}
	rels, err := g.Releases(ctx, source)
	if err != nil {
		return nil, err
	}
	out := []Candidate{}
	for _, r := range rels {
		if v, _ := ParseVersion(r.Version); Compare(v, cur) > 0 {
			out = append(out, Candidate{Version: r.Version, PublishedAt: r.PublishedAt})
		}
	}
	return out, nil
}

// get sends one GET whose every hop allow accepts (https only) and reads at
// most limit bytes of a 200 answer; a 404 is the notFound code.
func (g GitHub) get(ctx context.Context, rawURL, accept string, limit int64, notFound string, allow func(*url.URL) bool) ([]byte, error) {
	client, err := g.client(allow)
	if err != nil {
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &RemoteError{Code: CodeDownloadBlocked, Err: err}
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", g.UserAgent)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, outbound.ErrBlocked) {
			return nil, &RemoteError{Code: CodeDownloadBlocked, Err: err}
		}
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: err}
	}
	defer func() { _ = res.Body.Close() }()
	if err := githubStatusError(res, notFound); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: err}
	}
	if int64(len(data)) > limit {
		if limit == MaxSize {
			return nil, fail("", CodeTooLarge)
		}
		return nil, &RemoteError{Code: CodeGitHubUnavailable, Err: errors.New("answer too large")}
	}
	return data, nil
}

// githubStatusError maps a GitHub answer that is not 200 OK.
func githubStatusError(res *http.Response, notFound string) error {
	switch {
	case res.StatusCode == http.StatusOK:
		return nil
	case res.StatusCode == http.StatusNotFound:
		return &RemoteError{Code: notFound}
	case res.StatusCode == http.StatusTooManyRequests,
		res.StatusCode == http.StatusForbidden && (res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""):
		return &RemoteError{Code: CodeRateLimited, Reset: rateLimitReset(res.Header)}
	}
	return &RemoteError{Code: CodeGitHubUnavailable, Err: fmt.Errorf("status %d", res.StatusCode)}
}

// rateLimitReset reads Retry-After (seconds) or X-RateLimit-Reset (epoch
// seconds); zero when neither is usable.
func rateLimitReset(h http.Header) time.Time {
	if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil && s >= 0 {
		return time.Now().Add(time.Duration(s) * time.Second).Truncate(time.Second)
	}
	if s, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && s > 0 {
		return time.Unix(s, 0)
	}
	return time.Time{}
}

// doer sends a request; the guarded client of one operation.
type doer interface {
	Do(*http.Request) (*http.Response, error)
}

// client is the operation's outbound client whose transport refuses any
// request (first or redirect hop) that allow does not accept or that is not
// https, before connecting.
func (g GitHub) client(allow func(*url.URL) bool) (doer, error) {
	base := outbound.NewClient(outbound.Options{Timeout: ghTimeout, MaxRedirects: ghRedirects, NoLocalAfterPublic: true})
	if g.NewClient != nil {
		base = g.NewClient()
	}
	if base == nil || base.Transport == nil {
		return nil, errors.New("plugin: no outbound HTTP client")
	}
	c := *base
	c.Transport = hostGuard{base: base.Transport, allow: allow}
	return &c, nil
}

type hostGuard struct {
	base  http.RoundTripper
	allow func(*url.URL) bool
}

func (g hostGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !g.allow(r.URL) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fmt.Errorf("plugin download from %s://%s: %w", r.URL.Scheme, r.URL.Host, outbound.ErrBlocked)
	}
	return g.base.RoundTrip(r)
}

// hostAllowed matches u's host (with its port, if any) against hosts:
// exact names, or "*." + a name for its subdomains.
func hostAllowed(u *url.URL, hosts []string) bool {
	host := strings.ToLower(u.Host)
	for _, h := range hosts {
		h = strings.ToLower(h)
		if suffix, ok := strings.CutPrefix(h, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
		} else if host == h {
			return true
		}
	}
	return false
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
