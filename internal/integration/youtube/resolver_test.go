package youtube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Handles the fake upstream answers in a special way.
const (
	hOK      = "navidock"         // handle-page.html: canonical link -> chanA
	hExt     = "navidock-ext"     // handle-page-externalid.html: no canonical -> chanB
	hNone    = "navidock-none"    // handle-page-none.html: no match
	h404     = "navidock-404"     // 404
	h500     = "navidock-500"     // 500
	h429     = "navidock-429"     // 429
	hConsent = "navidock-consent" // redirect to another host (consent page)
	hBig     = "navidock-big"     // canonical link after the 3 MiB cap
	hLate    = "navidock-late"    // externalId just inside the cap, no canonical
	hJP      = "日本"               // escaped path, -> chanB
	hSame    = "navidock-same"    // same-host redirect to hOK's page
)

// servePage is the part of the fake www.youtube.com that serves /@<handle>.
func (u *upstream) servePage(t *testing.T, w http.ResponseWriter, r *http.Request) {
	file := func(name string) {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	}
	if strings.HasPrefix(r.URL.Path, "/@navidock-par") { // many handles, one channel
		file("handle-page.html")
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/@") {
	case hOK:
		file("handle-page.html")
	case hExt:
		file("handle-page-externalid.html")
	case hNone:
		file("handle-page-none.html")
	case h404:
		http.NotFound(w, r)
	case h500:
		w.WriteHeader(http.StatusInternalServerError)
	case h429:
		w.WriteHeader(http.StatusTooManyRequests)
	case hConsent:
		http.Redirect(w, r, u.off.URL+r.URL.Path+"?cbrd=1", http.StatusFound)
	case hSame:
		http.Redirect(w, r, "/@"+hOK+"?cbrd=1&ucbcb=1", http.StatusFound)
	case hBig:
		pad := bytes.Repeat([]byte("<!-- padding -->\n"), maxPageBytes/17+1)
		_, _ = w.Write(pad[:maxPageBytes])
		_, _ = w.Write([]byte(`<link rel="canonical" href="https://www.youtube.com/channel/` + chanA + `">`))
	case hLate:
		const tag = `"externalId":"` + chanB + `"`
		pad := bytes.Repeat([]byte(" "), maxPageBytes-len(tag))
		_, _ = w.Write(pad)
		_, _ = w.Write([]byte(tag))
	case hJP:
		if r.URL.EscapedPath() != "/@%E6%97%A5%E6%9C%AC" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		file("handle-page-externalid.html")
	default:
		http.NotFound(w, r)
	}
}

func (u *upstream) pageRequests() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []*http.Request
	for _, r := range u.requests {
		if strings.HasPrefix(r.URL.Path, "/@") {
			out = append(out, r)
		}
	}
	return out
}

func resolveCode(t *testing.T, y YouTube, h string, code string) int {
	t.Helper()
	id, err := y.resolve(context.Background(), env(), h)
	if id != "" {
		t.Fatalf("id = %q with error %v", id, err)
	}
	return assertCode(t, err, code)
}

// AC2: one GET of the channel page on the fixed origin, nothing else sent.
func TestResolveRequest(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	id, err := y.resolve(context.Background(), env(), hOK)
	if err != nil || id != chanA {
		t.Fatalf("id = %q, %v; want %s", id, err, chanA)
	}
	reqs := u.pageRequests()
	if len(reqs) != 1 || len(u.requests) != 1 {
		t.Fatalf("%d page requests of %d", len(reqs), len(u.requests))
	}
	r := reqs[0]
	if r.Method != http.MethodGet || r.URL.Path != "/@"+hOK || r.URL.RawQuery != "" {
		t.Errorf("request %s %s", r.Method, r.URL)
	}
	if got := r.Header.Get("Accept"); got != "text/html" {
		t.Errorf("Accept = %q", got)
	}
	for _, h := range []string{"Cookie", "Authorization", "Referer", "X-Goog-Api-Key"} {
		if r.Header.Get(h) != "" {
			t.Errorf("%s sent: %q", h, r.Header.Get(h))
		}
	}
	if r.URL.Query().Has("key") {
		t.Error("key sent")
	}
}

func TestResolveEscapesHandle(t *testing.T) {
	u := newUpstream(t)
	id, err := newWithBase(u.URL).resolve(context.Background(), env(), hJP)
	if err != nil || id != chanB {
		t.Fatalf("id = %q, %v", id, err)
	}
}

