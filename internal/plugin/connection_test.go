package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

// M8f: plugin connections (ADR 0021 Q6 = B, ADR 0023).

const testSecret = "s3cr3t-Value_42"

// connManifest is checkBase with a connection (url, site, flag; a header
// secret) and a "conn" connection field on the card.
func connManifest(t *testing.T) integration.Manifest {
	t.Helper()
	m := checkBase(t)
	m.Connection = &integration.ConnectionSpec{LabelKey: "f.limit", URLField: "url",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "f.limit", Required: true},
			{Key: "site", Type: integration.FieldText, LabelKey: "f.limit"},
			{Key: "flag", Type: integration.FieldBoolean, LabelKey: "f.limit"},
			{Key: "mirror", Type: integration.FieldURL, LabelKey: "f.limit"},
		},
		Secret: &integration.SecretSpec{LabelKey: "f.limit", In: integration.SecretInHeader, Name: "X-Api-Key", Prefix: "Key "},
	}
	m.Cards[0].Fields = append(m.Cards[0].Fields, integration.Field{Key: "conn", Type: integration.FieldConnection, LabelKey: "f.limit", Required: true})
	return m
}

func compileConn(t *testing.T, m integration.Manifest, perms, fetch string) (*declarative, []Problem) {
	t.Helper()
	var p json.RawMessage
	if perms != "" {
		p = json.RawMessage(perms)
	}
	return compile(p, map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch)}, m, Declarative{DeniedHeaders: []string{"X-Navidock-Who"}}.denied)
}

const items = `"data": {"items": {"each": "/a", "title": "/t"}}`

// AC1: the secret header name follows the plugin header rules, except
// Authorization.
func TestConnectionSecretName(t *testing.T) {
	tests := []struct {
		in, name string
		denied   bool
	}{
		{"header", "X-Api-Key", false},
		{"header", "Authorization", false},
		{"header", "authorization", false},
		{"header", "Remote-User", true},
		{"header", "X-Forwarded-User", true},
		{"header", "X-Navidock-Who", true}, // the host's -auth-header
		{"header", "Cookie", true},
		{"query", "remote-user", false}, // a query parameter is not a header
	}
	for _, tt := range tests {
		t.Run(tt.in+" "+tt.name, func(t *testing.T) {
			m := connManifest(t)
			m.Connection.Secret.In, m.Connection.Secret.Name = tt.in, tt.name
			_, ps := compileConn(t, m, "", `{"url": "{{connection.url}}/", `+items+`}`)
			var want []Problem
			if tt.denied {
				want = []Problem{{Path: "manifest.connection.secret.name", Code: CodeDeniedHeader}}
			}
			if !reflect.DeepEqual(ps, want) {
				t.Fatalf("problems %v, want %v", ps, want)
			}
		})
	}
}

