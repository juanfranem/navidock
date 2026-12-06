package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
)

func testStore(t *testing.T) *config.Store {
	t.Helper()
	s, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const validBody = `{"version":1,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[
	{"id":"s1","title":"","span":1,"cards":[
		{"id":"c1","type":"link","w":1,"h":1,"options":{"label":"Jellyfin","url":"https://jf.lan"}}]}]}]}`

type putReq struct {
	body        string
	contentType string
	ifMatch     string
	headers     map[string]string
}

func put(t *testing.T, h http.Handler, r putReq) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/config", strings.NewReader(r.body))
	req.Host = "localhost"
	if r.contentType != "" {
		req.Header.Set("Content-Type", r.contentType)
	}
	if r.ifMatch != "" {
		req.Header.Set("If-Match", r.ifMatch)
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGetConfig(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	body, etag := store.Get()

	res := do(t, h, http.MethodGet, "/api/config")
	if res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), body) {
		t.Fatalf("GET = %d %q", res.Code, res.Body.String())
	}
	if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type = %q", ct)
	}
	if res.Header().Get("ETag") != etag {
		t.Fatalf("etag = %q, want %q", res.Header().Get("ETag"), etag)
	}
	if cc := res.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache-control = %q", cc)
	}

	head := do(t, h, http.MethodHead, "/api/config")
	if head.Code != http.StatusOK || head.Header().Get("ETag") != etag || head.Body.Len() != 0 {
		t.Fatalf("HEAD = %d etag %q body %d bytes", head.Code, head.Header().Get("ETag"), head.Body.Len())
	}

	for _, m := range []string{http.MethodPost, http.MethodDelete, http.MethodPatch} {
		res := do(t, h, m, "/api/config")
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD, PUT" {
			t.Fatalf("%s = %d Allow %q", m, res.Code, res.Header().Get("Allow"))
		}
	}
}

func TestPutConfig(t *testing.T) {
	store := testStore(t)
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	_, etag := store.Get()

	res := put(t, h, putReq{body: validBody, contentType: "application/json; charset=utf-8", ifMatch: etag})
	if res.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", res.Code, res.Body.String())
	}
	newEtag := res.Header().Get("ETag")
	if newEtag == "" || newEtag == etag {
		t.Fatalf("etag = %q", newEtag)
	}
	get := do(t, h, http.MethodGet, "/api/config")
	if !bytes.Equal(get.Body.Bytes(), res.Body.Bytes()) || get.Header().Get("ETag") != newEtag {
		t.Fatal("GET after PUT does not return the stored document")
	}
	if !strings.Contains(get.Body.String(), `"slug": "home"`) {
		t.Fatalf("stored document = %s", get.Body.String())
	}
}

func TestPutConfigErrors(t *testing.T) {
	big := `{"version":1,"boards":[],"x":"` + strings.Repeat("a", 1<<20) + `"}`
	invalidDoc := strings.Replace(validBody, `"https://jf.lan"`, `"javascript:alert(1)"`, 1)
	tests := []struct {
		name       string
		req        func(etag string) putReq
		wantStatus int
		wantCode   string
	}{
		{"missing If-Match", func(string) putReq { return putReq{body: validBody, contentType: "application/json"} }, 428, "precondition_required"},
		{"stale If-Match", func(string) putReq {
			return putReq{body: validBody, contentType: "application/json", ifMatch: `"0000000000000000"`}
		}, 412, "stale"},
		{"no content type", func(e string) putReq { return putReq{body: validBody, ifMatch: e} }, 415, "unsupported_media_type"},
		{"form content type", func(e string) putReq {
			return putReq{body: validBody, contentType: "application/x-www-form-urlencoded", ifMatch: e}
		}, 415, "unsupported_media_type"},
		{"too large", func(e string) putReq { return putReq{body: big, contentType: "application/json", ifMatch: e} }, 413, "too_large"},
		{"malformed json", func(e string) putReq {
			return putReq{body: `{"version":1,`, contentType: "application/json", ifMatch: e}
		}, 422, "invalid_json"},
		{"unknown field", func(e string) putReq {
			return putReq{body: `{"version":1,"boards":[],"x":1}`, contentType: "application/json", ifMatch: e}
		}, 422, "unknown_field"},
		{"newer version", func(e string) putReq {
			return putReq{body: `{"version":99,"boards":[]}`, contentType: "application/json", ifMatch: e}
		}, 422, "unsupported_version"},
		{"invalid document", func(e string) putReq {
			return putReq{body: invalidDoc, contentType: "application/json", ifMatch: e}
		}, 422, "invalid_config"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := config.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			before, etag := store.Get()
			h := New(Options{Version: "dev", Static: builtUI, Config: store})

			res := put(t, h, tt.req(etag))
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", res.Code, tt.wantStatus, res.Body.String())
			}
			var got struct {
				Error   string           `json:"error"`
				Details []config.Problem `json:"details"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.Error != tt.wantCode {
				t.Fatalf("body = %s, want error %q", res.Body.String(), tt.wantCode)
			}
			if tt.wantCode == "unknown_field" {
				if len(got.Details) != 1 || got.Details[0].Path != "x" {
					t.Fatalf("details = %v, want the field name x", got.Details)
				}
			}
			if tt.wantCode == "invalid_config" {
				want := config.Problem{Path: "boards[0].sections[0].cards[0].options.url", Code: config.CodeInvalidURL}
				if len(got.Details) != 1 || got.Details[0] != want {
					t.Fatalf("details = %v, want [%v]", got.Details, want)
				}
			}
			onDisk, _ := os.ReadFile(filepath.Join(dir, config.FileName))
			if !bytes.Equal(onDisk, before) {
				t.Fatal("config.json changed after a rejected PUT")
			}
		})
	}
}

func TestPutConfigCrossOrigin(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		wantStatus int
	}{
		{"cross-site fetch metadata", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"mismatching origin without fetch metadata", map[string]string{"Origin": "https://evil.example"}, 403},
		{"same-origin fetch metadata", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"matching origin", map[string]string{"Origin": "http://localhost"}, 200},
		{"no browser headers (curl)", nil, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := config.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			before, etag := store.Get()
			h := New(Options{Version: "dev", Static: builtUI, Config: store})
			res := put(t, h, putReq{body: validBody, contentType: "application/json", ifMatch: etag, headers: tt.headers})
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantStatus)
			}
			if tt.wantStatus == 403 {
				onDisk, _ := os.ReadFile(filepath.Join(dir, config.FileName))
				if !bytes.Equal(onDisk, before) {
					t.Fatal("config.json changed after a cross-origin PUT")
				}
			}
		})
	}
}

func TestPutConfigWriteFailure(t *testing.T) {
	dir := t.TempDir()
	store, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, etag := store.Get()
	h := New(Options{Version: "dev", Static: builtUI, Config: store})
	if err := os.RemoveAll(dir); err != nil { // the temp file can no longer be created
		t.Fatal(err)
	}
	res := put(t, h, putReq{body: validBody, contentType: "application/json", ifMatch: etag})
	if res.Code != http.StatusInternalServerError || !strings.Contains(res.Body.String(), `"internal"`) {
		t.Fatalf("PUT = %d %s, want 500 internal", res.Code, res.Body.String())
	}
	get := do(t, h, http.MethodGet, "/api/config")
	if !bytes.Equal(get.Body.Bytes(), before) || get.Header().Get("ETag") != etag {
		t.Fatal("served document changed after a failed write")
	}
}
