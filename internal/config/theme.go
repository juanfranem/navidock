package config

import (
	"regexp"
	"slices"
)

// colorPattern is the only value a theme token may hold: a 6-digit hex
// colour, exactly what <input type="color"> produces. It can never carry CSS
// syntax, URLs or var() references (ADR 0009).
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Theme is the dashboard's colour scheme choice and colour overrides
// (ADR 0009). The zero value follows the system scheme with default colours.
type Theme struct {
	// Mode forces "light" or "dark"; empty follows the system.
	Mode  string  `json:"mode,omitempty"`
	Light Palette `json:"light,omitzero"`
	Dark  Palette `json:"dark,omitzero"`
	// Style is the shape of the interface, the same in both schemes (ADR 0057).
	Style Style `json:"style,omitzero"`
}

// Style picks one named look per aspect of the interface (ADR 0057). Every
// field is one of a fixed list of words, never CSS; empty means the default,
// the first word of its list in styleOptions.
type Style struct {
	Corners    string `json:"corners,omitempty"`
	Cards      string `json:"cards,omitempty"`
	Buttons    string `json:"buttons,omitempty"`
	Density    string `json:"density,omitempty"`
	Font       string `json:"font,omitempty"`
	Background string `json:"background,omitempty"`
}

// styleOptions lists the values of each Style field, the default first.
// web/src/lib/theme/tokens.ts mirrors it; testdata/cases.json checks both.
var styleOptions = map[string][]string{
	"corners":    {"rounded", "square", "round"},
	"cards":      {"flat", "outline", "raised", "glass"},
	"buttons":    {"solid", "outline", "soft"},
	"density":    {"normal", "compact", "roomy"},
	"font":       {"sans", "serif", "mono"},
	"background": {"plain", "gradient", "aurora", "dots"},
}

// UsesV3Words reports whether the style uses a word that only theme files of
// format version 3 may carry (glass, aurora, dots; ADR 0089).
func (s Style) UsesV3Words() bool {
	return s.Cards == "glass" || s.Background == "aurora" || s.Background == "dots"
}

// Palette overrides colour tokens for one scheme; empty means the default.
type Palette struct {
	Bg          string `json:"bg,omitempty"`
	Fg          string `json:"fg,omitempty"`
	Muted       string `json:"muted,omitempty"`
	Border      string `json:"border,omitempty"`
	CardBg      string `json:"cardBg,omitempty"`
	CardBgHover string `json:"cardBgHover,omitempty"`
	IconBg      string `json:"iconBg,omitempty"`
	Accent      string `json:"accent,omitempty"`
	AccentFg    string `json:"accentFg,omitempty"`
	Danger      string `json:"danger,omitempty"`
	Ok          string `json:"ok,omitempty"`
}

// ValidateTheme checks a theme on its own (an imported theme file, M2d);
// problem paths are relative to it, e.g. "light.bg".
func ValidateTheme(t Theme) []Problem {
	v := validator{}
	v.theme("", t)
	return v.problems
}

// theme checks t; prefix is its path followed by a dot, or "" at the top.
func (v *validator) theme(prefix string, t Theme) {
	if t.Mode != "" && t.Mode != "light" && t.Mode != "dark" {
		v.add(prefix+"mode", CodeInvalidFormat)
	}
	v.palette(prefix+"light", t.Light)
	v.palette(prefix+"dark", t.Dark)
	v.style(prefix+"style", t.Style)
}

func (v *validator) style(path string, s Style) {
	fields := []struct{ name, value string }{
		{"corners", s.Corners}, {"cards", s.Cards}, {"buttons", s.Buttons},
		{"density", s.Density}, {"font", s.Font}, {"background", s.Background},
	}
	for _, f := range fields {
		if f.value != "" && !slices.Contains(styleOptions[f.name], f.value) {
			v.add(path+"."+f.name, CodeInvalidFormat)
		}
	}
}

func (v *validator) palette(path string, p Palette) {
	tokens := []struct{ name, value string }{
		{"bg", p.Bg}, {"fg", p.Fg}, {"muted", p.Muted}, {"border", p.Border},
		{"cardBg", p.CardBg}, {"cardBgHover", p.CardBgHover}, {"iconBg", p.IconBg},
		{"accent", p.Accent}, {"accentFg", p.AccentFg}, {"danger", p.Danger}, {"ok", p.Ok},
	}
	for _, t := range tokens {
		if t.value != "" && !colorPattern.MatchString(t.value) {
			v.add(path+"."+t.name, CodeInvalidFormat)
		}
	}
}
