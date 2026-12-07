package config

import "regexp"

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
