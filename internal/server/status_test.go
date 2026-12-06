package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
	body := `{"version":3,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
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

func TestStatusEndpointAnswersByTheDeadline(t *testing.T) {
	release := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-release
		}
	}))
	defer target.Close()
	defer close(release) // runs first: unblock the handler so Close can return
	store := testStore(t)
	_, etag := store.Get()
	body := fmt.Sprintf(`{"version":3,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"fast","type":"link","w":1,"h":1,"options":{"label":"F","url":%q,"status":true}},`+
		`{"id":"slow","type":"link","w":1,"h":1,"options":{"label":"S","url":%q,"status":true}}]}]}]}`,
		target.URL+"/fast", target.URL+"/slow")
	doc, err := config.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	// Warm the cache for "fast" with the normal deadline, so the short
	// deadline below never races a real check (slow CI runners, -race).
	if res := do(t, h, http.MethodGet, "/api/status?cards=fast"); !strings.Contains(res.Body.String(), `"up"`) {
		t.Fatalf("warm-up: %s", res.Body)
	}

	old := statusDeadline
	statusDeadline = 300 * time.Millisecond
	defer func() { statusDeadline = old }()

	start := time.Now()
	res := do(t, h, http.MethodGet, "/api/status?cards=fast,slow")
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("took %v", took)
	}
	var got map[string]status.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["slow"]; ok || got["fast"].State != status.Up {
		t.Fatalf("got %+v, want only fast", got)
	}
}

func TestStatusEndpointRejectsHugeIDListsCheaply(t *testing.T) {
	h := New(Options{Version: "dev", Static: builtUI, Config: testStore(t)})
	if res := do(t, h, http.MethodGet, "/api/status?cards="+strings.Repeat(",", 500_000)); res.Code != http.StatusBadRequest {
		t.Fatalf("status %d", res.Code)
	}
}