// AC2: where {{connection.<key>}} placeholders may go.
func TestConnectionPlaceholdersCheck(t *testing.T) {
	const url = "manifest.cards[0].fetch.url"
	tests := []struct {
		name, fetch string
		noConnField bool
		want        []Problem
	}{
		{"url start, path, query and header", `{"url": "{{connection.url}}/api/{{connection.site}}", "query": {"s": "{{connection.site}}"}, "headers": {"X-Site": "{{connection.site}}"}, ` + items + `}`, false, nil},
		{"url start alone", `{"url": "{{connection.url}}", ` + items + `}`, false, nil},
		{"url start then query", `{"url": "{{connection.url}}?a=1", ` + items + `}`, false, nil},
		// A connection card's requests start at the connection's urlField,
		// so a redirect from another server cannot pick a path on it.
		{"card url with a connection", `{"url": "{{options.server}}/{{connection.site}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"fixed host with a connection", `{"url": "https://api.example.org/{{connection.site}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"other url field of the connection at the start", `{"url": "{{connection.mirror}}/api", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"no connection field on the card", `{"url": "{{connection.url}}/", ` + items + `}`, true, []Problem{{Path: url, Code: CodeUnknownOption}}},
		{"unknown connection field", `{"url": "{{connection.url}}/{{connection.nope}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeUnknownOption}}},
		{"boolean connection field", `{"url": "{{connection.url}}/{{connection.flag}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidOptionType}}},
		{"connection value in the host", `{"url": "https://{{connection.site}}.example.org/", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"connection value as the whole authority", `{"url": "https://{{connection.site}}/x", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"connection url after the start", `{"url": "{{options.server}}/{{connection.url}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"connection url glued to a host part", `{"url": "{{connection.url}}.evil.example/", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"connection value in the query string of the url", `{"url": "{{connection.url}}/x?a={{connection.site}}", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidPlacement}}},
		{"connection url in a header", `{"url": "{{connection.url}}/", "headers": {"X-U": "{{connection.url}}"}, ` + items + `}`, false, nil},
		{"connection field as an option", `{"url": "{{options.conn}}/", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidOptionType}}},
		{"other namespace", `{"url": "{{secret.value}}/", ` + items + `}`, false, []Problem{{Path: url, Code: CodeInvalidTemplate}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := connManifest(t)
			if tt.noConnField {
				m.Cards[0].Fields = m.Cards[0].Fields[:len(m.Cards[0].Fields)-1]
			}
			_, ps := compileConn(t, m, `{"hosts":["api.example.org"]}`, tt.fetch)
			if !reflect.DeepEqual(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
		})
	}
}

// AC6: the preview knows which requests start at the connection address and
// which connection fields travel with them.
func TestConnectionTargets(t *testing.T) {
	pkg := func(fetch string) Package {
		return Package{Runtime: RuntimeDeclarative, Manifest: connManifest(t),
			Fetch: map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch)}}
	}
	got := Targets(pkg(`{"url": "{{connection.url}}/{{options.name}}", "headers": {"X-Site": "{{connection.site}}"}, ` + items + `}`))
	want := CardTarget{Connection: true, Fields: []string{"name"}, ConnectionFields: []string{"site"}}
	if !reflect.DeepEqual(got["pihole.summary"], want) {
		t.Fatalf("connection start: %+v, want %+v", got["pihole.summary"], want)
	}
	got = Targets(pkg(`{"url": "{{connection.url}}/x", "query": {"u": "{{connection.mirror}}"}, ` + items + `}`))
	want = CardTarget{Connection: true, Fields: []string{}, ConnectionFields: []string{"mirror"}}
	if !reflect.DeepEqual(got["pihole.summary"], want) {
		t.Fatalf("other url field sent: %+v, want %+v", got["pihole.summary"], want)
	}
}

// A redirect that leaves the connection's origin may not come back to it:
// another server cannot pick a path on the user's server for the secret.
func TestConnectionGuardRefusesComingBack(t *testing.T) {
	up := newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
		switch r.Host + r.URL.Path {
		case "nas.lan:8080/":
			http.Redirect(w, r, "http://other.lan/x", http.StatusFound)
		case "other.lan/x":
			http.Redirect(w, r, "http://nas.lan:8080/admin/delete", http.StatusFound)
		default:
			_, _ = w.Write([]byte(`{"a":[]}`))
		}
	})
	d, ps := compileConn(t, connManifest(t), "", `{"url": "{{connection.url}}/", `+items+`}`)
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	// The card's own url option makes other.lan an allowed origin.
	card := connCard(t, "http://nas.lan:8080", map[string]any{"server": "http://other.lan"}, nil)
	_, err := d.Fetch(t.Context(), card, integration.Env{HTTP: up.client()})
	if !errors.Is(err, outbound.ErrBlocked) {
		t.Fatalf("err = %v, want blocked", err)
	}
	for range 2 {
		up.last(t)
	}
	select {
	case r := <-up.reqs:
		t.Fatalf("the hop back reached %s%s", r.Host, r.URL.Path)
	default:
	}
}

// connCard is a card of connManifest whose connection is at connURL.
func connCard(t *testing.T, connURL string, opts map[string]any, connOpts map[string]any) integration.Card {
	t.Helper()
	if opts == nil {
		opts = map[string]any{}
	}
	opts["conn"] = "c1"
	if connOpts == nil {
		connOpts = map[string]any{}
	}
	connOpts["url"] = connURL
	o, _ := json.Marshal(opts)
	co, _ := json.Marshal(connOpts)
	u, err := url.Parse(connURL)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := integration.Origin(u)
	return integration.Card{Type: "pihole.summary", Options: o,
		Connection: &integration.Connection{ID: "c1", Options: co, Origin: origin, SecretRev: "r1"}}
}

// AC2: values come from the card's connection, escaped like options.
func TestConnectionRequest(t *testing.T) {
	up := newUpstream(t, false, jsonHandler([]byte(`{"a":[]}`)))
	d, ps := compileConn(t, connManifest(t), "", `{"url": "{{connection.url}}/api/{{connection.site}}/{{options.name}}",
		"query": {"s": "{{connection.site}}"}, "headers": {"X-Site": "{{connection.site}}"}, `+items+`}`)
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	card := connCard(t, "http://NAS.lan:8080/base/", map[string]any{"name": "n"}, map[string]any{"site": "a/b?c#d"})
	if _, err := d.Fetch(t.Context(), card, integration.Env{HTTP: up.client()}); err != nil {
		t.Fatal(err)
	}
	r := up.last(t)
	if r.Host != "NAS.lan:8080" || r.RequestURI != "/base/api/a%2Fb%3Fc%23d/n?s=a%2Fb%3Fc%23d" || r.Header.Get("X-Site") != "a/b?c#d" {
		t.Fatalf("request = %s %s %v", r.Host, r.RequestURI, r.Header)
	}

	// Without its connection the card sends nothing.
	card.Connection = nil
	_, err := d.Fetch(t.Context(), card, integration.Env{HTTP: up.client()})
	if e := fetchErr(t, err); e.Code != integration.CodeInvalidOptions || up.dials.Load() != 1 {
		t.Fatalf("err = %v, %d connections", err, up.dials.Load())
	}
}

// AC3: the guard allows the connection origin the host derived, on every
// hop, and nothing else of that host.
func TestConnectionGuard(t *testing.T) {
	tests := []struct {
		name     string
		redirect string
		origin   string // overrides the host-derived origin
		blocked  bool
	}{
		{"connection origin", "", "", false},
		{"redirect within the origin", "http://nas.lan:8080/y", "", false},
		{"redirect to another port", "http://nas.lan:9090/y", "", true},
		{"redirect to https", "https://nas.lan:8080/y", "", true},
		{"redirect to another host", "http://evil.example/y", "", true},
		// The plugin cannot pick the origin: only Card.Connection.Origin counts.
		{"origin from the host only", "", "http://other.lan", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
				if tt.redirect != "" && r.URL.Path == "/" {
					http.Redirect(w, r, tt.redirect, http.StatusFound)
					return
				}
				_, _ = w.Write([]byte(`{"a":[]}`))
			})
			d, ps := compileConn(t, connManifest(t), "", `{"url": "{{connection.url}}/", `+items+`}`)
			if len(ps) > 0 {
				t.Fatal(ps)
			}
			card := connCard(t, "http://nas.lan:8080", nil, nil)
			if tt.origin != "" {
				card.Connection.Origin = tt.origin
			}
			_, err := d.Fetch(t.Context(), card, integration.Env{HTTP: up.client()})
			if !tt.blocked {
				if err != nil {
					t.Fatalf("err = %v, want allowed", err)
				}
				return
			}
			if !errors.Is(err, outbound.ErrBlocked) {
				t.Fatalf("err = %v, want blocked", err)
			}
		})
	}
}