// The handle is checked again before it goes into a path.
func TestResolveRefusesBadHandle(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	for _, h := range []string{"", "a/b", "a b", "../x", "x?y=1", "-x", "a%2Fb", strings.Repeat("a", 31), "@x"} {
		id, err := y.resolve(context.Background(), env(), h)
		if id != "" || err == nil {
			t.Errorf("%q resolved to %q, %v", h, id, err)
		}
	}
	if len(u.requests) != 0 {
		t.Fatalf("%d requests", len(u.requests))
	}
}

func TestResolveMatches(t *testing.T) {
	u := newUpstream(t)
	for _, tt := range []struct{ name, handle, want string }{
		{"canonical link wins over a later externalId", hOK, chanA},
		{"externalId when there is no canonical link", hExt, chanB},
		{"externalId at the very end of the cap", hLate, chanB},
		{"same-host redirect is followed", hSame, chanA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id, err := newWithBase(u.URL).resolve(context.Background(), env(), tt.handle)
			if err != nil || id != tt.want {
				t.Fatalf("id = %q, %v; want %s", id, err, tt.want)
			}
		})
	}
}

func TestResolveErrors(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	if st := resolveCode(t, y, h404, integration.CodeUpstreamStatus); st != 404 {
		t.Errorf("status = %d", st)
	}
	if st := resolveCode(t, y, h500, integration.CodeUpstreamStatus); st != 500 {
		t.Errorf("status = %d", st)
	}
	resolveCode(t, y, h429, integration.CodeUpstreamRateLimited)
	resolveCode(t, y, hNone, integration.CodeInvalidResponse)
	resolveCode(t, y, "navidock-unknown", integration.CodeUpstreamStatus)
	// The canonical link comes after the 3 MiB read cap: no match.
	resolveCode(t, y, hBig, integration.CodeInvalidResponse)
}

// A redirect to another host is an error and is never followed: the other
// host receives no request at all.
func TestResolveDoesNotFollowOffHostRedirect(t *testing.T) {
	u := newUpstream(t)
	resolveCode(t, newWithBase(u.URL), hConsent, integration.CodeInvalidResponse)
	if n := u.offHits.Load(); n != 0 {
		t.Fatalf("the other host got %d requests", n)
	}
	if n := len(u.pageRequests()); n != 1 {
		t.Fatalf("%d requests to the origin", n)
	}
}

// The origin is the scheme and host of the base, nothing else.
func TestOnOrigin(t *testing.T) {
	y := newWithBase("https://www.youtube.com")
	for in, want := range map[string]bool{
		"https://www.youtube.com/@x":            true,
		"https://WWW.YouTube.com/@x?cbrd=1":     true,
		"https://consent.youtube.com/ml?x=1":    false,
		"https://youtube.com/@x":                false,
		"https://www.youtube.com:8443/@x":       false,
		"http://www.youtube.com/@x":             false,
		"https://www.youtube.com.evil.example/": false,
		"https://consent.google.com/":           false,
	} {
		u, err := url.Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := y.onOrigin(u); got != want {
			t.Errorf("%s = %v, want %v", in, got, want)
		}
	}
}

// The match is found wherever it sits against the read chunks.
func TestFindChannelIDAcrossChunks(t *testing.T) {
	canonical := `<link rel="canonical" href="https://www.youtube.com/channel/` + chanA + `">`
	external := `"externalId":"` + chanB + `"`
	for _, chunk := range []int{1, 7, 100, readChunk - 1, readChunk, 70000} {
		for shift := 0; shift < len(canonical)+2; shift += 3 {
			pad := strings.Repeat("x", max(chunk-shift, 0))
			for name, tt := range map[string]struct{ page, want string }{
				"canonical": {pad + canonical + external, chanA},
				"external":  {pad + external, chanB},
			} {
				for _, r := range []io.Reader{strings.NewReader(tt.page), iotest.OneByteReader(strings.NewReader(tt.page))} {
					if _, ok := r.(*strings.Reader); !ok && chunk > 100 {
						continue // one byte at a time over a big pad is slow and adds nothing
					}
					got, err := findChannelID(r, chunk)
					if err != nil || got != tt.want {
						t.Fatalf("%s chunk %d shift %d: %q, %v; want %s", name, chunk, shift, got, err, tt.want)
					}
				}
			}
		}
	}
}

