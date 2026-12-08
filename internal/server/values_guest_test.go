package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
	"github.com/juanfranem/navidock/internal/secrets"
)

func TestGuestValue(t *testing.T) {
	cases := []struct {
		name, origin, data, want string
		stat, wantStat           *integration.Stat
	}{
		{
			name:   "links to the connection host go, others stay",
			origin: "https://nas.lan",
			data:   `{"items":[{"title":"a","url":"https://nas.lan/web/#/details?id=1"},{"title":"b","url":"http://NAS.lan.:8096/"},{"title":"c","url":"https://example.com/x"}]}`,
			want:   `{"items":[{"title":"a"},{"title":"b"},{"title":"c","url":"https://example.com/x"}]}`,
		},
		{
			name:   "nested summary and IPv6",
			origin: "http://[fd00::10]:8080",
			data:   `{"summary":{"name":"x","state":"ok","url":"http://[FD00:0::10]/"},"items":[{"name":"y","state":"ok","usage":{"used":1,"total":9007199254740992}}]}`,
			want:   `{"summary":{"name":"x","state":"ok"},"items":[{"name":"y","state":"ok","usage":{"used":1,"total":9007199254740992}}]}`,
		},
		{
			name:     "host-name text becomes the connection name",
			origin:   "http://192.168.1.10",
			data:     `{"summary":{"name":"192.168.1.10","state":"ok"},"items":[{"name":"plex","state":"running","url":"http://192.168.1.10:32400/web"}]}`,
			want:     `{"summary":{"name":"NAS","state":"ok"},"items":[{"name":"plex","state":"running"}]}`,
			stat:     &integration.Stat{Value: "1/1", Label: "192.168.1.10"},
			wantStat: &integration.Stat{Value: "1/1", Label: "NAS"},
		},
		{
			name:     "ids and keys keep the host; a stat value equal to it is replaced",
			origin:   "http://tower",
			data:     `{"items":[{"id":"tower","name":"tower","state":"running"}]}`,
			want:     `{"items":[{"id":"tower","name":"NAS","state":"running"}]}`,
			stat:     &integration.Stat{Value: "tower"},
			wantStat: &integration.Stat{Value: "NAS"},
		},
		{
			name:   "undecodable data is not sent",
			origin: "https://nas.lan",
			data:   `{`,
			want:   `{}`,
		},
		{
			name:   "the host inside text becomes the name; longer names stay",
			origin: "https://tower.lan",
			data:   `{"items":[{"title":"TOWER.lan:8080 is down. Ask tower.lan.","summary":"mytower.lan and tower.lan.example","url":"https://example.com/"}]}`,
			want:   `{"items":[{"title":"NAS is down. Ask NAS.","summary":"mytower.lan and tower.lan.example","url":"https://example.com/"}]}`,
		},
		{
			name:   "LAN addresses in text are masked, public ones stay",
			origin: "https://tower.example.com",
			data:   `{"items":[{"title":"Unable to reach qBittorrent (192.168.1.10:8080), 127.0.0.1 and 8.8.8.8"}]}`,
			want:   `{"items":[{"title":"Unable to reach qBittorrent (…), … and 8.8.8.8"}]}`,
		},
		{
			name:   "links to LAN hosts and to hosts that cannot be normalised go",
			origin: "https://tower.example.com",
			data:   `{"items":[{"title":"a","url":"http://192.168.1.10:8096/"},{"title":"b","url":"http://plex.local/"},{"title":"c","url":"http://tower./"},{"title":"d","url":"http://ｎａｓ.example.com/"},{"title":"e","url":"http://media/"},{"title":"f","url":"https://example.com/"},{"title":"g","url":"https://192.168.1/"},{"title":"h","url":"https://0xC0.0xA8.1.1/"},{"title":"i","url":"http://100.101.102.103:8989/"}]}`,
			want:   `{"items":[{"title":"a"},{"title":"b"},{"title":"c"},{"title":"d"},{"title":"e"},{"title":"f","url":"https://example.com/"},{"title":"g"},{"title":"h"},{"title":"i"}]}`,
		},
		{
			name:   "gauge and chart labels are text; numbers, holes and units stay",
			origin: "https://tower.example.com",
			data:   `{"items":[{"label":"tower.example.com disk","percent":82,"value":13.1,"unit":"GB"}],"series":[{"label":"192.168.1.10 load","unit":"%","points":[{"t":"2026-12-08T09:00:00Z","v":1.5},{"t":"2026-12-08T09:10:00Z","v":null}]}]}`,
			want:   `{"items":[{"label":"NAS disk","percent":82,"value":13.1,"unit":"GB"}],"series":[{"label":"… load","unit":"%","points":[{"t":"2026-12-08T09:00:00Z","v":1.5},{"t":"2026-12-08T09:10:00Z","v":null}]}]}`,
		},
		{
			name:   "entity states are text",
			origin: "https://ha.example.com",
			data:   `{"items":[{"id":"sensor.ip","name":"Local IP","state":"192.168.1.20"}]}`,
			want:   `{"items":[{"id":"sensor.ip","name":"Local IP","state":"…"}]}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := &integration.Value{Data: json.RawMessage(c.data), Stat: c.stat}
			before := string(in.Data)
			got := guestValue(in, c.origin, "NAS")
			assertJSONEqual(t, got.Data, c.want)
			if string(in.Data) != before {
				t.Errorf("input modified: %s", in.Data)
			}
			if c.wantStat != nil && (got.Stat == nil || *got.Stat != *c.wantStat) {
				t.Errorf("stat = %+v, want %+v", got.Stat, c.wantStat)
			}
			if c.stat != nil && c.stat.Label != "192.168.1.10" && c.stat.Value != "tower" {
				t.Errorf("input stat modified: %+v", c.stat)
			}
		})
	}
}

func assertJSONEqual(t *testing.T, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("got %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Errorf("got  %s\nwant %s", gb, wb)
	}
}

// linkFake answers fake.conn cards with one link to the connection's
// origin and one elsewhere.
type linkFake struct{ integrationtest.Counter }

func (linkFake) Fetch(_ context.Context, card integration.Card, _ integration.Env) (integration.Value, error) {
	data, err := json.Marshal(map[string]any{"items": []map[string]string{
		{"title": "own", "url": card.Connection.Origin + "/item"},
		{"title": "other", "url": "https://example.com/"},
	}})
	return integration.Value{Data: data}, err
}

// ADR 0050 (#87 = A): guests get values without links to the connection.
func TestValuesGuestLinks(t *testing.T) {
	serve := func(t *testing.T, gate Gate) http.Handler {
		reg, err := integration.NewRegistry(linkFake{})
		if err != nil {
			t.Fatal(err)
		}
		cat := integration.NewCatalog(reg)
		store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
		if err != nil {
			t.Fatal(err)
		}
		_, etag := store.Get()
		if _, _, err = store.Replace(etag, connDoc(t, false)); err != nil {
			t.Fatal(err)
		}
		sec := secrets.NewMemory()
		for id, origin := range map[string]string{"k1": "https://nas.lan", "k2": "http://other.lan:8096"} {
			if err := sec.Set(id, "fake", origin, false, "key-"+id); err != nil {
				t.Fatal(err)
			}
		}
		fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
		return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
	}
	// One server: the guest answer must not change the shared cached value
	// a signed-in caller gets next.
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	h := serve(t, gate)
	got := valuesOf(t, h)
	for _, id := range []string{"c1", "c3"} {
		if got[id].Value == nil {
			t.Fatalf("guest %s = %+v", id, got[id])
		}
		assertJSONEqual(t, got[id].Value.Data, `{"items":[{"title":"own"},{"title":"other","url":"https://example.com/"}]}`)
	}
	gate.deny = nil
	got = valuesOf(t, h)
	if got["c1"].Value == nil {
		t.Fatalf("signed in c1 = %+v", got["c1"])
	}
	assertJSONEqual(t, got["c1"].Value.Data, `{"items":[{"title":"own","url":"https://nas.lan/item"},{"title":"other","url":"https://example.com/"}]}`)
}
