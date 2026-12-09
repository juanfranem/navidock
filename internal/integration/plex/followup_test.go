package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// At most 20 libraries are asked, as the libraries card does.
func TestLatestAsksAtMostTwentyLibraries(t *testing.T) {
	u := newUpstream(t)
	var dirs []string
	for i := 1; i <= 25; i++ {
		n := strconv.Itoa(i)
		dirs = append(dirs, `{"key":"`+n+`","type":"movie","title":"L`+n+`"}`)
	}
	u.set(func(u *upstream) {
		u.files["/library/sections/all"] = []byte(`{"MediaContainer":{"Directory":[` + strings.Join(dirs, ",") + `]}}`)
	})
	if _, err := New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1","kind":"movies"}`), env()); err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, q := range u.requests() {
		if q.path != "/library/sections/all" {
			asked++
		}
	}
	if asked != maxLibraries {
		t.Errorf("%d libraries asked, want %d", asked, maxLibraries)
	}
}

// An older server that answers 404 to /library/sections/all is asked
// /library/sections.
func TestSectionsFallback(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.status["/library/sections/all"] = http.StatusNotFound })
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || !strings.Contains(string(v.Data), "Movies") {
		t.Fatalf("libraries = %s, %v", v.Data, err)
	}
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Errorf("test: %v", err)
	}
	reqs := u.requests()
	if len(reqs) < 2 || reqs[0].path != "/library/sections/all" || reqs[1].path != "/library/sections" {
		t.Errorf("requests = %+v", reqs)
	}
	// Other failures do not fall back.
	u2 := newUpstream(t)
	u2.set(func(u *upstream) { u.status["/library/sections/all"] = http.StatusServiceUnavailable })
	_, err = New().Fetch(context.Background(), cardOf(t, "plex.libraries", u2.srv.URL, `{"connection":"c1"}`), env())
	if c, s := code(err); c != integration.CodeUpstreamStatus || s != 503 || len(u2.requests()) != 1 {
		t.Errorf("503: %v, %d requests", err, len(u2.requests()))
	}
}

// A redirect to the same host on another scheme or port is refused too.
func TestRedirectToAnotherSchemeOrPortIsRefused(t *testing.T) {
	u := newUpstream(t)
	host := strings.TrimPrefix(u.srv.URL, "http://")
	hostOnly, _, _ := strings.Cut(host, ":")
	for _, target := range []string{"https://" + host + "/x", "http://" + hostOnly + ":1/x"} {
		u.srv.Config.Handler = http.RedirectHandler(target, http.StatusFound)
		r := fetchThroughHost(t, cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), tokenFor(t, u.srv.URL))
		if r.Error == nil || r.Error.Code != integration.CodeBlockedAddress {
			t.Errorf("%s: result = %+v, want blocked_address", target, r)
		}
	}
}

// An image request that gets a redirect gives no image.
func TestImageRedirectGivesNoImage(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.Add(1)
		_, _ = w.Write(testJPEG)
	}))
	defer other.Close()
	for _, dest := range []string{other.URL + "/a.jpg", "/library/metadata/1/thumb/1"} {
		u := newUpstream(t)
		inner := u.srv.Config.Handler
		u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/photo/:/transcode" {
				http.Redirect(w, r, dest, http.StatusFound)
				return
			}
			inner.ServeHTTP(w, r)
		})
		c := cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1"}`)
		reg, err := integration.NewRegistry(New())
		if err != nil {
			t.Fatal(err)
		}
		f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: tokenFor(t, u.srv.URL)})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("fetch: %+v", res)
		}
		img, info := f.Image(ctx, reg, c, "p-101-1760000101")
		cancel()
		if info == nil || len(img.Body) != 0 {
			t.Errorf("redirect to %s gave an image: %q", dest, img.Body)
		}
	}
	if n := elsewhere.Load(); n != 0 {
		t.Errorf("another server got %d requests", n)
	}
}
