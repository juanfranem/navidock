package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/status"
)

// statusStore returns a store whose cards point at url: c1 and c2 are
// checked, c3 is not.
func statusStore(t *testing.T, url string) *config.Store {
	t.Helper()
	store := testStore(t)
	_, etag := store.Get()
	card := func(id string, checked bool) string {
		return fmt.Sprintf(`{"id":%q,"type":"link","w":1,"h":1,"options":{"label":%q,"url":%q,"status":%t}}`, id, id, url, checked)
	}
	body := `{"version":2,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		card("c1", true) + "," + card("c2", true) + "," + card("c3", false) + `]}]}]}`
	doc, err := config.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestStatusEndpoint(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer target.Close()
	var other atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { other.Add(1) }))
	defer elsewhere.Close()

	h := New(Options{Version: "dev", Static: builtUI, Config: statusStore(t, target.URL)})

	// The URL is never taken from the request.
	res := do(t, h, http.MethodGet, "/api/status?cards=c1,c2,c3,nope,c1&url="+elsewhere.URL)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var got map[string]status.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["c1"].State != status.Up || got["c2"].State != status.Up {
		t.Fatalf("got %+v, want c1 and c2 up only", got)
	}
	if hits.Load() != 2 || other.Load() != 0 {
		t.Fatalf("target hits %d (want 2), other hits %d (want 0)", hits.Load(), other.Load())
	}
}

func TestStatusEndpointLimitsAndMethods(t *testing.T) {
	h := New(Options{Version: "dev", Static: builtUI, Config: testStore(t)})

	ids := make([]string, 201)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", i)
	}
	if res := do(t, h, http.MethodGet, "/api/status?cards="+strings.Join(ids, ",")); res.Code != http.StatusBadRequest ||
		!strings.Contains(res.Body.String(), `"too_many"`) {
		t.Errorf("201 ids: %d %s", res.Code, res.Body)
	}
	if res := do(t, h, http.MethodGet, "/api/status?cards="+strings.Join(ids[:200], ",")); res.Code != http.StatusOK {
		t.Errorf("200 ids: %d", res.Code)
	}
	if res := do(t, h, http.MethodGet, "/api/status"); res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != "{}" {
		t.Errorf("no ids: %d %s", res.Code, res.Body)
	}
	if res := do(t, h, http.MethodPost, "/api/status"); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", res.Code)
	}
}
