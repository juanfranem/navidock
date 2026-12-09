package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Tiny bodies with the first bytes of each format (ADR 0047): only the magic
// bytes are checked, nothing is decoded.
var (
	jpegBytes = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")
	pngBytes  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")
	webpBytes = []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00")
)

// imgFake is an integration with a connection whose cards have images: the
// targets are the saved "label" option plus the item titles of last; the URL
// is base + "/img/" + target unless url says otherwise.
type imgFake struct {
	connFake
	url func(card Card, target string) (*url.URL, error)
	// art says which targets are artwork (ArtworkImager); nil: none.
	art func(target string) bool
	// extra targets are always offered (a value holds at most 50 items).
	extra []string
}

// ArtworkTarget implements ArtworkImager for the targets art accepts.
func (f imgFake) ArtworkTarget(_ Card, target string) bool { return f.art != nil && f.art(target) }

func (f imgFake) ImageTargets(card Card, last *Value) []string {
	var o struct {
		Label string `json:"label"`
	}
	_ = json.Unmarshal(card.Options, &o)
	out := append([]string{o.Label}, f.extra...)
	if last != nil {
		var d struct {
			Items []struct {
				Title string `json:"title"`
			} `json:"items"`
		}
		_ = json.Unmarshal(last.Data, &d)
		for _, it := range d.Items {
			out = append(out, it.Title)
		}
	}
	return out
}

// LiveTarget: only the saved "label" target is live; item images are not.
func (f imgFake) LiveTarget(card Card, target string) bool {
	var o struct {
		Label string `json:"label"`
	}
	_ = json.Unmarshal(card.Options, &o)
	return target == o.Label
}

func (f imgFake) ImageURL(card Card, target string) (*url.URL, error) {
	if f.url != nil {
		return f.url(card, target)
	}
	var o struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(card.Connection.Options, &o); err != nil {
		return nil, err
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, err
	}
	return u.JoinPath("img", target), nil
}

// imageSetup is a fetcher with one built-in image integration "demo" whose
// connection points at srv, and a card naming target "cam".
type imageSetup struct {
	f    *Fetcher
	reg  *Registry
	card Card
	clk  *clock
}

func newImageSetup(t *testing.T, srv *httptest.Server, sspec *SecretSpec, src SecretSource, fake imgFake) imageSetup {
	t.Helper()
	m := connManifest()
	m.Connection.Secret = nil
	if sspec != nil {
		s := *sspec
		s.LabelKey, s.HelpKey = "s.label", "s.help"
		m.Connection.Secret = &s
	}
	fake.m = m
	if fake.fetch == nil {
		fake.fetch = func(context.Context, Card, Env) (Value, error) { return listValue("evt-1"), nil }
	}
	reg, err := NewRegistry(fake)
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	f := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: clk.now, Secrets: src})
	opts, _ := json.Marshal(map[string]string{"url": srv.URL})
	conn := Connection{ID: "c1", Options: opts, Origin: origin(t, srv.URL)}
	if s, ok := secretOf(src, "c1"); ok {
		conn.SecretRev = s.Rev
	}
	card := Card{Type: "demo.card", Options: json.RawMessage(`{"label":"cam"}`), Connection: &conn}
	return imageSetup{f: f, reg: reg, card: card, clk: clk}
}

func secretOf(src SecretSource, id string) (Secret, bool) {
	if src == nil {
		return Secret{}, false
	}
	return src.Secret(id)
}

func (s imageSetup) image(t *testing.T, target string) (Image, *ErrorInfo) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return s.f.Image(ctx, s.reg, s.card, target)
}

// counting serves body with typ at every path and counts requests.
func counting(body []byte, typ string, n *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.Header().Set("Content-Type", typ)
		_, _ = w.Write(body)
	}))
}

