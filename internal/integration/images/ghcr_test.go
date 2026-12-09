package images

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	ghcrImage = "ghcr.io/home-assistant/home-assistant"
	ghcrList  = "/v2/home-assistant/home-assistant/tags/list"
	anonToken = "anon-token-not-real"
)

func pageOf(n int, extra ...string) []byte {
	tags := make([]string, 0, n)
	tags = append(tags, extra...)
	for i := 0; len(tags) < n; i++ {
		tags = append(tags, fmt.Sprintf("pr-%04d", i))
	}
	b, _ := json.Marshal(map[string]any{"name": "x", "tags": tags})
	return b
}

func TestGHCRTokenAndTags(t *testing.T) {
	ghcr := newRegistry(t, map[string]answer{
		"/token": {200, fixture(t, "ghcr-token.json"), nil},
		ghcrList: {200, fixture(t, "ghcr-tags-page1.json"), nil},
	})
	hub := newRegistry(t, nil)
	g := newWithBases(hub.srv.URL, ghcr.srv.URL)

	r := fetch(t, g, cardFor(ghcrImage))
	got := rows(t, r)
	want := gotRow{ghcrImage, "https://ghcr.io/home-assistant/home-assistant", "2024.12.0", "", ""}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("rows = %+v", got)
	}
	reqs := ghcr.requests()
	if len(reqs) != 2 {
		t.Fatalf("ghcr saw %d requests", len(reqs))
	}
	tok, list := reqs[0], reqs[1]
	if tok.URL.Path != "/token" || tok.URL.Query().Get("scope") != "repository:home-assistant/home-assistant:pull" ||
		tok.URL.Query().Get("service") != "ghcr.io" || tok.Header.Get("Authorization") != "" {
		t.Errorf("token request = %s auth=%q", tok.URL, tok.Header.Get("Authorization"))
	}
	if list.URL.Path != ghcrList || list.URL.RawQuery != "n=1000" || list.Header.Get("Authorization") != "Bearer "+anonToken {
		t.Errorf("list request = %s auth=%q", list.URL, list.Header.Get("Authorization"))
	}
	if n := len(hub.requests()); n != 0 {
		t.Errorf("hub saw %d requests", n)
	}
	for _, req := range reqs {
		if strings.Contains(req.URL.String(), anonToken) {
			t.Error("token in a URL")
		}
	}
	if strings.Contains(string(r.Value.Data), anonToken) {
		t.Error("token in the value")
	}
}

func TestGHCRPagination(t *testing.T) {
	ghcr := newRegistry(t, map[string]answer{"/token": {200, fixture(t, "ghcr-token.json"), nil}})
	page1 := pageOf(1000, "2024.12.0")
	ghcr.handler = func(r *http.Request) (answer, bool) {
		if r.URL.Path != ghcrList {
			return answer{}, false
		}
		if r.URL.Query().Get("last") == "" {
			return answer{200, page1, nil}, true
		}
		if r.URL.Query().Get("last") != "pr-0998" || r.URL.Query().Get("n") != "1000" {
			return answer{500, nil, nil}, true
		}
		return answer{200, fixture(t, "ghcr-tags-page2.json"), nil}, true
	}
	g := newWithBases(newRegistry(t, nil).srv.URL, ghcr.srv.URL)
	got := rows(t, fetch(t, g, cardFor(ghcrImage)))
	if got[0].Source != "v2024.12.2" {
		t.Errorf("source = %q", got[0].Source)
	}
	if n := len(ghcr.requests()); n != 3 {
		t.Errorf("ghcr saw %d requests, want token + 2 pages", n)
	}
}

func TestGHCRPageCap(t *testing.T) {
	ghcr := newRegistry(t, map[string]answer{"/token": {200, fixture(t, "ghcr-token.json"), nil}})
	full := pageOf(1000, "1.0.0")
	ghcr.handler = func(r *http.Request) (answer, bool) {
		if r.URL.Path == ghcrList {
			return answer{200, full, nil}, true
		}
		return answer{}, false
	}
	g := newWithBases(newRegistry(t, nil).srv.URL, ghcr.srv.URL)
	got := rows(t, fetch(t, g, cardFor(ghcrImage)))
	if got[0].Source != "1.0.0" {
		t.Errorf("source = %q", got[0].Source)
	}
	lists := 0
	for _, r := range ghcr.requests() {
		if r.URL.Path == ghcrList {
			lists++
		}
	}
	if lists != 10 {
		t.Errorf("%d pages requested, want 10", lists)
	}
}

func TestGHCRNeverFollowsServerChosenURLs(t *testing.T) {
	other := newRegistry(t, nil)
	ghcr := newRegistry(t, map[string]answer{})
	ghcr.handler = func(r *http.Request) (answer, bool) {
		switch r.URL.Path {
		case "/token":
			return answer{200, fixture(t, "ghcr-token.json"), nil}, true
		case ghcrList:
			return answer{200, pageOf(1000, "3.1.0"), map[string]string{
				"Link":             "<" + other.srv.URL + "/v2/x/tags/list?last=a>; rel=\"next\"",
				"WWW-Authenticate": `Bearer realm="` + other.srv.URL + `/token",service="ghcr.io"`,
			}}, true
		}
		return answer{}, false
	}
	g := newWithBases(newRegistry(t, nil).srv.URL, ghcr.srv.URL)
	got := rows(t, fetch(t, g, cardFor(ghcrImage)))
	if got[0].Source != "3.1.0" {
		t.Errorf("source = %q", got[0].Source)
	}
	if n := len(other.requests()); n != 0 {
		t.Errorf("another server saw %d requests", n)
	}
}

func TestGHCRUnauthorizedRealmIgnored(t *testing.T) {
	other := newRegistry(t, nil)
	ghcr := newRegistry(t, map[string]answer{
		"/token": {200, fixture(t, "ghcr-token.json"), nil},
		ghcrList: {401, fixture(t, "ghcr-unauthorized.json"), map[string]string{
			"WWW-Authenticate": `Bearer realm="https://127.0.0.1:1/token"`}},
	})
	g := newWithBases(newRegistry(t, nil).srv.URL, ghcr.srv.URL)
	r := fetch(t, g, cardFor(ghcrImage))
	if r.Error == nil {
		t.Fatalf("result = %+v", r)
	}
	if len(other.requests()) != 0 {
		t.Error("another server was called")
	}
}
