package integration

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type bodyStub struct {
	status int
	body   io.ReadCloser
}

func (s bodyStub) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: s.status, Body: s.body, Request: r}, nil
}

type failingBody struct{ closed *bool }

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }
func (f failingBody) Close() error           { *f.closed = true; return nil }

func subsonicTestAuth() *subsonicAuth {
	return &subsonicAuth{
		origin: "https://nas.lan", user: "ana", password: subsonicPassword,
		gate: &basicAuth{store: newSignInStore(), key: "k", origin: "https://nas.lan", now: time.Now, budget: newLoginBudget()},
	}
}

func TestSubsonicOutcome(t *testing.T) {
	big := strings.Repeat("x", subsonicPeek+10)
	tests := []struct {
		name string
		body string
		want int
	}{
		{"small ok", `{"subsonic-response":{"status":"ok"}}`, http.StatusOK},
		{"small refusal", `{"subsonic-response":{"status":"failed","error":{"code":40}}}`, http.StatusUnauthorized},
		{"small html", `<html>login</html>`, http.StatusBadRequest},
		{"large subsonic data", `{"subsonic-response":{"status":"ok","pad":"` + big + `"}}`, http.StatusOK},
		{"large subsonic data after whitespace", " \n\t" + `{"subsonic-response":{"status":"ok","pad":"` + big + `"}}`, http.StatusOK},
		{"large html", "<html><body>" + big + "</body></html>", http.StatusBadRequest},
		{"large other json", `{"other":"` + big + `"}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tt.body))}
			got, err := subsonicOutcome(resp)
			if err != nil || got != tt.want {
				t.Fatalf("got %d, %v; want %d", got, err, tt.want)
			}
			// The part that was read is put back.
			all, _ := io.ReadAll(resp.Body)
			if string(all) != tt.body {
				t.Fatalf("body changed: %d bytes, want %d", len(all), len(tt.body))
			}
		})
	}
}

func TestSubsonicUnknownAnswerProvesNothing(t *testing.T) {
	big := strings.Repeat("x", subsonicPeek+10)
	for name, tt := range map[string]struct {
		body     string
		verified bool
	}{
		"an html page of a proxy":     {"<html>" + big + "</html>", false},
		"a big valid Subsonic answer": {`{"subsonic-response":{"status":"ok","pad":"` + big + `"}}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			a := subsonicTestAuth()
			tr := subsonicTransport{base: bodyStub{200, io.NopCloser(strings.NewReader(tt.body))}, a: a}
			req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://nas.lan/rest/x?f=json", nil)
			resp, err := tr.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			st := a.gate.store
			st.mu.Lock()
			_, ok := st.verified["k"]
			st.mu.Unlock()
			if ok != tt.verified {
				t.Fatalf("verified = %v, want %v", ok, tt.verified)
			}
		})
	}
}

func TestSubsonicPeekErrorReturnsNoResponse(t *testing.T) {
	closed := false
	tr := subsonicTransport{base: bodyStub{200, failingBody{&closed}}, a: subsonicTestAuth()}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://nas.lan/rest/x?f=json", nil)
	resp, err := tr.RoundTrip(req) //nolint:bodyclose // the response is nil here
	if err == nil || resp != nil {
		t.Fatalf("got %v, %v; want nil response and an error", resp, err)
	}
	if !closed {
		t.Fatal("the body was not closed")
	}
}