// #90 = A: requests to the connection stay under the path of the typed URL,
// on the first request and on every redirect hop.
func TestConnectionGuardPath(t *testing.T) {
	tests := []struct {
		name, connURL, url, redirect string
		blocked                      bool
	}{
		{"under the path", "http://nas.lan:8080/sonarr", "{{connection.url}}/api/v3/queue", "", false},
		{"the path itself, with a query", "http://nas.lan:8080/sonarr/", "{{connection.url}}?x=1", "", false},
		{"root allows every path", "http://nas.lan:8080", "{{connection.url}}/other/api", "", false},
		{"dot segments leave the path", "http://nas.lan:8080/sonarr", "{{connection.url}}/../radarr/api", "", true},
		{"escaped dot segments", "http://nas.lan:8080/sonarr", "{{connection.url}}/%2e%2e/radarr/api", "", true},
		{"escaped slash", "http://nas.lan:8080/sonarr", "{{connection.url}}/..%2Fradarr", "", true},
		// Some servers treat a backslash as a slash.
		{"backslash", "http://nas.lan:8080/sonarr", "{{connection.url}}/..%5Cradarr", "", true},
		{"redirect with a backslash", "http://nas.lan:8080/sonarr", "{{connection.url}}/", "http://nas.lan:8080/sonarr/..%5Cradarr", true},
		// Tomcat and Jetty drop ";params" before resolving dot segments.
		{"dot segment with parameters", "http://nas.lan:8080/sonarr", "{{connection.url}}/..;/manager/text/list", "", true},
		{"dot segment with escaped parameters", "http://nas.lan:8080/sonarr", "{{connection.url}}/..%3Bx/manager", "", true},
		{"single dot with parameters", "http://nas.lan:8080/sonarr", "{{connection.url}}/.;/api", "", true},
		// A proxy that decodes twice would see dots or slashes.
		{"double-encoded dots", "http://nas.lan:8080/sonarr", "{{connection.url}}/%252e%252e/radarr", "", true},
		{"a parameter on a normal segment", "http://nas.lan:8080/sonarr", "{{connection.url}}/api;v=3/queue", "", false},
		{"redirect within the path", "http://nas.lan:8080/sonarr", "{{connection.url}}/", "http://nas.lan:8080/sonarr/login", false},
		{"redirect out of the path", "http://nas.lan:8080/sonarr", "{{connection.url}}/", "http://nas.lan:8080/radarr/api", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
				if tt.redirect != "" && r.URL.Path == "/sonarr/" {
					http.Redirect(w, r, tt.redirect, http.StatusFound)
					return
				}
				_, _ = w.Write([]byte(`{"a":[]}`))
			})
			d, ps := compileConn(t, connManifest(t), "", `{"url": "`+tt.url+`", `+items+`}`)
			if len(ps) > 0 {
				t.Fatal(ps)
			}
			_, err := d.Fetch(t.Context(), connCard(t, tt.connURL, nil, nil), integration.Env{HTTP: up.client()})
			switch {
			case tt.blocked && !errors.Is(err, outbound.ErrBlocked):
				t.Fatalf("err = %v, want blocked", err)
			case !tt.blocked && err != nil:
				t.Fatalf("err = %v, want allowed", err)
			}
		})
	}
}