// AC1: images only for built-ins.
func TestRegistryImagerBuiltinsOnly(t *testing.T) {
	m := connManifest()
	m.Connection.Secret = nil
	builtin := imgFake{connFake: connFake{m: m}}
	plugin := imgFake{connFake: connFake{m: m}}
	plugin.m.ID, plugin.m.Cards = "plug", slices.Clone(m.Cards)
	plugin.m.Cards[0].Type = "plug.card"
	reg, err := NewRegistryWithPlugins([]Integration{builtin, stub{goodManifestWith("other")}}, []Integration{plugin})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Imager("demo.card"); !ok {
		t.Error("built-in imager not returned")
	}
	if _, ok := reg.Imager("plug.card"); ok {
		t.Error("plugin imager returned")
	}
	if _, ok := reg.Imager("other.card"); ok {
		t.Error("integration without images returned")
	}
	if _, ok := reg.Imager("nope.card"); ok {
		t.Error("unknown type returned")
	}
	var nilReg *Registry
	if _, ok := nilReg.Imager("demo.card"); ok {
		t.Error("nil registry returned an imager")
	}
}

func goodManifestWith(id string) Manifest {
	m := goodManifest()
	m.ID = id
	m.Cards = slices.Clone(m.Cards)
	m.Cards[0].Type = id + ".card"
	return m
}

// AC1: Last is the cached value without fetching.
func TestFetcherLast(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	var fetches atomic.Int32
	s := newImageSetup(t, srv, nil, nil, imgFake{connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
		fetches.Add(1)
		return listValue("evt-1"), nil
	}}})
	if v := s.f.Last(s.reg, s.card); v != nil {
		t.Fatalf("Last before any fetch = %v", v)
	}
	if fetches.Load() != 0 {
		t.Fatal("Last fetched")
	}
	wait(t, s.f.Start(s.card))
	v := s.f.Last(s.reg, s.card)
	if v == nil || !strings.Contains(string(v.Data), "evt-1") {
		t.Fatalf("Last = %v", v)
	}
	// Stale values are still returned.
	s.clk.add(48 * time.Hour)
	if s.f.Last(s.reg, s.card) == nil {
		t.Error("stale value not returned")
	}
}

// AC2: checks on the bytes and the upstream answer.
func TestFetcherImageChecks(t *testing.T) {
	big := append(append([]byte{}, jpegBytes[:3]...), bytes.Repeat([]byte{0}, MaxImageBytes-2)...)
	exact := append(append([]byte{}, jpegBytes[:3]...), bytes.Repeat([]byte{0}, MaxImageBytes-3)...)
	tests := []struct {
		name     string
		status   int
		ctype    string
		body     []byte
		wantType string
		wantCode string
		wantHTTP int
	}{
		{"jpeg", 200, "image/jpeg", jpegBytes, "image/jpeg", "", 0},
		{"png", 200, "image/png", pngBytes, "image/png", "", 0},
		{"webp", 200, "image/webp", webpBytes, "image/webp", "", 0},
		{"jpeg sent as text/html", 200, "text/html", jpegBytes, "image/jpeg", "", 0},
		{"exactly 2 MiB", 200, "image/jpeg", exact, "image/jpeg", "", 0},
		{"svg", 200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "", CodeUnsupportedImage, 0},
		{"html sent as image/jpeg", 200, "image/jpeg", []byte("<!doctype html><script>alert(1)</script>"), "", CodeUnsupportedImage, 0},
		{"gif", 200, "image/gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), "", CodeUnsupportedImage, 0},
		{"riff that is not webp", 200, "image/webp", []byte("RIFF\x1a\x00\x00\x00WAVEfmt "), "", CodeUnsupportedImage, 0},
		{"empty", 200, "image/jpeg", nil, "", CodeUnsupportedImage, 0},
		{"over 2 MiB", 200, "image/jpeg", big, "", CodeInvalidResponse, 0},
		{"401", 401, "text/plain", []byte("no"), "", CodeUpstreamUnauthorized, 401},
		{"403", 403, "text/plain", []byte("no"), "", CodeUpstreamUnauthorized, 403},
		{"404", 404, "text/plain", []byte("no"), "", CodeUpstreamStatus, 404},
		{"500 with an image body", 500, "image/jpeg", jpegBytes, "", CodeUpstreamStatus, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.ctype)
				w.WriteHeader(tt.status)
				_, _ = w.Write(tt.body)
			}))
			defer srv.Close()
			s := newImageSetup(t, srv, nil, nil, imgFake{})
			img, info := s.image(t, "cam")
			if tt.wantCode != "" {
				if info == nil || info.Code != tt.wantCode || info.Status != tt.wantHTTP {
					t.Fatalf("got %+v, want code %s status %d", info, tt.wantCode, tt.wantHTTP)
				}
				if img.Body != nil {
					t.Error("body returned with an error")
				}
				return
			}
			if info != nil {
				t.Fatalf("unexpected error %+v", info)
			}
			if img.Type != tt.wantType || !bytes.Equal(img.Body, tt.body) {
				t.Errorf("got type %q, %d bytes", img.Type, len(img.Body))
			}
		})
	}
}

