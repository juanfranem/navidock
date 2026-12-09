package jellyfin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// libraryServer is a Jellyfin server for the libraries card: GET
// /Library/MediaFolders answers folders, GET /Items answers the count of
// the library in parentId (or what answer says), also under /jellyfin.
type libraryServer struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	folders  []byte
	status   int
	counts   map[string]int
	answer   func(parentID string) (status int, body string)
	onCount  func()
	seen     []request
	inFlight int
	maxCount int
}

// fixtureCounts are the counts of the libraries in media-folders.json.
var fixtureCounts = map[string]int{
	"aa11aa11aa11aa11aa11aa11aa11aa11":     12345,
	"bb22bb22bb22bb22bb22bb22bb22bb22":     321,
	"3f2504e0-4f89-11d3-9a0c-0305e82c3301": 1500,
	"dd44dd44dd44dd44dd44dd44dd44dd44":     87,
	"EE55EE55EE55EE55EE55EE55EE55EE55":     0,
}

func newLibraryServer(t *testing.T) *libraryServer {
	l := &libraryServer{t: t, folders: fixture(t, "media-folders.json"), status: http.StatusOK, counts: fixtureCounts}
	l.srv = httptest.NewServer(http.HandlerFunc(l.serve))
	t.Cleanup(l.srv.Close)
	return l
}

func (l *libraryServer) serve(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	l.seen = append(l.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.Query()})
	folders, status, counts, answer, onCount := l.folders, l.status, l.counts, l.answer, l.onCount
	l.mu.Unlock()
	if r.Method != http.MethodGet {
		l.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != wantAuth {
		l.t.Errorf("%s: Authorization = %q, want %q", r.URL.Path, got, wantAuth)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch strings.TrimPrefix(r.URL.Path, "/jellyfin") {
	case "/Library/MediaFolders":
		w.WriteHeader(status)
		_, _ = w.Write(folders)
	case "/Items":
		l.mu.Lock()
		l.inFlight++
		l.maxCount = max(l.maxCount, l.inFlight)
		l.mu.Unlock()
		defer func() {
			l.mu.Lock()
			l.inFlight--
			l.mu.Unlock()
		}()
		if onCount != nil {
			onCount()
		}
		id := r.URL.Query().Get("parentId")
		if answer != nil {
			st, body := answer(id)
			w.WriteHeader(st)
			_, _ = w.Write([]byte(body))
			return
		}
		n, ok := counts[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `{"Items":[],"TotalRecordCount":%d,"StartIndex":0}`, n)
	default:
		http.NotFound(w, r)
	}
}

func (l *libraryServer) set(f func(l *libraryServer)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l)
}

func (l *libraryServer) requests() []request {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]request(nil), l.seen...)
}

func librariesCard(t *testing.T, rawURL string) integration.Card {
	t.Helper()
	c := card(t, rawURL, `{"connection":"c1"}`)
	c.Type = "jellyfin.libraries"
	return c
}

