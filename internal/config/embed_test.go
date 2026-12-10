package config

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestEmbedOrigin(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"https://Grafana.LAN:3000/d/x?y=1#z", "https://grafana.lan:3000", true},
		{"HTTP://10.0.0.5/", "http://10.0.0.5", true},
		{"http://[fd00::1]:8080/s", "http://[fd00::1]:8080", true},
		{"https://a.lan", "https://a.lan", true},
		{"ftp://a.lan/", "", false},
		{"https://u:p@a.lan/", "", false},
		{"https://a.lan;img-src */", "", false},
		{"https://a.lan\\@b.lan/", "", false},
		{"https://exämple.lan/", "", false},
		{"//a.lan/", "", false},
	}
	for _, tt := range tests {
		got, ok := EmbedOrigin(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%q: got %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestEmbedFramesAreDistinctAndPublicIfAnyIs(t *testing.T) {
	card := func(typ, opts string) Card { return Card{ID: "c", Type: typ, Options: json.RawMessage(opts)} }
	doc := Document{Boards: []Board{{Sections: []Section{{Cards: []Card{
		card("embed", `{"url":"https://a.lan/one"}`),
		card("link", `{"url":"https://other.lan/"}`),
		card("embed", `{"url":"https://B.lan/"}`),
		card("embed", `{"url":"https://a.lan/two","public":true}`),
		card("embed", `{"url":"javascript:1"}`),
	}}}}}}
	want := []EmbedFrame{{"https://a.lan", true}, {"https://b.lan", false}}
	if got := embedFrames(doc); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
