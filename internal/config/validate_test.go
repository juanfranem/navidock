package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func link(label, url string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"label": label, "url": url})
	return b
}

func validDoc() Document {
	return Document{
		Version: CurrentVersion,
		Boards: []Board{{
			ID: "b1", Slug: "home", Title: "Home",
			Sections: []Section{{
				ID: "s1", Title: "Media", Span: 1,
				Cards: []Card{{ID: "c1", Type: "link", W: 1, H: 1, Options: link("Jellyfin", "https://jellyfin.home.lan")}},
			}},
		}},
	}
}

func hasProblem(ps []Problem, path, code string) bool {
	for _, p := range ps {
		if p.Path == path && p.Code == code {
			return true
		}
	}
	return false
}

func TestValidate(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name     string
		mutate   func(d *Document)
		path     string
		code     string
		wantNone bool
	}{
		{name: "valid", mutate: func(*Document) {}, wantNone: true},
		{name: "empty boards ok", mutate: func(d *Document) { d.Boards = nil }, wantNone: true},
		{name: "empty section title ok", mutate: func(d *Document) { d.Boards[0].Sections[0].Title = "" }, wantNone: true},
		{name: "version", mutate: func(d *Document) { d.Version = CurrentVersion + 1 }, path: "version", code: CodeUnsupportedVersion},
		{name: "board id format", mutate: func(d *Document) { d.Boards[0].ID = "b 1" }, path: "boards[0].id", code: CodeInvalidFormat},
		{name: "board id required", mutate: func(d *Document) { d.Boards[0].ID = "" }, path: "boards[0].id", code: CodeInvalidFormat},
		{name: "id too long", mutate: func(d *Document) { d.Boards[0].ID = long(33) }, path: "boards[0].id", code: CodeInvalidFormat},
		{name: "duplicate id across levels", mutate: func(d *Document) { d.Boards[0].Sections[0].ID = "b1" }, path: "boards[0].sections[0].id", code: CodeDuplicate},
		{name: "slug format", mutate: func(d *Document) { d.Boards[0].Slug = "Home Page" }, path: "boards[0].slug", code: CodeInvalidFormat},
		{name: "slug too long", mutate: func(d *Document) { d.Boards[0].Slug = long(41) }, path: "boards[0].slug", code: CodeInvalidFormat},
		{name: "duplicate slug", mutate: func(d *Document) {
			d.Boards = append(d.Boards, Board{ID: "b2", Slug: "home", Title: "Other"})
		}, path: "boards[1].slug", code: CodeDuplicate},
		{name: "board title required", mutate: func(d *Document) { d.Boards[0].Title = "" }, path: "boards[0].title", code: CodeRequired},
		{name: "board title too long", mutate: func(d *Document) { d.Boards[0].Title = long(101) }, path: "boards[0].title", code: CodeTooLong},
		{name: "section title too long", mutate: func(d *Document) { d.Boards[0].Sections[0].Title = long(101) }, path: "boards[0].sections[0].title", code: CodeTooLong},
		{name: "span low", mutate: func(d *Document) { d.Boards[0].Sections[0].Span = 0 }, path: "boards[0].sections[0].span", code: CodeOutOfRange},
		{name: "span high", mutate: func(d *Document) { d.Boards[0].Sections[0].Span = 5 }, path: "boards[0].sections[0].span", code: CodeOutOfRange},
		{name: "card w", mutate: func(d *Document) { d.Boards[0].Sections[0].Cards[0].W = 5 }, path: "boards[0].sections[0].cards[0].w", code: CodeOutOfRange},
		{name: "card h", mutate: func(d *Document) { d.Boards[0].Sections[0].Cards[0].H = 0 }, path: "boards[0].sections[0].cards[0].h", code: CodeOutOfRange},
		{name: "unknown card type", mutate: func(d *Document) { d.Boards[0].Sections[0].Cards[0].Type = "weather" }, path: "boards[0].sections[0].cards[0].type", code: CodeUnknownType},
		{name: "too many boards", mutate: func(d *Document) {
			for i := range MaxBoards {
				d.Boards = append(d.Boards, Board{ID: fmt.Sprintf("x%d", i), Slug: fmt.Sprintf("s%d", i), Title: "T"})
			}
		}, path: "boards", code: CodeTooMany},
		{name: "too many sections", mutate: func(d *Document) {
			for i := range MaxSections {
				d.Boards[0].Sections = append(d.Boards[0].Sections, Section{ID: fmt.Sprintf("x%d", i), Span: 1})
			}
		}, path: "boards[0].sections", code: CodeTooMany},
		{name: "too many cards", mutate: func(d *Document) {
			s := &d.Boards[0].Sections[0]
			for i := range MaxCards {
				s.Cards = append(s.Cards, Card{ID: fmt.Sprintf("x%d", i), Type: "link", W: 1, H: 1, Options: link("L", "https://l.lan")})
			}
		}, path: "boards[0].sections[0].cards", code: CodeTooMany},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := validDoc()
			tt.mutate(&d)
			got := Validate(d)
			if tt.wantNone {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %v", got)
				}
				return
			}
			if !hasProblem(got, tt.path, tt.code) {
				t.Fatalf("want %s %s, got %v", tt.path, tt.code, got)
			}
		})
	}
}

