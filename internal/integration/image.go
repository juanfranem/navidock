package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"time"
)

// Image limits (ADR 0047, ADR 0033 Q6 = A).
const (
	// MaxImageBytes is the largest image served.
	MaxImageBytes       = 2 << 20
	maxConcurrentImages = 2
	imageCacheTTL       = 5 * time.Second
	maxImageEntries     = 32
	// liveImageInterval: a live request (ADR 0048, ADR 0033 Q8 = A) gets a
	// new image once the cached one's fetch started this long ago.
	liveImageInterval = 2 * time.Second

	// Artwork (ADR 0064 Decision 6): images that do not change for a given
	// target are kept longer and apart from camera images, with caps of their
	// own, so neither kind can starve or evict the other.
	artworkTTL        = time.Hour
	artworkFailureTTL = 30 * time.Second
	maxArtworkEntries = 96
	maxArtworkBytes   = 4 << 20
	// maxArtworkFetches bounds the artwork fetches running at once (waiting
	// for one of the maxConcurrentImages upstream slots included).
	maxArtworkFetches = 32
)

// imageDeadline bounds one image fetch, the wait for a free slot included;
// a variable for tests.
var imageDeadline = 10 * time.Second

// Image error codes (ADR 0047).
const (
	// CodeNotFound: no such image for the card (unknown card, card type
	// without images, or a target the card does not offer).
	CodeNotFound = "not_found"
	// CodeUnsupportedImage: the upstream answered something that is not a
	// JPEG, PNG or WebP image.
	CodeUnsupportedImage = "unsupported_image"
	// CodeImagesBusy: maxImageEntries image fetches are already running; no
	// new one is started (not cached).
	CodeImagesBusy = "busy"
)

// ImageTargetPattern is what an image target may look like: safe as one path
// segment (no "/", never "." or ".."), short (ADR 0047).
var ImageTargetPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Imager is implemented by built-in integrations whose cards show images
// upstream holds (camera snapshots, event thumbnails, ADR 0047). The host
// fetches, checks and serves the bytes; the integration only says which
// targets a card has and where their images are.
type Imager interface {
	// ImageTargets returns the targets of card whose image may be served,
	// from its saved options and/or last, its last fetched value (nil if
	// none). Pure: no I/O.
	ImageTargets(card Card, last *Value) []string
	// ImageURL returns the upstream URL of target's image; target was
	// already checked against ImageTargets. Pure: no I/O. The URL must be on
	// the card connection's origin.
	ImageURL(card Card, target string) (*url.URL, error)
}

// LiveImager is optionally implemented by an Imager whose targets include
// images that change (camera snapshots, ADR 0048). Only for those does a
// live request refetch after liveImageInterval; every other target (and
// every target of an Imager without this method) keeps the normal cache.
type LiveImager interface {
	// LiveTarget reports whether target of card is a live image. Pure.
	LiveTarget(card Card, target string) bool
}

// ArtworkImager is optionally implemented by an Imager whose targets include
// artwork: images that do not change for a given target (posters, covers).
// The host caches those longer and apart from other images (ADR 0064).
type ArtworkImager interface {
	// ArtworkTarget reports whether target of card is artwork. Pure.
	ArtworkTarget(card Card, target string) bool
}

// Imager returns the image source of cardType's integration, only for
// built-in integrations: a plugin implementing the interface is ignored.
func (r *Registry) Imager(cardType string) (Imager, bool) {
	if r == nil {
		return nil, false
	}
	e, ok := r.byType[cardType]
	if !ok || !e.builtin {
		return nil, false
	}
	im, ok := e.impl.(Imager)
	return im, ok
}

// Image is a checked image: its bytes and the type sniffed from them.
type Image struct {
	Type string
	Body []byte
}

// imageCall is one image fetch, shared by every caller asking for the same
// image while it runs and for imageCacheTTL after it finished.
type imageCall struct {
	done     chan struct{}
	started  time.Time
	finished bool // under Fetcher.mu
	at       time.Time
	img      Image
	err      *ErrorInfo
	// art: an artwork target (ArtworkImager), cached by the artwork rules.
	art bool
	// served: when it was last asked for (artwork eviction order).
	served time.Time
}

// ttl is how long a finished entry is served.
func (c *imageCall) ttl() time.Duration {
	switch {
	case !c.art:
		return imageCacheTTL
	case c.err != nil:
		return artworkFailureTTL
	}
	return artworkTTL
}

