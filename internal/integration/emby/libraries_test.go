package emby

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func countsOf(t *testing.T, v integration.Value) []integration.CountItem {
	t.Helper()
	var d integration.CountsData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestLibraries(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.libraries", u.srv.URL+"/media", `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := []integration.CountItem{{Label: "Movies", Value: 120}, {Label: "Shows", Value: 34}, {Label: "Music", Value: 560}, {Label: "Home videos", Value: 3}}
	if got := countsOf(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %+v, want %+v", got, want)
	}
	if _, err := integration.CheckValue("counts", false, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
	// One folders request, then one count per valid library, each a GET with
	// the key; the item types follow the collection type.
	reqs := u.requests()
	if len(reqs) != 5 || reqs[0].path != "/media/emby/Library/MediaFolders" ||
		!reflect.DeepEqual(reqs[0].query, url.Values{"IsHidden": {"false"}}) {
		t.Fatalf("requests = %+v", reqs)
	}
	types := map[string]string{}
	for _, r := range reqs[1:] {
		if r.method != http.MethodGet || r.path != "/media/emby/Items" || r.token != testKey {
			t.Errorf("request = %+v", r)
		}
		q := r.query
		if q.Get("Recursive") != "true" || q.Get("Limit") != "0" || q.Get("EnableTotalRecordCount") != "true" {
			t.Errorf("count query = %v", q)
		}
		types[q.Get("ParentId")] = q.Get("IncludeItemTypes") + "|" + q.Get("IsFolder")
	}
	wantTypes := map[string]string{"4": "Movie|", "5": "Series|", "6": "MusicAlbum|", "7": "Video,Photo|"}
	if !reflect.DeepEqual(types, wantTypes) {
		t.Errorf("types = %v, want %v", types, wantTypes)
	}
}

func TestLibrariesUnknownTypeCountsNonFolders(t *testing.T) {
	if q := countQuery(folder{ID: "9", CollectionType: ""}); q != "EnableTotalRecordCount=true&IsFolder=false&Limit=0&ParentId=9&Recursive=true" {
		t.Errorf("query = %s", q)
	}
}

func TestLibrariesPartialFailure(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { delete(u.counts, "5") }) // the count of "Shows" answers 500
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, it := range countsOf(t, v) {
		labels = append(labels, it.Label)
	}
	if want := []string{"Movies", "Music", "Home videos"}; !reflect.DeepEqual(labels, want) {
		t.Errorf("labels = %v, want %v", labels, want)
	}

	u.set(func(u *upstream) { u.counts = map[string]int{} })
	_, err = New().Fetch(context.Background(), cardOf(t, "emby.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if c, s := code(err); c != integration.CodeUpstreamStatus || s != 500 {
		t.Errorf("all failing: err = %v (%s %d)", err, c, s)
	}
}

func TestLibrariesErrors(t *testing.T) {
	cases := append(errorCases, errCase{"no Items array", http.StatusOK, "items-no-array.json", nil, integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.statuses["folders"], u.files["folders"], u.body = tt.status, tt.fixture, tt.body })
			_, err := New().Fetch(context.Background(), cardOf(t, "emby.libraries", u.srv.URL, `{"connection":"c1"}`), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	_, err := New().Fetch(context.Background(), integration.Card{Type: "emby.libraries", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: err = %v", err)
	}
}

func TestLibrariesNoneOrBadCount(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.files["folders"] = "items-empty.json" })
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || string(v.Data) != `{"items":[]}` {
		t.Errorf("no libraries: %s %v", v.Data, err)
	}
}

// TestLibrariesBoundedAndCancelled: at most countWorkers requests at once,
// and a cancelled context stops the fetch.
func TestLibrariesBoundedAndCancelled(t *testing.T) {
	var inFlight, peak atomic.Int32
	var mu sync.Mutex
	var ids []string
	srv := newUpstream(t)
	handler := srv.srv.Config.Handler
	srv.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("ParentId"); id != "" {
			n := inFlight.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			mu.Lock()
			ids = append(ids, id)
			mu.Unlock()
			time.Sleep(30 * time.Millisecond)
			inFlight.Add(-1)
		}
		handler.ServeHTTP(w, r)
	})
	if _, err := New().Fetch(context.Background(), cardOf(t, "emby.libraries", srv.srv.URL, `{"connection":"c1"}`), env()); err != nil {
		t.Fatal(err)
	}
	if p := peak.Load(); p > countWorkers || p == 0 {
		t.Errorf("peak in flight = %d, want 1..%d", p, countWorkers)
	}
	sort.Strings(ids)
	if !reflect.DeepEqual(ids, []string{"4", "5", "6", "7"}) {
		t.Errorf("counted ids = %v", ids)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New().Fetch(ctx, cardOf(t, "emby.libraries", srv.srv.URL, `{"connection":"c1"}`), env()); err == nil {
		t.Error("cancelled context: want an error")
	}
}

func TestParseFoldersKeepsTwentyAtMost(t *testing.T) {
	var items []map[string]string
	for i := 1; i <= 25; i++ {
		items = append(items, map[string]string{"Name": "L" + itoa(i), "Id": itoa(i)})
	}
	body, _ := json.Marshal(map[string]any{"Items": items})
	got, err := parseFolders(body)
	if err != nil || len(got) != maxLibraries {
		t.Fatalf("folders = %d, %v", len(got), err)
	}
}
