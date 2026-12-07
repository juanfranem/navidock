package integration

import (
	"sync"
	"testing"
)

func TestCatalogSwap(t *testing.T) {
	first, err := NewRegistry(&fake{})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCatalog(first)
	if c.Current() != first || c.Generation() != 0 {
		t.Fatalf("new catalog: current %p gen %d", c.Current(), c.Generation())
	}
	if _, broken := c.Broken("fake"); broken {
		t.Fatal("new catalog reports a broken plugin")
	}
	c.Swap(nil)
	if c.Current() != nil || c.Generation() != 1 {
		t.Fatalf("after Swap(nil): current %p gen %d", c.Current(), c.Generation())
	}
	if ms := c.Current().Manifests(); len(ms) != 0 {
		t.Fatalf("empty catalog lists %v", ms)
	}
	c.SwapBroken(first, map[string]string{"news": "bad_manifest"})
	if c.Current() != first || c.Generation() != 2 {
		t.Fatalf("after SwapBroken: gen %d", c.Generation())
	}
	if code, ok := c.Broken("news"); !ok || code != "bad_manifest" {
		t.Fatalf("Broken(news) = %q %v", code, ok)
	}
	c.Swap(first)
	if _, ok := c.Broken("news"); ok {
		t.Fatal("Swap kept the broken list")
	}
}

func TestNilCatalogIsEmpty(t *testing.T) {
	var c *Catalog
	if c.Current() != nil || c.Generation() != 0 {
		t.Fatal("nil catalog is not empty")
	}
	if _, ok := c.Broken("x"); ok {
		t.Fatal("nil catalog reports a broken plugin")
	}
	if NewCatalog(nil).Current().Manifests() == nil {
		t.Fatal("Manifests of an empty catalog is nil")
	}
}

// TestCatalogConcurrent is meant for -race: readers and a writer at once.
func TestCatalogConcurrent(t *testing.T) {
	a, err := NewRegistry(&fake{})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCatalog(a)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 200 {
				if i == 0 {
					if j%2 == 0 {
						c.Swap(nil)
					} else {
						c.SwapBroken(a, map[string]string{"x": "y"})
					}
					continue
				}
				_, _, _ = c.Current().Lookup("fake.counter")
				_ = c.Generation()
				_, _ = c.Broken("x")
			}
		}()
	}
	wg.Wait()
	if c.Generation() != 200 {
		t.Fatalf("generation %d, want 200", c.Generation())
	}
}
