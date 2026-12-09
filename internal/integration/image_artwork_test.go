package integration

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Tests of the artwork cache (ADR 0064 Decision 6, M12a AC3). Targets named
// "art…" are artwork; "cam" and "evt…" are ordinary images.

func isArt(target string) bool { return strings.HasPrefix(target, "art") }

// artSetup is an image setup that offers n targets named art0…, and n
// ordinary ones named evt0….
func artSetup(t *testing.T, srv *httptest.Server, n int) imageSetup {
	t.Helper()
	var extra []string
	for i := range n {
		extra = append(extra, fmt.Sprintf("art%d", i), fmt.Sprintf("evt%d", i))
	}
	return newImageSetup(t, srv, nil, nil, imgFake{art: isArt, extra: extra})
}

func (s imageSetup) mustImage(t *testing.T, target string) {
	t.Helper()
	if _, info := s.image(t, target); info != nil {
		t.Fatalf("%s: %+v", target, info)
	}
}

// jpegOf returns a JPEG-looking body of n bytes.
func jpegOf(n int) []byte {
	return append(bytes.Clone(jpegBytes), make([]byte, n-len(jpegBytes))...)
}

func TestArtworkCachedForAnHour(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := artSetup(t, srv, 1)

	s.mustImage(t, "art0")
	s.clk.add(time.Hour - time.Second)
	s.mustImage(t, "art0")
	if n.Load() != 1 {
		t.Fatalf("within the hour: %d upstream requests, want 1", n.Load())
	}
	s.clk.add(time.Second)
	s.mustImage(t, "art0")
	if n.Load() != 2 {
		t.Fatalf("after the hour: %d upstream requests, want 2", n.Load())
	}

	// A target that is not artwork keeps the 5 s rule.
	s.mustImage(t, "evt0")
	s.clk.add(imageCacheTTL)
	s.mustImage(t, "evt0")
	if n.Load() != 4 {
		t.Fatalf("other image after 5 s: %d upstream requests, want 4", n.Load())
	}
}

// Artwork that only waited for an upstream slot is not cached as a failure,
// and it never takes the last upstream slot: other images still get one.
func TestArtworkSlotWaitIsNotCachedAndLeavesASlot(t *testing.T) {
	old := imageDeadline
	imageDeadline = 100 * time.Millisecond
	defer func() { imageDeadline = old }()
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := artSetup(t, srv, 2)

	// The artwork slots are all taken (artwork already runs at its limit).
	for range cap(s.f.artworkSem) {
		s.f.artworkSem <- struct{}{}
	}
	if _, info := s.image(t, "art0"); info == nil || info.Code != CodeUpstreamTimeout {
		t.Fatalf("waiting artwork: %+v, want upstream_timeout", info)
	}
	if n.Load() != 0 {
		t.Fatalf("%d upstream requests while waiting for a slot", n.Load())
	}
	// An ordinary image is served meanwhile: one upstream slot stayed free.
	s.mustImage(t, "evt0")
	// The slot frees: the artwork is fetched at once, not after 30 s.
	for range cap(s.f.artworkSem) {
		<-s.f.artworkSem
	}
	s.mustImage(t, "art0")
	if n.Load() != 2 {
		t.Fatalf("%d upstream requests, want 2 (evt0, art0)", n.Load())
	}
}

func TestArtworkFailureCachedFor30Seconds(t *testing.T) {
	var n atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusServiceUnavailable)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	s := artSetup(t, srv, 1)

	if _, info := s.image(t, "art0"); info == nil || info.Code != CodeUpstreamStatus {
		t.Fatalf("first request: %+v", info)
	}
	s.clk.add(artworkFailureTTL - time.Second)
	status.Store(http.StatusOK)
	if _, info := s.image(t, "art0"); info == nil {
		t.Fatal("failure not served from the cache")
	}
	if n.Load() != 1 {
		t.Fatalf("within 30 s: %d upstream requests, want 1", n.Load())
	}
	s.clk.add(time.Second)
	s.mustImage(t, "art0")
	if n.Load() != 2 {
		t.Fatalf("after 30 s: %d upstream requests, want 2", n.Load())
	}
	// And the success is then kept for an hour.
	s.clk.add(time.Hour - time.Second)
	s.mustImage(t, "art0")
	if n.Load() != 2 {
		t.Fatalf("success after a failure: %d upstream requests, want 2", n.Load())
	}
}

func TestArtworkCappedAtEntriesWithoutTouchingOtherImages(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := artSetup(t, srv, maxArtworkEntries+10)

	s.mustImage(t, "cam")
	s.mustImage(t, "evt0")
	for i := range maxArtworkEntries + 10 {
		s.mustImage(t, fmt.Sprintf("art%d", i))
		s.clk.add(time.Millisecond)
	}
	if got, _ := s.f.ArtworkEntries(); got != maxArtworkEntries {
		t.Fatalf("%d artwork entries, want %d", got, maxArtworkEntries)
	}
	// The least recently served went: the first ones, not the last.
	before := n.Load()
	s.mustImage(t, fmt.Sprintf("art%d", maxArtworkEntries+9))
	s.mustImage(t, "cam")
	s.mustImage(t, "evt0")
	if n.Load() != before {
		t.Fatalf("%d refetched: the newest artwork or an ordinary image was evicted", n.Load()-before)
	}
	s.mustImage(t, "art0")
	if n.Load() != before+1 {
		t.Fatalf("the oldest artwork was not evicted (%d requests)", n.Load()-before)
	}

	// And the other way round: filling the other images never evicts artwork.
	s.mustImage(t, "art5")
	for i := range maxImageEntries + 8 {
		s.mustImage(t, fmt.Sprintf("evt%d", i))
	}
	before = n.Load()
	s.mustImage(t, "art5")
	s.mustImage(t, fmt.Sprintf("art%d", maxArtworkEntries+9))
	if n.Load() != before {
		t.Fatalf("filling ordinary images evicted artwork (%d refetches)", n.Load()-before)
	}
}