// SniffImage returns the type of an image from its first bytes: JPEG, PNG
// or WebP, "" for anything else (ADR 0033 Q6 = A).
func SniffImage(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\xFF\xD8\xFF")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// Image returns the image of target on card (ADR 0047): not_found, with no
// request, unless card's integration is a built-in Imager offering target
// for the card and its cached value. The same image is fetched once and
// shared for imageCacheTTL, failures included; at most maxConcurrentImages
// upstream requests run at once, and at most maxImageEntries images are
// cached or running (busy when all of them run). ctx only bounds the wait: a
// fetch that started keeps running and fills the cache.
func (f *Fetcher) Image(ctx context.Context, reg *Registry, card Card, target string) (Image, *ErrorInfo) {
	return f.image(ctx, reg, card, target, false)
}

// LiveImage is Image for the live camera view (ADR 0048): for a target its
// Imager reports as live (LiveImager), the cached image is also refetched
// once its fetch started liveImageInterval ago, so one image is fetched
// upstream at most every liveImageInterval per (card key, target), however
// many viewers ask. The new fetch replaces the shared entry in place (the
// cache does not grow, so it is never busy and evicts nothing); a running
// fetch is always shared. Other targets get Image.
func (f *Fetcher) LiveImage(ctx context.Context, reg *Registry, card Card, target string) (Image, *ErrorInfo) {
	return f.image(ctx, reg, card, target, true)
}

func (f *Fetcher) image(ctx context.Context, reg *Registry, card Card, target string, live bool) (Image, *ErrorInfo) {
	imager, ok := reg.Imager(card.Type)
	if !ok || !slices.Contains(imager.ImageTargets(card, f.Last(reg, card)), target) {
		return Image{}, &ErrorInfo{Code: CodeNotFound, At: f.now().UTC()}
	}
	art := false
	if ai, ok := imager.(ArtworkImager); ok {
		art = ai.ArtworkTarget(card, target)
	}
	if li, ok := imager.(LiveImager); !ok || art || !li.LiveTarget(card, target) {
		live = false // artwork is never refetched for a live viewer
	}
	key := Key(card, reg.Version(card.Type)) + "\x00" + target
	f.mu.Lock()
	now := f.now()
	c := f.images[key]
	switch {
	case c != nil && c.finished && now.Sub(c.at) < c.ttl() && live && now.Sub(c.started) >= liveImageInterval:
		// A live refetch of a cached image takes its place: the cache does
		// not grow, so no other image is evicted and it is never busy.
		c = &imageCall{done: make(chan struct{}), started: now, served: now}
		f.images[key] = c
		go f.runImage(reg, card, imager, target, c)
	case c == nil || c.finished && now.Sub(c.at) >= c.ttl():
		if !f.makeRoom(now, art) {
			f.mu.Unlock()
			return Image{}, &ErrorInfo{Code: CodeImagesBusy, At: now.UTC()}
		}
		c = &imageCall{done: make(chan struct{}), started: now, served: now, art: art}
		f.images[key] = c
		go f.runImage(reg, card, imager, target, c)
	default:
		c.served = now
	}
	f.mu.Unlock()
	select {
	case <-c.done:
		return c.img, c.err
	case <-ctx.Done():
		return Image{}, errorInfo(ctx.Err(), f.now())
	}
}

// pruneExpired drops finished entries past their ttl. Called with f.mu held.
func (f *Fetcher) pruneExpired(now time.Time) {
	for k, c := range f.images {
		if c.finished && now.Sub(c.at) >= c.ttl() {
			delete(f.images, k)
		}
	}
}

// count returns how many entries of one kind (artwork or not) exist and how
// many of them still run. Called with f.mu held.
func (f *Fetcher) count(art bool) (total, running int) {
	for _, c := range f.images {
		if c.art == art {
			total++
			if !c.finished {
				running++
			}
		}
	}
	return total, running
}

// evictOldest drops the finished entry of one kind that was served least
// recently (artwork) or fetched longest ago (other images), except keep; false
// if there is none (all in flight). Called with f.mu held.
func (f *Fetcher) evictOldest(art bool, keep *imageCall) bool {
	oldest := ""
	var oc *imageCall
	for k, c := range f.images {
		if c.art != art || !c.finished || c == keep {
			continue
		}
		t, ot := c.at, time.Time{}
		if art {
			t = c.served
		}
		if oc != nil {
			ot = oc.at
			if art {
				ot = oc.served
			}
		}
		if oc == nil || t.Before(ot) {
			oldest, oc = k, c
		}
	}
	if oc == nil {
		return false
	}
	delete(f.images, oldest)
	return true
}

// makeRoom makes room for a new entry of one kind: expired entries go and,
// at the kind's cap, the oldest finished ones; entries still running are never
// dropped, so the map may stay full of them. It reports false when no entry
// may start: too many fetches of the kind run (busy). Artwork and other images
// never evict each other. Called with f.mu held, on insert only.
func (f *Fetcher) makeRoom(now time.Time, art bool) bool {
	f.pruneExpired(now)
	limit := maxImageEntries
	if art {
		limit = maxArtworkEntries
	}
	for {
		total, running := f.count(art)
		if art && running >= maxArtworkFetches {
			return false
		}
		if total < limit {
			return true
		}
		if !f.evictOldest(art, nil) {
			return false // all in flight
		}
	}
}

// artworkBytes is the size of the finished artwork images held. Called with
// f.mu held.
func (f *Fetcher) artworkBytes() int {
	n := 0
	for _, c := range f.images {
		if c.art && c.finished {
			n += len(c.img.Body)
		}
	}
	return n
}

// ImageEntries is the number of cached or running image fetches, for tests
// that need to know when the cache is full.
func (f *Fetcher) ImageEntries() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.images)
}

