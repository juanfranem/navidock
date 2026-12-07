package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestCustomCSS(t *testing.T) {
	tests := []struct {
		name string
		css  string
		want []Problem
	}{
		{"empty", "", nil},
		{"small", "body { color: red }", nil},
		{"at the limit", strings.Repeat("a", MaxCustomCSS), nil},
		{"over the limit", strings.Repeat("a", MaxCustomCSS+1), []Problem{{"settings.customCss", CodeTooLong}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := Document{Version: CurrentVersion, Settings: Settings{CustomCSS: tt.css}}
			if got := Validate(doc); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems %v, want %v", got, tt.want)
			}
		})
	}

	doc, err := Decode(strings.NewReader(`{"version":6,"settings":{"customCss":""},"boards":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := marshal(doc, integrationTypes{}); strings.Contains(string(body), "settings") {
		t.Errorf("empty CSS kept: %s", body)
	}
}

func TestStoreSettings(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings(); got != (Settings{}) {
		t.Fatalf("fresh store settings = %+v", got)
	}
	_, etag := s.Get()
	want := Settings{BlockRemoteIcons: true, CustomCSS: "a{}"}
	if _, _, err := s.Replace(etag, Document{Version: CurrentVersion, Settings: want}); err != nil {
		t.Fatal(err)
	}
	if got := s.Settings(); got != want {
		t.Fatalf("after Replace = %+v", got)
	}
	s, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings(); got != want {
		t.Fatalf("after reload = %+v", got)
	}
}
