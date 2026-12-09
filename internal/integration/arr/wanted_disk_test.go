package arr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// stub answers path → (status, body) and records every request.
type stub struct {
	srv  *httptest.Server
	mu   sync.Mutex
	seen []request
}

func newStub(t *testing.T, answers map[string]string) *stub {
	t.Helper()
	s := &stub{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.seen = append(s.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.Header.Get("Accept"), r.URL.Query()})
		s.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if status, isStatus := map[string]int{"401": 401, "403": 403, "500": 500}[body]; isStatus {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stub) requests() []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]request(nil), s.seen...)
}

func TestWanted(t *testing.T) {
	s := newStub(t, map[string]string{
		"/sub/api/v3/wanted/missing": string(fixture(t, "wanted-missing.json")),
		"/sub/api/v3/wanted/cutoff":  string(fixture(t, "wanted-cutoff.json")),
	})
	c := client(t, s.srv.URL+"/sub")
	missing, cutoff, err := c.Wanted(context.Background())
	if err != nil || missing != 1234 || cutoff != 56 {
		t.Fatalf("Wanted = %d, %d, %v", missing, cutoff, err)
	}
	want := url.Values{"page": {"1"}, "pageSize": {"1"}, "monitored": {"true"}}
	reqs := s.requests()
	if len(reqs) != 2 || reqs[0].path != "/sub/api/v3/wanted/missing" || reqs[1].path != "/sub/api/v3/wanted/cutoff" {
		t.Fatalf("requests = %+v", reqs)
	}
	for _, r := range reqs {
		if r.method != http.MethodGet || r.key != testKey || !reflect.DeepEqual(r.query, want) {
			t.Errorf("request = %+v", r)
		}
	}
}

func TestWantedErrors(t *testing.T) {
	ok := `{"page":1,"pageSize":1,"totalRecords":3,"records":[]}`
	for _, tt := range []struct {
		name, missing, cutoff, code string
	}{
		{"no totalRecords", `{"records":[]}`, ok, integration.CodeInvalidResponse},
		{"negative", ok, `{"totalRecords":-1}`, integration.CodeInvalidResponse},
		{"not a number", `{"totalRecords":"3"}`, ok, integration.CodeInvalidResponse},
		{"not an object", `[]`, ok, integration.CodeInvalidResponse},
		{"missing unauthorized", "401", ok, integration.CodeUpstreamUnauthorized},
		{"cutoff unauthorized", ok, "401", integration.CodeUpstreamUnauthorized},
		{"server error", "500", ok, integration.CodeUpstreamStatus},
	} {
		s := newStub(t, map[string]string{"/api/v3/wanted/missing": tt.missing, "/api/v3/wanted/cutoff": tt.cutoff})
		_, _, err := client(t, s.srv.URL).Wanted(context.Background())
		if got, _ := code(err); got != tt.code {
			t.Errorf("%s: code = %q (%v), want %s", tt.name, got, err, tt.code)
		}
	}
}