func TestValidateLinkOptions(t *testing.T) {
	const p = "boards[0].sections[0].cards[0].options"
	a := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name     string
		options  string
		path     string
		code     string
		wantNone bool
	}{
		{name: "valid with icon url and newTab", options: `{"label":"J","url":"http://10.0.0.2:8096/web","icon":"https://cdn.example/j.svg","newTab":true}`, wantNone: true},
		{name: "valid emoji icon", options: `{"label":"J","url":"https://j.lan","icon":"🎬"}`, wantNone: true},
		{name: "missing options", options: ``, path: p + ".label", code: CodeRequired},
		{name: "label required", options: `{"url":"https://j.lan"}`, path: p + ".label", code: CodeRequired},
		{name: "label too long", options: `{"label":"` + a(101) + `","url":"https://j.lan"}`, path: p + ".label", code: CodeTooLong},
		{name: "url required", options: `{"label":"J"}`, path: p + ".url", code: CodeRequired},
		{name: "javascript url", options: `{"label":"J","url":"javascript:alert(1)"}`, path: p + ".url", code: CodeInvalidURL},
		{name: "data url", options: `{"label":"J","url":"data:text/html,hi"}`, path: p + ".url", code: CodeInvalidURL},
		{name: "relative url", options: `{"label":"J","url":"/admin"}`, path: p + ".url", code: CodeInvalidURL},
		{name: "schemeless url", options: `{"label":"J","url":"jellyfin.lan"}`, path: p + ".url", code: CodeInvalidURL},
		{name: "no host", options: `{"label":"J","url":"http://"}`, path: p + ".url", code: CodeInvalidURL},
		{name: "url too long", options: `{"label":"J","url":"https://j.lan/` + a(2048) + `"}`, path: p + ".url", code: CodeTooLong},
		{name: "icon text too long", options: `{"label":"J","url":"https://j.lan","icon":"` + a(33) + `"}`, path: p + ".icon", code: CodeTooLong},
		{name: "icon url too long", options: `{"label":"J","url":"https://j.lan","icon":"https://c/` + a(2048) + `"}`, path: p + ".icon", code: CodeTooLong},
		{name: "javascript icon", options: `{"label":"J","url":"https://j.lan","icon":"javascript:alert(1)"}`, path: p + ".icon", code: CodeInvalidURL},
		{name: "data icon", options: `{"label":"J","url":"https://j.lan","icon":"data:image/png,x"}`, path: p + ".icon", code: CodeInvalidURL},
		{name: "uppercase scheme icon is a url", options: `{"label":"J","url":"https://j.lan","icon":"HTTPS://cdn.example/j.svg"}`, wantNone: true},
		{name: "uppercase scheme link url", options: `{"label":"J","url":"HTTP://j.lan"}`, wantNone: true},
		{name: "unknown option", options: `{"label":"J","url":"https://j.lan","colour":"red"}`, path: p, code: CodeUnknownField},
		{name: "wrong type", options: `{"label":1,"url":"https://j.lan"}`, path: p, code: CodeInvalidFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := validDoc()
			d.Boards[0].Sections[0].Cards[0].Options = json.RawMessage(tt.options)
			got := Validate(d)
			if tt.wantNone {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %v", got)
				}
				return
			}
			if !hasProblem(got, tt.path, tt.code) {
				t.Fatalf("want %s %s, got %v", tt.path, tt.code, got)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name, in string
		code     string
	}{
		{"valid", `{"version":1,"boards":[]}`, ""},
		{"invalid json", `{"version":1,`, CodeInvalidJSON},
		{"trailing data", `{"version":1,"boards":[]} {}`, CodeInvalidJSON},
		{"unknown top-level field", `{"version":1,"boards":[],"theme":"dark"}`, CodeUnknownField},
		{"unknown nested field", `{"version":1,"boards":[{"id":"b","slug":"b","title":"B","sections":[],"icon":"x"}]}`, CodeUnknownField},
		{"newer version reported before unknown fields", `{"version":99,"boards":[],"newThing":true}`, CodeUnsupportedVersion},
		{"missing version", `{"boards":[]}`, CodeUnsupportedVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(strings.NewReader(tt.in))
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				return
			}
			var de *DecodeError
			if !errors.As(err, &de) || de.Code != tt.code {
				t.Fatalf("err = %v, want code %s", err, tt.code)
			}
			if de.Code == CodeUnknownField && de.Field == "" {
				t.Fatalf("unknown field name missing: %v", err)
			}
		})
	}
}