// AC2: the request NaviDock sends, and redirects not followed.
func TestFetcherImageRequest(t *testing.T) {
	var landed atomic.Int32
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.add(r)
		switch r.URL.Path {
		case "/img/cam":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Set-Cookie", "frigate=1")
			_, _ = w.Write(jpegBytes)
		case "/img/evt-1":
			http.Redirect(w, r, "/landed", http.StatusFound)
		case "/landed":
			landed.Add(1)
			_, _ = w.Write(jpegBytes)
		}
	}))
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})
	if _, info := s.image(t, "cam"); info != nil {
		t.Fatal(info)
	}
	r := got.get()[0]
	if r.Method != http.MethodGet || r.URL.Path != "/img/cam" || r.Header.Get("Accept") != "image/jpeg, image/png, image/webp" ||
		r.Header.Get("User-Agent") != "NaviDock/test" || r.Header.Get("Authorization") != "" {
		t.Errorf("request %s %s, headers %v", r.Method, r.URL, r.Header)
	}

	wait(t, s.f.Start(s.card)) // evt-1 becomes a target through the value
	_, info := s.image(t, "evt-1")
	if info == nil || info.Code != CodeUpstreamStatus || info.Status != http.StatusFound {
		t.Errorf("redirect: got %+v", info)
	}
	if landed.Load() != 0 {
		t.Error("redirect followed")
	}
}

// AC2: refusals before any request.
func TestFetcherImageRefusesWithoutRequest(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	other := counting(jpegBytes, "image/jpeg", &n)
	defer other.Close()

	t.Run("target not offered", func(t *testing.T) {
		s := newImageSetup(t, srv, nil, nil, imgFake{})
		for _, target := range []string{"evt-1", "other", "", "../cam"} {
			if _, info := s.image(t, target); info == nil || info.Code != CodeNotFound {
				t.Errorf("%q: got %+v", target, info)
			}
		}
	})
	t.Run("not an image card", func(t *testing.T) {
		s := newImageSetup(t, srv, nil, nil, imgFake{})
		c := s.card
		c.Type = "demo.nope"
		if _, info := s.f.Image(t.Context(), s.reg, c, "cam"); info == nil || info.Code != CodeNotFound {
			t.Errorf("got %+v", info)
		}
	})
	t.Run("URL on another origin", func(t *testing.T) {
		s := newImageSetup(t, srv, nil, nil, imgFake{url: func(Card, string) (*url.URL, error) {
			return url.Parse(other.URL + "/img/cam")
		}})
		if _, info := s.image(t, "cam"); info == nil || info.Code != CodeInvalidResponse {
			t.Errorf("got %+v", info)
		}
	})
	t.Run("URL error", func(t *testing.T) {
		s := newImageSetup(t, srv, nil, nil, imgFake{url: func(Card, string) (*url.URL, error) {
			return nil, errors.New("bad")
		}})
		if _, info := s.image(t, "cam"); info == nil || info.Code != CodeInvalidResponse {
			t.Errorf("got %+v", info)
		}
	})
	t.Run("URL panics", func(t *testing.T) {
		s := newImageSetup(t, srv, nil, nil, imgFake{url: func(Card, string) (*url.URL, error) {
			panic("boom")
		}})
		if _, info := s.image(t, "cam"); info == nil || info.Code != CodeInvalidResponse {
			t.Errorf("got %+v", info)
		}
	})
	t.Run("missing required secret", func(t *testing.T) {
		s := newImageSetup(t, srv, &SecretSpec{In: SecretInHeader, Name: "Authorization", Prefix: "Bearer "}, secretMap{}, imgFake{})
		if _, info := s.image(t, "cam"); info == nil || info.Code != CodeMissingSecret {
			t.Errorf("got %+v", info)
		}
	})
	if n.Load() != 0 {
		t.Errorf("%d upstream requests", n.Load())
	}
}

