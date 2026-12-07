package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

// connDoc is a current-version document with two connections of the fake
// integration and three fake.conn cards: c1 and c2 on k1, c3 on k2.
func connDoc(t *testing.T, k1Insecure bool) config.Document {
	t.Helper()
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"fake","name":"NAS","insecureTls":%v,"options":{"url":"HTTPS://NAS.lan:443/x"}},`+
		`{"id":"k2","integration":"fake","name":"Other","options":{"url":"http://other.lan:8096"}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"c1","type":"fake.conn","w":1,"h":1,"options":{"connection":"k1"}},`+
		`{"id":"c2","type":"fake.conn","w":1,"h":1,"options":{"connection":"k1"}},`+
		`{"id":"c3","type":"fake.conn","w":1,"h":1,"options":{"connection":"k2","limit":2}}]}]}]}`, config.CurrentVersion, k1Insecure)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestValuesPassTheCardsConnection(t *testing.T) {
	cat := integrationtest.Catalog()
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, etag, err = store.Replace(etag, connDoc(t, true)); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	for id, origin := range map[string]string{"k1": "https://nas.lan", "k2": "http://other.lan:8096"} {
		if err := sec.Set(id, "fake", origin, id == "k1", "key-"+id); err != nil {
			t.Fatal(err)
		}
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec})
	res := do(t, h, http.MethodGet, "/api/values?cards=c1,c3")
	var got map[string]struct {
		Value struct {
			Data struct{ Items []struct{ Title string } }
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	titles := func(id string) string {
		var out []string
		for _, it := range got[id].Value.Data.Items {
			out = append(out, it.Title)
		}
		return strings.Join(out, " | ")
	}
	if want := `k1 | https://nas.lan | {"url":"HTTPS://NAS.lan:443/x"} | insecure`; titles("c1") != want {
		t.Errorf("c1 fetched with %q, want %q", titles("c1"), want)
	}
	if want := `k2 | http://other.lan:8096 | {"url":"http://other.lan:8096"}`; titles("c3") != want {
		t.Errorf("c3 fetched with %q, want %q", titles("c3"), want)
	}

	// Cards on the same connection with equal options share a cache entry;
	// the connection's insecureTls is part of the key.
	ci := cardIndex{store: store, cat: cat, fetcher: fetcher, secrets: sec}
	key := func(id string) string {
		index, reg := ci.get()
		return integration.Key(index[id].card, reg.Version("fake.conn"))
	}
	c1, c2, c3 := key("c1"), key("c2"), key("c3")
	if c1 != c2 || c1 == c3 {
		t.Fatalf("keys c1 %s, c2 %s, c3 %s", c1, c2, c3)
	}
	if _, _, err := store.Replace(etag, connDoc(t, false)); err != nil {
		t.Fatal(err)
	}
	if key("c1") == c1 || key("c3") != c3 {
		t.Fatal("the key did not follow the connection's insecureTls")
	}
}
