package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// M9c AC3: the packages in docs/plugins/examples load as installed plugins
// and their cards map the recorded upstream responses next to them onto
// values the host accepts. No network: every request goes to httptest.

var examplesDir = filepath.Join("..", "..", "docs", "plugins", "examples")

// exampleNames lists the example packages (not their *.response.json).
func exampleNames(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range paths {
		if name := filepath.Base(p); !strings.HasSuffix(name, ".response.json") {
			names = append(names, strings.TrimSuffix(name, ".json"))
		}
	}
	return names
}

func readExample(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(examplesDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// parseExample parses an example as the installer would, from the release
// "v" + its own manifest version of github.com/example/navidock-<name>.
func parseExample(t *testing.T, name string) Package {
	t.Helper()
	data := readExample(t, name+".json")
	var v struct {
		Manifest struct {
			Version string `json:"version"`
		} `json:"manifest"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	pkg, err := Parse(data, declarativeExpect("example/navidock-"+name, "v"+v.Manifest.Version))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return pkg
}

func TestExamplesParse(t *testing.T) {
	names := exampleNames(t)
	for _, want := range []string{"public-api", "with-connection", "forecast"} {
		if !slices.Contains(names, want) {
			t.Errorf("docs/plugins/examples has no %s.json", want)
		}
	}
	for _, name := range names {
		pkg := parseExample(t, name)
		if _, err := (Declarative{}).New(pkg); err != nil {
			t.Errorf("%s: New = %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(examplesDir, name+".response.json")); err != nil {
			t.Errorf("%s: no recorded response: %v", name, err)
		}
	}
}

// fetchExample runs the example's only card against an https upstream
// serving its recorded response. The upstream's client dials the test
// server whatever the host, so the destination guard sees the declared host.
func fetchExample(t *testing.T, name string, options string) (integration.Value, *upstream) {
	t.Helper()
	pkg := parseExample(t, name)
	impl, err := (Declarative{}).New(pkg)
	if err != nil {
		t.Fatal(err)
	}
	up := newUpstream(t, true, jsonHandler(readExample(t, name+".response.json")))
	spec := pkg.Manifest.Cards[0]
	v, err := impl.Fetch(t.Context(), integration.Card{Type: spec.Type, Options: json.RawMessage(options)},
		integration.Env{HTTP: up.client(), UserAgent: "NaviDock/test"})
	if err != nil {
		t.Fatalf("%s: Fetch = %v", name, err)
	}
	v, err = integration.CheckValueWith(spec.View, spec.Stat, v, pkg.Manifest.I18n["en"])
	if err != nil {
		t.Fatalf("%s: CheckValue = %v", name, err)
	}
	return v, up
}

func TestExamplePublicAPI(t *testing.T) {
	v, up := fetchExample(t, "public-api", `{"list":"front_page","limit":10}`)
	r := up.last(t)
	if r.Host != "hn.algolia.com" || r.URL.Path != "/api/v1/search" || r.URL.RawQuery != "hitsPerPage=10&tags=front_page" {
		t.Fatalf("request = %s %s", r.Host, r.URL)
	}
	var data struct {
		Items []map[string]string `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &data); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"title": "A tiny homelab dashboard in a single Go binary", "url": "https://example.com/blog/tiny-dashboard",
			"source": "alice", "time": "2026-12-08T07:12:44Z", "summary": "412 points, 87 comments"},
		// No url (null) and no comment count (absent): left out.
		{"title": "Ask HN: What do you run on your Raspberry Pi?", "source": "bob", "time": "2026-12-08T06:01:10Z", "summary": "230 points, 153 comments"},
		{"title": "Writing JSON Pointer by hand", "url": "https://example.org/json-pointer", "source": "carol", "time": "2026-12-08T05:45:00Z"},
	}
	got, _ := json.Marshal(data.Items)
	exp, _ := json.Marshal(want)
	if string(got) != string(exp) {
		t.Fatalf("items = %s\nwant    %s", got, exp)
	}
	if v.Stat == nil || *v.Stat != (integration.Stat{Value: "3", Unit: "stories", Label: "Hacker News"}) {
		t.Fatalf("stat = %+v", v.Stat)
	}
}