// AC2: the bound secret goes with the image request, only to its origin.
func TestFetcherImageSecret(t *testing.T) {
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.add(r)
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()
	spec := &SecretSpec{In: SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true}
	src := secretMap{"c1": {Integration: "demo", Origin: origin(t, srv.URL), Value: "tok", Rev: "r1"}}
	s := newImageSetup(t, srv, spec, src, imgFake{})
	if _, info := s.image(t, "cam"); info != nil {
		t.Fatal(info)
	}
	if a := got.get()[0].Header.Get("Authorization"); a != "Bearer tok" {
		t.Errorf("Authorization = %q", a)
	}
	// Optional and not saved: no header.
	s = newImageSetup(t, srv, spec, secretMap{}, imgFake{})
	if _, info := s.image(t, "cam"); info != nil {
		t.Fatal(info)
	}
	if a := got.get()[1].Header.Get("Authorization"); a != "" {
		t.Errorf("Authorization without a secret = %q", a)
	}
}

// AC3: the 5 s shared cache, single flight, failures cached too.
func TestFetcherImageCache(t *testing.T) {
	var n atomic.Int32
	release := make(chan struct{})
	status := atomic.Int32{}
	status.Store(200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		<-release
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})

	// Five concurrent viewers share one request.
	var wg sync.WaitGroup
	errs := make(chan *ErrorInfo, 5)
	for range 5 {
		wg.Go(func() {
			_, info := s.image(t, "cam")
			errs <- info
		})
	}
	for n.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for info := range errs {
		if info != nil {
			t.Fatal(info)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("concurrent requests: %d upstream requests", n.Load())
	}
	s.clk.add(4 * time.Second)
	s.image(t, "cam")
	if n.Load() != 1 {
		t.Fatalf("within 5 s: %d upstream requests", n.Load())
	}
	s.clk.add(time.Second)
	status.Store(500)
	if _, info := s.image(t, "cam"); info == nil || info.Code != CodeUpstreamStatus {
		t.Fatalf("after 5 s: got %+v", info)
	}
	if n.Load() != 2 {
		t.Fatalf("after 5 s: %d upstream requests", n.Load())
	}
	// The failure is cached too.
	status.Store(200)
	s.clk.add(time.Second)
	if _, info := s.image(t, "cam"); info == nil {
		t.Fatal("cached failure not served")
	}
	if n.Load() != 2 {
		t.Fatalf("failure not cached: %d upstream requests", n.Load())
	}

	// Another secret revision is another entry.
	c2 := *s.card.Connection
	c2.SecretRev = "r2"
	card2 := s.card
	card2.Connection = &c2
	if _, info := s.f.Image(t.Context(), s.reg, card2, "cam"); info != nil {
		t.Fatal(info)
	}
	if n.Load() != 3 {
		t.Fatalf("other secret revision: %d upstream requests", n.Load())
	}
}

// AC3: at most two upstream image requests at once.
func TestFetcherImageConcurrency(t *testing.T) {
	var cur, peak atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c := cur.Add(1)
		for {
			p := peak.Load()
			if c <= p || peak.CompareAndSwap(p, c) {
				break
			}
		}
		<-release
		cur.Add(-1)
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	titles := make([]string, 6)
	for i := range titles {
		titles[i] = fmt.Sprintf(`{"title":"t%d"}`, i)
	}
	s := newImageSetup(t, srv, nil, nil, imgFake{connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: json.RawMessage(`{"items":[` + strings.Join(titles, ",") + `]}`)}, nil
	}}})
	wait(t, s.f.Start(s.card))
	var wg sync.WaitGroup
	for i := range titles {
		wg.Go(func() {
			if _, info := s.image(t, fmt.Sprintf("t%d", i)); info != nil {
				t.Error(info)
			}
		})
	}
	for cur.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if c := cur.Load(); c != 2 {
		t.Errorf("%d requests at once, want 2", c)
	}
	close(release)
	wg.Wait()
	if p := peak.Load(); p != 2 {
		t.Errorf("peak %d, want 2", p)
	}
}