func TestArtworkEvictsLeastRecentlyServed(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	s := artSetup(t, srv, maxArtworkEntries+1)
	for i := range maxArtworkEntries {
		s.mustImage(t, fmt.Sprintf("art%d", i))
		s.clk.add(time.Millisecond)
	}
	// art0 is the oldest fetched but the most recently served.
	s.mustImage(t, "art0")
	s.clk.add(time.Millisecond)
	s.mustImage(t, fmt.Sprintf("art%d", maxArtworkEntries)) // evicts art1
	before := n.Load()
	s.mustImage(t, "art0")
	if n.Load() != before {
		t.Error("art0, served last, was evicted")
	}
	s.mustImage(t, "art1")
	if n.Load() != before+1 {
		t.Error("art1, served least recently, was kept")
	}
}

func TestArtworkCappedAtBytes(t *testing.T) {
	var n atomic.Int32
	body := jpegOf(1 << 20)
	srv := counting(body, "image/jpeg", &n)
	defer srv.Close()
	s := artSetup(t, srv, 8)
	for i := range 5 { // 5 MiB of artwork asked for, 4 MiB allowed
		s.mustImage(t, fmt.Sprintf("art%d", i))
		s.clk.add(time.Millisecond)
	}
	entries, size := s.f.ArtworkEntries()
	if size > maxArtworkBytes || entries != 4 {
		t.Fatalf("%d entries, %d bytes; want 4 entries within %d bytes", entries, size, maxArtworkBytes)
	}
	before := n.Load()
	s.mustImage(t, "art4") // the one just fetched is never the one dropped
	s.mustImage(t, "art1")
	if n.Load() != before {
		t.Fatalf("%d refetches: the wrong entry was dropped", n.Load()-before)
	}
	s.mustImage(t, "art0") // the least recently served went
	if n.Load() != before+1 {
		t.Fatalf("art0 was not the one dropped (%d refetches)", n.Load()-before)
	}
}

func TestArtworkBusyApartFromOtherImages(t *testing.T) {
	old := imageDeadline
	imageDeadline = 5 * time.Second
	defer func() { imageDeadline = old }()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		_, _ = w.Write(jpegBytes)
	}))
	defer srv.Close()
	s := artSetup(t, srv, maxArtworkFetches+2)
	var wg sync.WaitGroup
	for i := range maxArtworkFetches {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			s.f.Image(ctx, s.reg, s.card, fmt.Sprintf("art%d", i))
		})
	}
	for {
		if n, _ := s.f.ArtworkEntries(); n == maxArtworkFetches {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, info := s.image(t, fmt.Sprintf("art%d", maxArtworkFetches)); info == nil || info.Code != CodeImagesBusy {
		t.Fatalf("33rd artwork fetch: %+v, want busy", info)
	}
	// Other images are not busy: they only wait for an upstream slot.
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, info := s.f.Image(ctx, s.reg, s.card, "evt0"); info == nil || info.Code == CodeImagesBusy {
		t.Fatalf("other image while artwork runs: %+v, want a timeout, not busy", info)
	}
	close(release)
	wg.Wait()
}

func TestArtworkSharesTheUpstreamLimit(t *testing.T) {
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
	s := artSetup(t, srv, 2)
	var wg sync.WaitGroup
	for _, target := range []string{"art0", "evt0", "art1", "evt1"} {
		wg.Go(func() { s.mustImage(t, target) })
	}
	for cur.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if c := cur.Load(); c != 2 {
		t.Errorf("%d requests at once, want 2 (artwork and other images share the limit)", c)
	}
	close(release)
	wg.Wait()
	if p := peak.Load(); p != 2 {
		t.Errorf("peak %d, want 2", p)
	}
}

func TestArtworkIsNeverRefetchedForLive(t *testing.T) {
	var n atomic.Int32
	srv := counting(jpegBytes, "image/jpeg", &n)
	defer srv.Close()
	// "cam" is a live target of imgFake; here it is also artwork.
	s := newImageSetup(t, srv, nil, nil, imgFake{art: func(target string) bool { return target == "cam" }})
	for range 3 {
		if _, info := s.f.LiveImage(t.Context(), s.reg, s.card, "cam"); info != nil {
			t.Fatal(info)
		}
		s.clk.add(2 * liveImageInterval)
	}
	if n.Load() != 1 {
		t.Fatalf("%d upstream requests for a live viewer of artwork, want 1", n.Load())
	}
}