// ArtworkEntries is the number of cached or running artwork fetches and the
// bytes of the finished ones, for tests.
func (f *Fetcher) ArtworkEntries() (entries, size int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, _ = f.count(true)
	return entries, f.artworkBytes()
}

func (f *Fetcher) runImage(reg *Registry, card Card, imager Imager, target string, c *imageCall) {
	img, err := f.fetchImage(reg, card, imager, target, c.art)
	f.mu.Lock()
	defer f.mu.Unlock()
	c.at, c.finished = f.now(), true
	if c.art && errors.Is(err, errNoSlot) {
		// Artwork that only waited for an upstream slot is not a failure of
		// the image: whoever waits on c gets the timeout, nobody after them
		// finds it cached for artworkFailureTTL.
		for k, e := range f.images {
			if e == c {
				delete(f.images, k)
			}
		}
	}
	// Expired entries only: cap eviction here could drop this entry, or
	// another fresh one, right after it finished. The exception is the bytes
	// of artwork, which are only known now: the least recently served other
	// artwork goes until the cap holds.
	f.pruneExpired(c.at)
	if err != nil {
		c.err = errorInfo(err, c.at)
	} else {
		c.img = img
	}
	if c.art {
		for f.artworkBytes() > maxArtworkBytes {
			if !f.evictOldest(true, c) {
				break
			}
		}
	}
	close(c.done)
}

var errNoSlot = errors.New("no free upstream image slot")

var errOtherOrigin = errors.New("image URL is not on the connection's origin")

// fetchImage sends the one request of an image: the client rules of a fetch
// (outbound guard, TLS skip only for the connection, secret injected only to
// its origin), no redirects, the image semaphore and the deadline (which
// also bounds the wait for a slot), then the size and magic-byte checks. Nothing of the response but the bytes is kept.
func (f *Fetcher) fetchImage(reg *Registry, card Card, imager Imager, target string, art bool) (img Image, err error) {
	defer func() {
		if p := recover(); p != nil {
			img, err = Image{}, &Error{Code: CodeInvalidResponse, Err: fmt.Errorf("image panicked: %v", p)}
		}
	}()
	u, err := imager.ImageURL(card, target)
	if err != nil {
		return Image{}, &Error{Code: CodeInvalidResponse, Err: err}
	}
	if o, ok := Origin(u); card.Connection == nil || !ok || o != card.Connection.Origin {
		return Image{}, &Error{Code: CodeInvalidResponse, Err: errOtherOrigin}
	}
	id, _, _ := SplitType(card.Type)
	sec, err := f.bind(id, secretRuleOf(reg, card.Type), card.Connection)
	if err != nil {
		return Image{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), imageDeadline)
	defer cancel()
	// Artwork takes its own slot first, which leaves one upstream slot for
	// other images. Waiting too long for a slot is a timeout of the queue
	// (errNoSlot), not a failure of the image.
	if art {
		select {
		case f.artworkSem <- struct{}{}:
			defer func() { <-f.artworkSem }()
		case <-ctx.Done():
			return Image{}, fmt.Errorf("%w: %w", errNoSlot, ctx.Err())
		}
	}
	select {
	case f.imageSem <- struct{}{}:
		defer func() { <-f.imageSem }()
	case <-ctx.Done():
		return Image{}, fmt.Errorf("%w: %w", errNoSlot, ctx.Err())
	}
	client := f.clientFor(card.Connection, injected(sec), 0)
	defer client.CloseIdleConnections()
	// Image endpoints do not redirect; a 3xx is an upstream_status error.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Image{}, &Error{Code: CodeInvalidResponse, Err: err}
	}
	req.Header.Set("Accept", "image/jpeg, image/png, image/webp")
	resp, err := client.Do(req)
	if err != nil {
		return Image{}, err
	}
	if serr := StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return Image{}, serr
	}
	body, err := ReadBody(resp, MaxImageBytes)
	if err != nil {
		return Image{}, err
	}
	typ := SniffImage(body)
	if typ == "" {
		return Image{}, &Error{Code: CodeUnsupportedImage}
	}
	return Image{Type: typ, Body: body}, nil
}