func countsOf(t *testing.T, v integration.Value) []integration.CountItem {
	t.Helper()
	var d integration.CountsData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestLibrariesManifest(t *testing.T) {
	m := New().Manifest()
	if m.Version != "1.3.0" || len(m.Cards) != 4 {
		t.Fatalf("manifest %s, cards = %+v", m.Version, m.Cards)
	}
	spec := m.Cards[3]
	if spec.Type != "jellyfin.libraries" || spec.LabelKey != "libraries" || spec.View != "counts" || spec.Stat ||
		spec.TTL != 30*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	if len(spec.Fields) != 1 {
		t.Fatalf("fields = %+v", spec.Fields)
	}
	if f := spec.Fields[0]; f.Key != "connection" || f.Type != integration.FieldConnection || !f.Required || f.HelpKey != "librariesHelp" {
		t.Errorf("connection field = %+v", f)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"libraries", "librariesHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	if m.I18n["en"]["libraries"] != "Jellyfin: libraries" {
		t.Errorf("label = %q", m.I18n["en"]["libraries"])
	}
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{}`, false},
		{`{"connection":"c1","limit":3}`, false},
	} {
		if got := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.opts), "o"); (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

func TestLibrariesRequests(t *testing.T) {
	count := func(parent string, extra url.Values) url.Values {
		q := url.Values{"parentId": {parent}, "recursive": {"true"}, "limit": {"0"}, "enableTotalRecordCount": {"true"}}
		for k, v := range extra {
			q[k] = v
		}
		return q
	}
	types := func(t string) url.Values { return url.Values{"includeItemTypes": {t}} }
	wantCounts := []url.Values{
		count("aa11aa11aa11aa11aa11aa11aa11aa11", types("Movie")),
		count("bb22bb22bb22bb22bb22bb22bb22bb22", types("Series")),
		count("3f2504e0-4f89-11d3-9a0c-0305e82c3301", types("MusicAlbum")),
		count("dd44dd44dd44dd44dd44dd44dd44dd44", url.Values{"isFolder": {"false"}}),
		count("EE55EE55EE55EE55EE55EE55EE55EE55", types("Book,AudioBook")),
	}
	for _, path := range []string{"", "/jellyfin/?x=1#home"} {
		l := newLibraryServer(t)
		raw := l.srv.URL + path
		r := fetchThroughHost(t, librariesCard(t, raw), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%q: result = %+v", path, r)
		}
		prefix := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/")
		reqs := l.requests()
		if len(reqs) != 1+len(wantCounts) {
			t.Fatalf("%q: %d requests: %+v", path, len(reqs), reqs)
		}
		first := reqs[0]
		if first.path != prefix+"/Library/MediaFolders" || !reflect.DeepEqual(first.query, url.Values{"isHidden": {"false"}}) {
			t.Errorf("%q: first request = %+v", path, first)
		}
		var got []url.Values
		for _, r := range reqs {
			if r.method != http.MethodGet || r.auth != wantAuth || r.accept != "application/json" {
				t.Errorf("%q: request = %+v", path, r)
			}
			if r.path == prefix+"/Items" {
				got = append(got, r.query)
			}
		}
		// Counts run two at a time: compare without their order.
		for _, w := range wantCounts {
			found := false
			for _, g := range got {
				found = found || reflect.DeepEqual(g, w)
			}
			if !found {
				t.Errorf("%q: no count request %v in %v", path, w, got)
			}
		}
	}
}

func TestLibraryCountQuery(t *testing.T) {
	for typ, want := range map[string]string{
		"movies": "includeItemTypes=Movie", "tvshows": "includeItemTypes=Series", "music": "includeItemTypes=MusicAlbum",
		"musicvideos": "includeItemTypes=MusicVideo", "books": "includeItemTypes=Book%2CAudioBook", "boxsets": "includeItemTypes=BoxSet",
		"photos": "includeItemTypes=Photo", "homevideos": "includeItemTypes=Video%2CPhoto",
		"": "isFolder=false", "mixed": "isFolder=false", "unknown": "isFolder=false", "playlists": "isFolder=false",
	} {
		q := countQuery(folder{ID: "aa11aa11aa11aa11aa11aa11aa11aa11", CollectionType: typ})
		if !strings.Contains(q, want) || !strings.Contains(q, "parentId=aa11aa11aa11aa11aa11aa11aa11aa11") {
			t.Errorf("%q: query %s, want %s", typ, q, want)
		}
	}
}

func TestLibrariesMapping(t *testing.T) {
	l := newLibraryServer(t)
	v, err := New().Fetch(context.Background(), librariesCard(t, l.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := []integration.CountItem{
		{Label: "Movies", Value: 12345},
		{Label: "Shows", Value: 321},
		{Label: "Música", Value: 1500},
		{Label: "Home & family", Value: 87},
		{Label: "Audiobooks", Value: 0},
	}
	if got := countsOf(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", got, want)
	}
	if v.Stat != nil {
		t.Errorf("stat = %+v", v.Stat)
	}
	checked, err := integration.CheckValue("counts", false, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}
}

func TestLibrariesEmpty(t *testing.T) {
	l := newLibraryServer(t)
	l.set(func(l *libraryServer) { l.folders = fixture(t, "media-folders-empty.json") })
	v, err := New().Fetch(context.Background(), librariesCard(t, l.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat != nil {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	if reqs := l.requests(); len(reqs) != 1 {
		t.Errorf("requests = %+v, want only the folders", reqs)
	}
}

// manyFolders is a MediaFolders answer with n movie libraries.
func manyFolders(n int) ([]byte, map[string]int) {
	var items []string
	counts := map[string]int{}
	for i := range n {
		id := fmt.Sprintf("%032x", i+1)
		items = append(items, fmt.Sprintf(`{"Name":"Library %d","Id":"%s","CollectionType":"movies"}`, i+1, id))
		counts[id] = i + 1
	}
	return []byte(`{"Items":[` + strings.Join(items, ",") + `],"TotalRecordCount":` + fmt.Sprint(n) + `}`), counts
}

func TestLibrariesBoundedConcurrency(t *testing.T) {
	l := newLibraryServer(t)
	folders, counts := manyFolders(25)
	l.set(func(l *libraryServer) {
		l.folders, l.counts = folders, counts
		// Each count takes a while, so parallel requests would overlap.
		l.onCount = func() { time.Sleep(20 * time.Millisecond) }
	})
	v, err := New().Fetch(context.Background(), librariesCard(t, l.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	items := countsOf(t, v)
	if len(items) != 20 || items[0] != (integration.CountItem{Label: "Library 1", Value: 1}) ||
		items[19] != (integration.CountItem{Label: "Library 20", Value: 20}) {
		t.Errorf("items = %+v, want libraries 1–20 in order", items)
	}
	if n := len(l.requests()); n != 21 {
		t.Errorf("%d requests, want 1 + 20", n)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.maxCount != 2 {
		t.Errorf("at most %d count requests at a time, want 2", l.maxCount)
	}
}

func TestLibrariesErrors(t *testing.T) {
	cases := append(append([]errCase(nil), errorCases...),
		errCase{"no Items array", http.StatusOK, "items-no-array.json", nil, integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibraryServer(t)
			body := tt.body
			if body == nil {
				body = fixture(t, tt.fixture)
			}
			l.set(func(l *libraryServer) { l.status, l.folders = tt.status, body })
			_, err := New().Fetch(context.Background(), librariesCard(t, l.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
			for _, r := range l.requests() {
				if strings.HasSuffix(r.path, "/Items") {
					t.Errorf("count request after a folders error: %+v", r)
				}
			}
		})
	}
}

func TestLibrariesPartialFailure(t *testing.T) {
	ok := func(n int) (int, string) { return http.StatusOK, fmt.Sprintf(`{"Items":[],"TotalRecordCount":%d}`, n) }
	tests := []struct {
		name    string
		answers map[string]func() (int, string)
		want    []integration.CountItem
		code    string
		status  int
	}{
		{
			name: "failed libraries are left out",
			answers: map[string]func() (int, string){
				"aa11aa11aa11aa11aa11aa11aa11aa11":     func() (int, string) { return http.StatusInternalServerError, "" },
				"bb22bb22bb22bb22bb22bb22bb22bb22":     func() (int, string) { return http.StatusOK, `{"Items":[]}` },
				"3f2504e0-4f89-11d3-9a0c-0305e82c3301": func() (int, string) { return http.StatusOK, `{"TotalRecordCount":1.5}` },
				"dd44dd44dd44dd44dd44dd44dd44dd44":     func() (int, string) { return http.StatusOK, `{"TotalRecordCount":-3}` },
				"EE55EE55EE55EE55EE55EE55EE55EE55":     func() (int, string) { return ok(4) },
			},
			want: []integration.CountItem{{Label: "Audiobooks", Value: 4}},
		},
		{
			name: "when every count fails, the first library's error",
			answers: map[string]func() (int, string){
				"aa11aa11aa11aa11aa11aa11aa11aa11":     func() (int, string) { return http.StatusUnauthorized, "" },
				"bb22bb22bb22bb22bb22bb22bb22bb22":     func() (int, string) { return http.StatusInternalServerError, "" },
				"3f2504e0-4f89-11d3-9a0c-0305e82c3301": func() (int, string) { return http.StatusOK, `<html>` },
				"dd44dd44dd44dd44dd44dd44dd44dd44":     func() (int, string) { return http.StatusNotFound, "" },
				"EE55EE55EE55EE55EE55EE55EE55EE55":     func() (int, string) { return http.StatusForbidden, "" },
			},
			code: integration.CodeUpstreamUnauthorized, status: 401,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibraryServer(t)
			l.set(func(l *libraryServer) {
				l.answer = func(id string) (int, string) { return tt.answers[id]() }
			})
			v, err := New().Fetch(context.Background(), librariesCard(t, l.srv.URL), env())
			if tt.code != "" {
				if c, s := code(err); c != tt.code || s != tt.status {
					t.Fatalf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.status)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := countsOf(t, v); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("items = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLibrariesStopWhenCancelled(t *testing.T) {
	l := newLibraryServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l.set(func(l *libraryServer) { l.onCount = cancel })
	_, err := New().Fetch(ctx, librariesCard(t, l.srv.URL), env())
	if err == nil {
		t.Fatal("no error after the fetch was cancelled")
	}
	counts := 0
	for _, r := range l.requests() {
		if strings.HasSuffix(r.path, "/Items") {
			counts++
		}
	}
	if counts > 2 {
		t.Errorf("%d count requests after cancelling, want at most the 2 already running", counts)
	}
}

func TestLibrariesNoKeyNoRequest(t *testing.T) {
	l := newLibraryServer(t)
	r := fetchThroughHost(t, librariesCard(t, l.srv.URL), secrets{})
	if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
		t.Errorf("error = %+v, want missing_secret", r.Error)
	}
	if reqs := l.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}
