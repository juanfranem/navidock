package unifi

import (
	"context"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestResolveSite(t *testing.T) {
	tests := []struct {
		name, fixture, want string
		wantID, wantCode    string
	}{
		{"one site, empty option", "sites-one.json", "", siteID, ""},
		{"one site, other name is still no match", "sites-one.json", "nope", "", integration.CodeInvalidResponse},
		{"several, empty picks default", "sites-many.json", "", siteID, ""},
		{"by internalReference", "sites-many.json", "lab01", "33333333-3333-4333-8333-333333333333", ""},
		{"by internalReference, any case", "sites-many.json", "GARAGE", "22222222-2222-4222-8222-222222222222", ""},
		{"by name, any case", "sites-many.json", "lab network", "33333333-3333-4333-8333-333333333333", ""},
		{"by name with spaces around", "sites-many.json", "  Garage Office ", "22222222-2222-4222-8222-222222222222", ""},
		{"no match", "sites-many.json", "attic", "", integration.CodeInvalidResponse},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := newUpstream(t)
			u.use("/sites", tc.fixture)
			base, err := baseURL(&integration.Connection{Options: []byte(`{"url":"` + u.url() + `"}`)})
			if err != nil {
				t.Fatal(err)
			}
			id, err := resolveSite(context.Background(), env(), base, tc.want)
			if c, _ := code(err); c != tc.wantCode || id != tc.wantID {
				t.Errorf("id = %q, err = %v (%s), want %q %q", id, err, c, tc.wantID, tc.wantCode)
			}
		})
	}
}

func TestResolveSiteSeveralWithoutDefault(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites", 200, []byte(`{"data":[
{"id":"22222222-2222-4222-8222-222222222222","internalReference":"a","name":"A"},
{"id":"33333333-3333-4333-8333-333333333333","internalReference":"b","name":"B"}]}`))
	base, _ := baseURL(&integration.Connection{Options: []byte(`{"url":"` + u.url() + `"}`)})
	if _, err := resolveSite(context.Background(), env(), base, ""); err == nil {
		t.Error("want invalid_response with no default site")
	} else if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("code = %s", c)
	}
}

func TestResolveSiteRejectsNonUUID(t *testing.T) {
	for _, id := range []string{"../../x", "not-a-uuid", "11111111-1111-4111-8111-11111111111g", ""} {
		u := newUpstream(t)
		u.answer("/sites", 200, []byte(`{"data":[{"id":"`+id+`","internalReference":"default","name":"Default"}]}`))
		base, _ := baseURL(&integration.Connection{Options: []byte(`{"url":"` + u.url() + `"}`)})
		_, err := resolveSite(context.Background(), env(), base, "")
		if c, _ := code(err); c != integration.CodeInvalidResponse {
			t.Errorf("id %q: code = %q, want invalid_response", id, c)
		}
		if n := len(u.requests()); n != 1 {
			t.Errorf("id %q: %d requests, want only the sites list", id, n)
		}
	}
}