// AC3: a caller that goes away stops waiting; the fetch still fills the cache.
func TestFetcherImageCallerGoesAway(t *testing.T) {
	var n atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		<-release
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for n.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	if _, info := s.f.Image(ctx, s.reg, s.card, "cam"); info == nil {
		t.Fatal("no error for a caller that went away")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, info := s.image(t, "cam"); info == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cache never filled")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n.Load() != 1 {
		t.Errorf("%d upstream requests", n.Load())
	}
}

// AC3: the cache keeps at most maxImageEntries and drops expired ones.
func TestFetcherImageCacheBounded(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	titles := make([]string, maxImageEntries+8)
	for i := range titles {
		titles[i] = fmt.Sprintf(`{"title":"t%d"}`, i)
	}
	s := newImageSetup(t, srv, nil, nil, imgFake{connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: json.RawMessage(`{"items":[` + strings.Join(titles, ",") + `]}`)}, nil
	}}})
	wait(t, s.f.Start(s.card))
	for i := range titles {
		if _, info := s.image(t, fmt.Sprintf("t%d", i)); info != nil {
			t.Fatal(info)
		}
	}
	if got := s.f.ImageEntries(); got > maxImageEntries {
		t.Errorf("%d entries, cap %d", got, maxImageEntries)
	}
	s.clk.add(imageCacheTTL)
	s.image(t, "cam")
	if got := s.f.ImageEntries(); got != 1 {
		t.Errorf("%d entries after expiry, want 1", got)
	}
}

// M6e AC1: a live request gets a frame whose fetch started < 2 s ago, else
// one new fetch replaces the shared entry; normal requests keep the 5 s cache.
func TestFetcherLiveImage(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})
	live := func() {
		t.Helper()
		if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "cam"); info != nil {
			t.Fatal(info)
		}
	}
	steps := []struct {
		name    string
		advance time.Duration
		live    bool
		want    int32
	}{
		{"first live request fetches", 0, true, 1},
		{"live within 2 s is cached", liveImageInterval - time.Millisecond, true, 1},
		{"live after 2 s fetches again", time.Millisecond, true, 2},
		{"normal request gets the live frame", time.Second, false, 2},
		{"normal request keeps the 5 s cache", imageCacheTTL - time.Second - time.Millisecond, false, 2},
		{"live after 2 s again", 0, true, 3},
		{"normal request after 5 s fetches", imageCacheTTL, false, 4},
		{"live right after a normal fetch is cached", time.Second, true, 4},
	}
	for _, st := range steps {
		s.clk.add(st.advance)
		if st.live {
			live()
		} else if _, info := s.image(t, "cam"); info != nil {
			t.Fatal(info)
		}
		if got := n.Load(); got != st.want {
			t.Fatalf("%s: %d upstream requests, want %d", st.name, got, st.want)
		}
	}
	// Targets the card does not offer are not_found, without a request.
	if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "other"); info == nil || info.Code != CodeNotFound {
		t.Fatalf("other target: %+v", info)
	}
	if n.Load() != 4 {
		t.Fatalf("not_found sent a request")
	}
}

// M6e AC1: live is only honoured for targets the Imager reports as live; an
// item image (an event thumbnail) keeps the 5 s cache, and so does every
// target of an Imager without LiveTarget.
func TestFetcherLiveImageOnlyLiveTargets(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})
	wait(t, s.f.Start(s.card)) // offers the item image "evt-1"
	for range 2 {
		if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "evt-1"); info != nil {
			t.Fatal(info)
		}
		s.clk.add(imageCacheTTL - liveImageInterval/2 - time.Millisecond)
	}
	if n.Load() != 1 {
		t.Fatalf("live on a non-live target: %d upstream requests within 5 s, want 1", n.Load())
	}

	// An Imager without LiveTarget: never live.
	var m atomic.Int32
	srv2 := counting(jpegBytes, "image/jpeg", &m)
	defer srv2.Close()
	s2 := newImageSetup(t, srv2, nil, nil, imgFake{})
	reg, err := NewRegistry(plainImager{s2.reg.byType["demo.card"].impl.(imgFake)})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, info := s2.f.LiveImage(t.Context(), reg, s2.card, "cam"); info != nil {
			t.Fatal(info)
		}
		s2.clk.add(liveImageInterval)
	}
	if m.Load() != 1 {
		t.Fatalf("Imager without LiveTarget: %d upstream requests within 5 s, want 1", m.Load())
	}
}