// secretsMap is an in-memory integration.SecretSource.
type secretsMap map[string]integration.Secret

func (s secretsMap) Secret(id string) (integration.Secret, bool) {
	v, ok := s[id]
	return v, ok
}

// fetchVia fetches card through the host Fetcher with secrets.
func fetchVia(t *testing.T, impl integration.Integration, card integration.Card, secrets integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistryWithPlugins(nil, []integration.Integration{impl})
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: secrets})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	res, ok := f.Start(card).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

// AC4 + AC5: the host injects the secret into requests to the connection
// origin only; it never reaches another origin, a value or an error.
func TestConnectionSecret(t *testing.T) {
	type hit struct {
		server string
		r      *http.Request
	}
	tests := []struct {
		name string
		// secret changes the spec (nil = header X-Api-Key with prefix "Key ").
		secret *integration.SecretSpec
		// source is the plugin's source ("" = github.com/Alice/homebox,
		// "-" = none).
		source   string
		stored   func(s *integration.Secret, b string)
		conn     func(w http.ResponseWriter, r *http.Request, b string)
		wantCode string
		check    func(t *testing.T, hits []hit)
	}{
		{name: "header, replacing the plugin's own",
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 1 || hits[0].r.Header.Values("X-Api-Key")[0] != "Key "+testSecret || len(hits[0].r.Header.Values("X-Api-Key")) != 1 {
					t.Fatalf("hits = %v", hits)
				}
			}},
		{name: "query, replacing the plugin's own",
			secret: &integration.SecretSpec{LabelKey: "f.limit", In: integration.SecretInQuery, Name: "key"},
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 1 || !reflect.DeepEqual(hits[0].r.URL.Query()["key"], []string{testSecret}) {
					t.Fatalf("hits = %v", hits[0].r.URL)
				}
			}},
		{name: "redirect to another allowed origin drops the secret",
			conn: func(w http.ResponseWriter, r *http.Request, b string) {
				http.Redirect(w, r, b+"/elsewhere", http.StatusFound)
			},
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 2 || hits[1].server != "b" {
					t.Fatalf("hits = %v", hits)
				}
				if r := hits[1].r; r.Header.Get("X-Api-Key") != "" || strings.Contains(r.URL.String(), testSecret) {
					t.Fatalf("the secret reached the other origin: %v %v", r.URL, r.Header)
				}
			}},
		{name: "secret saved for another origin",
			stored:   func(s *integration.Secret, b string) { s.Origin = b },
			wantCode: integration.CodeMissingSecret,
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 0 {
					t.Fatalf("hits = %v, want none", hits)
				}
			}},
		{name: "secret saved for another integration",
			stored:   func(s *integration.Secret, _ string) { s.Integration = "jellyfin" },
			wantCode: integration.CodeMissingSecret,
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 0 {
					t.Fatalf("hits = %v, want none", hits)
				}
			}},
		// #75 = B: a secret is bound to the plugin's source repository too.
		{name: "same id from another repository",
			source:   "github.com/mallory/homebox",
			wantCode: integration.CodeMissingSecret,
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 0 {
					t.Fatalf("hits = %v, want none", hits)
				}
			}},
		{name: "same repository, other letter case (an update)",
			source: "github.com/alice/HomeBox",
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 1 || hits[0].r.Header.Get("X-Api-Key") != "Key "+testSecret {
					t.Fatalf("hits = %v", hits)
				}
			}},
		{name: "secret saved before source binding",
			stored:   func(s *integration.Secret, _ string) { s.Source = "" },
			wantCode: integration.CodeMissingSecret,
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 0 {
					t.Fatalf("hits = %v, want none", hits)
				}
			}},
		{name: "plugin without a source binds no secret",
			source:   "-",
			stored:   func(s *integration.Secret, _ string) { s.Source = "plugin:" },
			wantCode: integration.CodeMissingSecret,
			check: func(t *testing.T, hits []hit) {
				if len(hits) != 0 {
					t.Fatalf("hits = %v, want none", hits)
				}
			}},
		{name: "a value echoing the secret is refused",
			conn: func(w http.ResponseWriter, r *http.Request, _ string) {
				_, _ = w.Write([]byte(`{"a":[{"t":"key is ` + strings.TrimPrefix(r.Header.Get("X-Api-Key"), "Key ") + `"}]}`))
			},
			wantCode: integration.CodeInvalidValue},
		// The title is cut to 300 runes after mapping: a secret placed so the
		// cut keeps only its start is still refused.
		{name: "a value echoing the secret past the title limit is refused",
			conn: func(w http.ResponseWriter, r *http.Request, _ string) {
				key := strings.TrimPrefix(r.Header.Get("X-Api-Key"), "Key ")
				_, _ = w.Write([]byte(`{"a":[{"t":"` + strings.Repeat("x", 300-len(key)+1) + key + `"}]}`))
			},
			wantCode: integration.CodeInvalidValue},
		{name: "upstream 401",
			conn: func(w http.ResponseWriter, _ *http.Request, _ string) {
				w.WriteHeader(http.StatusUnauthorized)
			},
			wantCode: integration.CodeUpstreamUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hits := make(chan hit, 10)
			serve := func(name string, h func(w http.ResponseWriter, r *http.Request)) *upstream {
				return newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
					hits <- hit{name, r}
					h(w, r)
				})
			}
			ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"a":[{"t":"fine"}]}`)) }
			b := serve("b", ok)
			a := serve("a", func(w http.ResponseWriter, r *http.Request) {
				if tt.conn != nil {
					tt.conn(w, r, b.URL)
					return
				}
				ok(w, r)
			})
			m := connManifest(t)
			if tt.secret != nil {
				m.Connection.Secret = tt.secret
			}
			d, ps := compileConn(t, m, "", `{"url": "{{connection.url}}/", "headers": {"X-Api-Key": "plugin"}, "query": {"key": "plugin"}, `+items+`}`)
			if len(ps) > 0 {
				t.Fatal(ps)
			}
			switch d.source = tt.source; tt.source {
			case "":
				d.source = "github.com/Alice/homebox"
			case "-":
				d.source = ""
			}
			// The card's own url option is b, so the guard allows it.
			card := connCard(t, a.URL, map[string]any{"server": b.URL}, nil)
			stored := integration.Secret{Integration: "pihole", Source: "plugin:github.com/alice/homebox", Origin: card.Connection.Origin, Value: testSecret, Rev: "r1"}
			if tt.stored != nil {
				tt.stored(&stored, b.URL)
			}
			res := fetchVia(t, d, card, secretsMap{"c1": stored})
			out, _ := json.Marshal(res)
			if strings.Contains(string(out), testSecret) {
				t.Fatalf("the result carries the secret: %s", out)
			}
			switch {
			case tt.wantCode == "" && (res.Error != nil || res.Value == nil):
				t.Fatalf("result = %s", out)
			case tt.wantCode != "" && (res.Error == nil || res.Error.Code != tt.wantCode):
				t.Fatalf("result = %s, want %s", out, tt.wantCode)
			}
			close(hits)
			var got []hit
			for h := range hits {
				got = append(got, h)
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