func TestWantedValue(t *testing.T) {
	s := newStub(t, map[string]string{
		"/sub/api/v3/wanted/missing": `{"totalRecords":1234}`,
		"/sub/api/v3/wanted/cutoff":  `{"totalRecords":56}`,
	})
	v, err := client(t, s.srv.URL+"/sub").WantedValue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "1234" {
		t.Errorf("stat = %+v", v.Stat)
	}
	var d integration.CountsData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	base := s.srv.URL + "/sub"
	want := []integration.CountItem{
		{LabelKey: "missing", Value: 1234, URL: base + "/wanted/missing"},
		{LabelKey: "cutoffUnmet", Value: 56, URL: base + "/wanted/cutoffunmet"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Errorf("items = %+v", d.Items)
	}
	texts := map[string]string{"missing": "Missing", "cutoffUnmet": "Cutoff unmet"}
	if _, err := integration.CheckValueWith("counts", true, v, texts); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

const gib = 1 << 30

func diskRows(t *testing.T, answers map[string]string) (integration.StatusData, []request) {
	t.Helper()
	s := newStub(t, answers)
	d, err := client(t, s.srv.URL).DiskSpace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return d, s.requests()
}

func TestDiskSpaceRootFolders(t *testing.T) {
	d, reqs := diskRows(t, map[string]string{"/api/v3/rootfolder": string(fixture(t, "rootfolder-total.json"))})
	if len(reqs) != 1 || reqs[0].path != "/api/v3/rootfolder" || reqs[0].method != http.MethodGet || reqs[0].key != testKey {
		t.Fatalf("requests = %+v: diskspace is not read when every folder has a total", reqs)
	}
	want := []integration.StatusRow{
		{Name: "Movies", State: "ok", Usage: &integration.Usage{Used: 750 * gib, Total: 1000 * gib}},           // Lidarr name
		{Name: "/data/tv", State: "warning", Usage: &integration.Usage{Used: 950 * gib, Total: 1000 * gib}},    // free 5 %
		{Name: "/data/exact", State: "ok", Usage: &integration.Usage{Used: 900 * gib, Total: 1000 * gib}},      // free exactly 10 %
		{Name: "/mnt/gone", State: "error", Usage: &integration.Usage{Used: 500 * gib, Total: 1000 * gib}},     // not accessible
		{Name: "/data/full", State: "warning", Usage: &integration.Usage{Used: 1000 * gib, Total: 1000 * gib}}, // nothing free
	}
	if !reflect.DeepEqual(d.Items, want) {
		got, _ := json.Marshal(d.Items)
		w, _ := json.Marshal(want)
		t.Errorf("rows =\n%s\nwant\n%s", got, w)
	}
	if d.Summary != nil {
		t.Errorf("summary = %+v", d.Summary)
	}
}

func TestDiskSpaceFallsBackToMounts(t *testing.T) {
	d, reqs := diskRows(t, map[string]string{
		"/api/v3/rootfolder": string(fixture(t, "rootfolder-nototal.json")),
		"/api/v3/diskspace":  string(fixture(t, "diskspace.json")),
	})
	if len(reqs) != 2 || reqs[1].path != "/api/v3/diskspace" {
		t.Fatalf("requests = %+v: diskspace is read once", reqs)
	}
	want := []integration.StatusRow{
		{Name: "/data/movies", State: "ok", Usage: &integration.Usage{Used: 600 * gib, Total: 2000 * gib}}, // mount /data, not /
		{Name: "/data2/movies", State: "ok", Usage: &integration.Usage{Used: 100 * gib, Total: 500 * gib}}, // /data2, not /data
		{Name: "/database", State: "ok", Usage: &integration.Usage{Used: 200 * gib, Total: 1000 * gib}},    // /data is not its parent
		{Name: `D:\Media\Films`, State: "warning", Usage: &integration.Usage{Used: 950 * gib, Total: 1000 * gib}},
		{Name: `d:\Music`, State: "ok", Usage: &integration.Usage{Used: 500 * gib, Total: 1000 * gib}},      // drive letter case
		{Name: `\\nas\share\tv`, State: "ok", Usage: &integration.Usage{Used: 100 * gib, Total: 400 * gib}}, // UNC mount
		{Name: "relative/path", State: "ok"}, // no mount: state only
		{Name: `E:\Gone`, State: "error"},    // not accessible, no total
	}
	if !reflect.DeepEqual(d.Items, want) {
		got, _ := json.Marshal(d.Items)
		w, _ := json.Marshal(want)
		t.Errorf("rows =\n%s\nwant\n%s", got, w)
	}
}

func TestDiskSpaceNoFolders(t *testing.T) {
	d, reqs := diskRows(t, map[string]string{"/api/v3/rootfolder": `[]`})
	if d.Items == nil || len(d.Items) != 0 || len(reqs) != 1 {
		t.Errorf("items = %#v, requests = %+v", d.Items, reqs)
	}
	v, err := Value(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := integration.CheckValue("status", false, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestDiskSpaceErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		answers map[string]string
		code    string
	}{
		{"not an array", map[string]string{"/api/v3/rootfolder": `{}`}, integration.CodeInvalidResponse},
		{"unauthorized", map[string]string{"/api/v3/rootfolder": "401"}, integration.CodeUpstreamUnauthorized},
		{"diskspace not an array", map[string]string{"/api/v3/rootfolder": `[{"path":"/a","freeSpace":1}]`, "/api/v3/diskspace": `{}`}, integration.CodeInvalidResponse},
		{"diskspace unauthorized", map[string]string{"/api/v3/rootfolder": `[{"path":"/a","freeSpace":1}]`, "/api/v3/diskspace": "403"}, integration.CodeUpstreamUnauthorized},
	} {
		s := newStub(t, tt.answers)
		_, err := client(t, s.srv.URL).DiskSpace(context.Background())
		if got, _ := code(err); got != tt.code {
			t.Errorf("%s: code = %q (%v), want %s", tt.name, got, err, tt.code)
		}
	}
}

func TestMountFor(t *testing.T) {
	mounts := []mount{
		{path: "/", total: 1}, {path: "/data", total: 2}, {path: "/data/tv", total: 3},
		{path: "C:\\", total: 4}, {path: "D:/Media", total: 5}, {path: `\\nas\share`, total: 6},
	}
	for path, want := range map[string]int64{
		"/data/tv/Show": 3, "/data/tv": 3, "/data/movies": 2, "/data": 2, "/database": 1, "/": 1, "/x": 1,
		`c:\Users`: 4, `C:\`: 4, `d:\Media\x`: 5, `D:\Mediax`: 0, `//nas/share/tv`: 6, `\\nas\share2`: 1, "relative": 0, "": 0,
	} {
		m, ok := mountFor(path, mounts)
		if got := m.total; got != want || ok != (want != 0) {
			t.Errorf("mountFor(%q) = %d, %v; want %d", path, got, ok, want)
		}
	}
}