// plainImager is imgFake without LiveTarget.
type plainImager struct{ f imgFake }

func (p plainImager) Manifest() Manifest { return p.f.Manifest() }
func (p plainImager) Fetch(ctx context.Context, c Card, e Env) (Value, error) {
	return p.f.Fetch(ctx, c, e)
}
func (p plainImager) ImageTargets(c Card, last *Value) []string   { return p.f.ImageTargets(c, last) }
func (p plainImager) ImageURL(c Card, t string) (*url.URL, error) { return p.f.ImageURL(c, t) }

// M6e AC1: concurrent live viewers share one running fetch.
func TestFetcherLiveImageShared(t *testing.T) {
	var n atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		<-release
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	s := newImageSetup(t, srv, nil, nil, imgFake{})
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "cam"); info != nil {
			t.Error(info)
		}
	})
	for n.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	// A running fetch is shared even once it started ≥ 2 s ago: this caller
	// waits for it (and gives up) instead of starting another.
	s.clk.add(3 * liveImageInterval)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, info := s.f.LiveImage(ctx, s.reg, s.card, "cam"); info == nil || info.Code != CodeUpstreamTimeout {
		t.Errorf("caller waiting on the running fetch: %+v", info)
	}
	close(release)
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("%d upstream requests, want 1", n.Load())
	}
}

// M6e AC1: at the cap, a live fetch replaces its own entry and never evicts
// another fresh image.
func TestFetcherLiveImageAtCap(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	titles := make([]string, maxImageEntries-1)
	for i := range titles {
		titles[i] = fmt.Sprintf(`{"title":"t%d"}`, i)
	}
	s := newImageSetup(t, srv, nil, nil, imgFake{connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: json.RawMessage(`{"items":[` + strings.Join(titles, ",") + `]}`)}, nil
	}}})
	wait(t, s.f.Start(s.card))
	// The other images are older than "cam": evicting the oldest finished
	// entry at the cap would drop one of them, not "cam".
	for i := range titles {
		if _, info := s.image(t, fmt.Sprintf("t%d", i)); info != nil {
			t.Fatal(info)
		}
		s.clk.add(time.Millisecond)
	}
	s.image(t, "cam")
	if got := s.f.ImageEntries(); got != maxImageEntries {
		t.Fatalf("%d entries, want %d", got, maxImageEntries)
	}
	s.clk.add(liveImageInterval)
	before := n.Load()
	if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "cam"); info != nil {
		t.Fatalf("live refetch at the cap: %+v", info)
	}
	if got := n.Load(); got != before+1 {
		t.Fatalf("live refetch at the cap: %d upstream requests, want 1", got-before)
	}
	if got := s.f.ImageEntries(); got != maxImageEntries {
		t.Fatalf("%d entries after the live refetch, want %d", got, maxImageEntries)
	}
	before = n.Load()
	for i := range titles {
		s.image(t, fmt.Sprintf("t%d", i))
	}
	if got := n.Load(); got != before {
		t.Errorf("%d images refetched: the live fetch evicted another entry", got-before)
	}
}

func TestSniffImage(t *testing.T) {
	tests := map[string]string{
		string(jpegBytes):         "image/jpeg",
		string(pngBytes):          "image/png",
		string(webpBytes):         "image/webp",
		"\xFF\xD8":                "",
		"\x89PNG\r\n\x1a":         "",
		"RIFF\x00\x00\x00\x00WEB": "",
		"<svg>":                   "",
		"":                        "",
	}
	for in, want := range tests {
		if got := SniffImage([]byte(in)); got != want {
			t.Errorf("SniffImage(%q) = %q, want %q", in, got, want)
		}
	}
}