func TestExampleForecast(t *testing.T) {
	v, up := fetchExample(t, "forecast", `{"place":"New York"}`)
	r := up.last(t)
	if r.Host != "wttr.in" || r.URL.EscapedPath() != "/New%20York" || r.URL.RawQuery != "format=j1" {
		t.Fatalf("request = %s %s", r.Host, r.URL)
	}
	var data struct {
		Place string `json:"place"`
		Days  []struct {
			Date       string `json:"date"`
			Condition  string `json:"condition"`
			Min, Max   int
			PrecipProb *int `json:"precipProb"`
		} `json:"days"`
	}
	if err := json.Unmarshal(v.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.Place != "Madrid" || len(data.Days) != 3 {
		t.Fatalf("data = %s", v.Data)
	}
	got := []string{}
	for _, d := range data.Days {
		got = append(got, d.Date+" "+d.Condition)
	}
	// The third day's noon code is not in the map: the default.
	want := []string{"2026-12-08 partly-cloudy", "2026-12-09 rain", "2026-12-10 unknown"}
	if !slices.Equal(got, want) || data.Days[2].Min != -1 || data.Days[1].PrecipProb == nil || *data.Days[1].PrecipProb != 89 {
		t.Fatalf("days = %s", v.Data)
	}
	if v.Stat == nil || *v.Stat != (integration.Stat{Value: "12", Unit: "°C", Label: "Madrid", Condition: "partly-cloudy"}) {
		t.Fatalf("stat = %+v", v.Stat)
	}
}

// The connection example runs through the host Fetcher with a secret saved
// for the plugin's repository and the connection's address: the upstream gets
// it in the header the manifest names, the value never contains it.
func TestExampleWithConnection(t *testing.T) {
	const secret = "0123456789abcdef-example-token"
	pkg := parseExample(t, "with-connection")
	impl, err := (Declarative{}).New(pkg)
	if err != nil {
		t.Fatal(err)
	}
	body := readExample(t, "with-connection.response.json")
	up := newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paperless/api/statistics/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		jsonHandler(body)(w, r)
	})
	reg, err := integration.NewRegistryWithPlugins(nil, []integration.Integration{impl})
	if err != nil {
		t.Fatal(err)
	}
	src, ok := reg.SecretSource("paperless-types")
	if !ok || src == "" {
		t.Fatalf("secret source = %q, %v", src, ok)
	}
	// The user typed the address with the path Paperless-ngx runs under.
	conn, err := integration.ResolveConnection(pkg.Manifest.Connection, "c1", json.RawMessage(`{"url":"`+up.URL+`/paperless"}`), false)
	if err != nil {
		t.Fatal(err)
	}
	saved := secretsMap{"c1": {Integration: "paperless-types", Source: src, Origin: conn.Origin, Value: secret, Rev: "r1"}}
	conn.SecretRev = "r1"
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: saved})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	spec := pkg.Manifest.Cards[0]
	res, ok := f.Start(integration.Card{Type: spec.Type, Options: json.RawMessage(`{"server":"c1"}`), Connection: &conn}).Wait(ctx)
	if !ok || res.Error != nil || res.Value == nil {
		t.Fatalf("result = %+v", res)
	}
	r := up.last(t)
	if got := r.Header.Get("Authorization"); got != "Token "+secret {
		t.Fatalf("Authorization = %q, want the saved secret", got)
	}
	v, err := integration.CheckValueWith(spec.View, spec.Stat, *res.Value, pkg.Manifest.I18n["en"])
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(v)
	if strings.Contains(string(out), secret) {
		t.Fatalf("the value carries the secret: %s", out)
	}
	want := `{"stat":{"value":"1245","unit":"docs","label":"Paperless-ngx"},"data":{"items":[` +
		`{"label":"application/pdf","value":1180},{"label":"image/jpeg","value":41},` +
		`{"label":"image/png","value":17},{"label":"text/plain","value":7}]}}`
	if string(out) != want {
		t.Fatalf("value = %s\nwant    %s", out, want)
	}
}