func TestFindChannelIDRejects(t *testing.T) {
	for name, page := range map[string]string{
		"empty":                  "",
		"short id":               `<link rel="canonical" href="https://www.youtube.com/channel/UCshort">`,
		"long id":                `<link rel="canonical" href="https://www.youtube.com/channel/` + chanA + `x">`,
		"other host":             `<link rel="canonical" href="https://evil.example/channel/` + chanA + `">`,
		"playlist id":            `"externalId":"` + playlist + `"`,
		"escaped quotes":         `\"externalId\":\"` + chanA + `\"`,
		"id inside a longer one": `"externalId":"` + chanA + `AA"`,
	} {
		if got, err := findChannelID(strings.NewReader(page), readChunk); err == nil {
			t.Errorf("%s: matched %q", name, got)
		} else {
			assertCode(t, err, integration.CodeInvalidResponse)
		}
	}
}

// The read stops at the cap: nothing past 3 MiB is looked at.
func TestFindChannelIDReadsAtMostTheCap(t *testing.T) {
	r := &countingReader{r: strings.NewReader(strings.Repeat("z", 2*maxPageBytes))}
	if _, err := findChannelID(r, readChunk); err == nil {
		t.Fatal("no error")
	}
	if r.n > maxPageBytes+readChunk {
		t.Fatalf("read %d bytes", r.n)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestFindChannelIDPropagatesReadError(t *testing.T) {
	boom := errors.New("boom")
	_, err := findChannelID(io.MultiReader(strings.NewReader("abc"), iotest.ErrReader(boom)), readChunk)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	var e *integration.Error
	if errors.As(err, &e) {
		t.Fatalf("a read error must not be an integration error: %v", err)
	}
}

// A cut-off download is an error and is not cached as "no channel"; only a
// real io.EOF ends the page.
func TestFindChannelIDCutOffDownload(t *testing.T) {
	r := io.MultiReader(strings.NewReader("<html>no channel here"), iotest.ErrReader(io.ErrUnexpectedEOF))
	_, err := findChannelID(r, readChunk)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v", err)
	}
	if cacheableFailure(err) {
		t.Fatal("a cut-off download would be cached")
	}
	// Whole page then a clean EOF: no match, cacheable.
	_, err = findChannelID(strings.NewReader("<html>no channel here"), readChunk)
	if !cacheableFailure(err) {
		t.Fatalf("err = %v", err)
	}
}

// At the cap, expired entries make room before a live one is dropped.
func TestCacheCapEvictsExpiredFirst(t *testing.T) {
	c := newHandleCache()
	for i := range maxCacheEntries {
		ttl := time.Hour
		if i == 500 {
			ttl = time.Minute // the only one that expires, and not the oldest
		}
		c.put(fmt.Sprintf("h%d", i), chanA, nil, ttl, now)
	}
	later := now.Add(2 * time.Minute)
	c.put("new", chanA, nil, time.Hour, later)
	if _, ok := c.get("h0", later); !ok {
		t.Fatal("the oldest live entry was dropped before the expired one")
	}
	if _, ok := c.get("h500", later); ok {
		t.Fatal("expired entry kept")
	}
	if c.len() != maxCacheEntries {
		t.Fatalf("len = %d", c.len())
	}
}

// envAt is env() with a clock the test moves.
func envAt(clock *time.Time) integration.Env {
	e := env()
	e.Now = func() time.Time { return *clock }
	return e
}

// AC3: a resolved id is kept 7 days, a 404 or a page without a channel 1
// hour, anything else not at all.
func TestCacheTTLs(t *testing.T) {
	for _, tt := range []struct {
		name    string
		handle  string
		ttl     time.Duration // 0: not cached
		wantErr string
	}{
		{"id", hOK, 7 * 24 * time.Hour, ""},
		{"404", h404, time.Hour, integration.CodeUpstreamStatus},
		{"no match", hNone, time.Hour, integration.CodeInvalidResponse},
		{"500", h500, 0, integration.CodeUpstreamStatus},
		{"429", h429, 0, integration.CodeUpstreamRateLimited},
		{"off-host redirect", hConsent, 0, integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			y := newWithBase(u.URL)
			clock := now
			get := func() {
				t.Helper()
				id, err := y.resolve(context.Background(), envAt(&clock), tt.handle)
				if tt.wantErr == "" {
					if err != nil || id != chanA {
						t.Fatalf("id = %q, %v", id, err)
					}
					return
				}
				assertCode(t, err, tt.wantErr)
			}
			get()
			get()
			if n := len(u.pageRequests()); tt.ttl == 0 && n != 2 || tt.ttl > 0 && n != 1 {
				t.Fatalf("%d page requests after 2 reads", n)
			}
			if tt.ttl == 0 {
				return
			}
			clock = now.Add(tt.ttl - time.Second)
			get()
			if n := len(u.pageRequests()); n != 1 {
				t.Fatalf("%d page requests just before the end", n)
			}
			clock = now.Add(tt.ttl)
			get()
			if n := len(u.pageRequests()); n != 2 {
				t.Fatalf("%d page requests at the end", n)
			}
			get()
			if n := len(u.pageRequests()); n != 2 {
				t.Fatalf("%d page requests after the refill", n)
			}
		})
	}
}