// AC3: against a slow upstream, running fetches count towards the cap (new
// images are refused as busy, never cached), and the deadline also bounds
// the wait for a slot. How many requests reach the upstream is not checked
// here (TestFetcherImageConcurrency does): a queued fetch freed by a timed-out
// one may still send with a few milliseconds left.
func TestFetcherImageCapAndDeadlineWithSlowUpstream(t *testing.T) {
	old := imageDeadline
	imageDeadline = 300 * time.Millisecond
	defer func() { imageDeadline = old }()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	defer close(release) // release is only ever closed: no send can race it
	n := maxImageEntries + 8
	titles := make([]string, n)
	for i := range titles {
		titles[i] = fmt.Sprintf(`{"title":"t%d"}`, i)
	}
	s := newImageSetup(t, srv, nil, nil, imgFake{connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: json.RawMessage(`{"items":[` + strings.Join(titles, ",") + `]}`)}, nil
	}}})
	wait(t, s.f.Start(s.card))

	var wg sync.WaitGroup
	codes := make(chan string, n)
	start := time.Now()
	for i := range n {
		wg.Go(func() {
			_, info := s.image(t, fmt.Sprintf("t%d", i))
			if info == nil {
				codes <- "ok"
				return
			}
			codes <- info.Code
		})
	}
	wg.Wait()
	close(codes)
	count := map[string]int{}
	for c := range codes {
		count[c]++
	}
	if count[CodeImagesBusy] != n-maxImageEntries || count[CodeUpstreamTimeout] != maxImageEntries {
		t.Errorf("results %v, want %d busy and %d timeouts", count, n-maxImageEntries, maxImageEntries)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("waiting for a slot was not bounded by the deadline: %v", d)
	}
	if e := s.f.ImageEntries(); e > maxImageEntries {
		t.Errorf("%d entries, cap %d", e, maxImageEntries)
	}
	// Busy refusals are not cached: once the timed-out entries expire, a
	// refused image is fetched again (and times out against this upstream).
	s.clk.add(imageCacheTTL)
	if _, info := s.image(t, fmt.Sprintf("t%d", n-1)); info == nil || info.Code != CodeUpstreamTimeout {
		t.Errorf("after the entries expired: %+v, want a fetch that times out", info)
	}
}

// A fetch that finishes while the cache is full of running ones stays cached
// for imageCacheTTL: eviction at the cap happens on insert only.
func TestFetcherImageFinishedEntryKeptAtCap(t *testing.T) {
	release := make(chan struct{})
	var urls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	n := maxImageEntries - 1
	titles := []string{`{"title":"bad"}`}
	for i := range n {
		titles = append(titles, fmt.Sprintf(`{"title":"t%d"}`, i))
	}
	s := newImageSetup(t, srv, nil, nil, imgFake{
		connFake: connFake{fetch: func(context.Context, Card, Env) (Value, error) {
			return Value{Data: json.RawMessage(`{"items":[` + strings.Join(titles, ",") + `]}`)}, nil
		}},
		url: func(_ Card, target string) (*url.URL, error) {
			if target == "bad" {
				urls.Add(1)
				return nil, errors.New("no url")
			}
			u, err := url.Parse(srv.URL)
			if err != nil {
				return nil, err
			}
			return u.JoinPath("img", target), nil
		},
	})
	wait(t, s.f.Start(s.card))

	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(release)
	for i := range n {
		wg.Go(func() { s.image(t, fmt.Sprintf("t%d", i)) })
	}
	for s.f.ImageEntries() < n {
		time.Sleep(time.Millisecond)
	}
	// The 32nd entry fills the cache and finishes at once, without a slot.
	for range 2 {
		if _, info := s.image(t, "bad"); info == nil {
			t.Fatal("bad image: no error")
		}
	}
	if got := urls.Load(); got != 1 {
		t.Errorf("bad image built %d times, want 1 (cached)", got)
	}
	if got := s.f.ImageEntries(); got != maxImageEntries {
		t.Errorf("%d entries, want %d", got, maxImageEntries)
	}
}