// A cached 404 keeps its status.
func TestCachedFailureKeepsItsStatus(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	for range 2 {
		_, err := y.resolve(context.Background(), env(), h404)
		if st := assertCode(t, err, integration.CodeUpstreamStatus); st != 404 {
			t.Fatalf("status = %d", st)
		}
	}
}

func TestCacheNotForTransportErrorsOrCancel(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := y.resolve(ctx, env(), hOK); err == nil {
		t.Fatal("cancelled context did not fail")
	}
	if id, err := y.resolve(context.Background(), env(), hOK); err != nil || id != chanA {
		t.Fatalf("id = %q, %v", id, err)
	}
	dead := newUpstream(t)
	dy := newWithBase(dead.URL)
	dead.Close()
	for range 2 {
		if _, err := dy.resolve(context.Background(), env(), hOK); err == nil {
			t.Fatal("closed server did not fail")
		}
	}
}

// Handles are not case-sensitive: one entry, one request.
func TestCacheIsCaseInsensitive(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	for _, h := range []string{"Navidock", "NAVIDOCK", hOK} {
		if id, err := y.resolve(context.Background(), env(), h); err != nil || id != chanA {
			t.Fatalf("%s: %q, %v", h, id, err)
		}
	}
	if reqs := u.pageRequests(); len(reqs) != 1 || reqs[0].URL.Path != "/@"+hOK {
		t.Fatalf("requests = %v", reqs)
	}
}

// The cache belongs to the value New() or newWithBase makes, shared by its
// copies (the registry's, every card's) and by nothing else.
func TestCacheScope(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	copyOfY := y
	for _, v := range []YouTube{y, copyOfY} {
		if _, err := v.resolve(context.Background(), env(), hOK); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(u.pageRequests()); n != 1 {
		t.Fatalf("%d requests for two copies", n)
	}
	if _, err := newWithBase(u.URL).resolve(context.Background(), env(), hOK); err != nil {
		t.Fatal(err)
	}
	if n := len(u.pageRequests()); n != 2 {
		t.Fatalf("%d requests with a new value", n)
	}
	a, b := New(), New()
	if a.cache == nil || a.cache == b.cache {
		t.Fatal("New() must make its own cache")
	}
}

func TestCacheCapDropsTheOldest(t *testing.T) {
	c := newHandleCache()
	at := now
	for i := range maxCacheEntries {
		c.put(fmt.Sprintf("h%d", i), chanA, nil, time.Hour, at)
	}
	if c.len() != maxCacheEntries {
		t.Fatalf("len = %d", c.len())
	}
	// Refreshing a key does not grow the cache or drop another one.
	c.put("h5", chanB, nil, time.Hour, at)
	if c.len() != maxCacheEntries {
		t.Fatalf("len after refresh = %d", c.len())
	}
	if _, ok := c.get("h0", at); !ok {
		t.Fatal("h0 dropped by a refresh")
	}
	// A new key drops the oldest one: h0, then h1; h5 was refreshed, so it is young.
	c.put("new1", chanA, nil, time.Hour, at)
	if _, ok := c.get("h0", at); ok || c.len() != maxCacheEntries {
		t.Fatalf("h0 kept or len = %d", c.len())
	}
	c.put("new2", chanA, nil, time.Hour, at)
	if _, ok := c.get("h1", at); ok {
		t.Fatal("h1 kept")
	}
	for _, k := range []string{"h2", "h5", "new1", "new2"} {
		if _, ok := c.get(k, at); !ok {
			t.Errorf("%s dropped", k)
		}
	}
	// Expired entries are not served.
	if _, ok := c.get("h2", at.Add(time.Hour)); ok {
		t.Fatal("expired entry served")
	}
}
