package server

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
)

// TestBundledThemes checks every theme published in themes/ the way the
// import does, and that each one is complete, readable and documented.
func TestBundledThemes(t *testing.T) {
	files, err := filepath.Glob("../../themes/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no theme files found: %v", err)
	}
	docs, err := os.ReadFile("../../docs/user/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(data) > maxThemeFile {
				t.Fatalf("%d bytes, over the import limit", len(data))
			}
			var file themeFile
			if err := config.DecodeStrict(data, &file); err != nil {
				t.Fatal(err)
			}
			if !file.supported() {
				t.Fatal("navidockTheme must be 1, or 2 with a style")
			}
			if problems := config.ValidateTheme(file.Theme); len(problems) > 0 {
				t.Fatalf("invalid theme: %v", problems)
			}

			// A bundled theme changes the shape of the interface, not only
			// its colours (ADR 0057).
			if file.Style == (config.Style{}) {
				t.Error("style is not set")
			}

			// It forces its scheme and sets every colour of it, so it looks
			// the same on every device.
			var p config.Palette
			switch file.Mode {
			case "light":
				p = file.Light
			case "dark":
				p = file.Dark
			default:
				t.Fatal("mode must be light or dark")
			}
			colours := map[string]string{
				"bg": p.Bg, "fg": p.Fg, "muted": p.Muted, "border": p.Border,
				"cardBg": p.CardBg, "cardBgHover": p.CardBgHover, "iconBg": p.IconBg,
				"accent": p.Accent, "accentFg": p.AccentFg, "danger": p.Danger, "ok": p.Ok,
			}
			for token, value := range colours {
				if value == "" {
					t.Errorf("%s is not set", token)
				}
			}
			if t.Failed() {
				return
			}

			// WCAG AA for text (4.5:1) of the theme's own colour pairs. White
			// text on danger buttons is product CSS and is not covered here.
			pairs := [][2]string{
				{"fg", "bg"}, {"fg", "cardBg"}, {"fg", "cardBgHover"}, {"fg", "iconBg"},
				{"muted", "bg"}, {"muted", "cardBg"}, {"muted", "cardBgHover"},
				{"accent", "bg"}, {"accent", "cardBg"}, {"accentFg", "accent"},
				{"danger", "bg"}, {"danger", "cardBg"},
			}
			for _, pair := range pairs {
				if c := contrast(colours[pair[0]], colours[pair[1]]); c < 4.5 {
					t.Errorf("%s on %s: contrast %.2f, want at least 4.5", pair[0], pair[1], c)
				}
			}

			for _, want := range []string{"themes/" + name + ".json", "images/theme-" + name + ".png"} {
				if !strings.Contains(string(docs), want) {
					t.Errorf("docs/user/themes.md does not mention %s", want)
				}
			}
		})
	}
}

// contrast is the WCAG 2 contrast ratio of two #rrggbb colours.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	channel := func(s string) float64 {
		n, _ := strconv.ParseUint(s, 16, 8)
		c := float64(n) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(hex[1:3]) + 0.7152*channel(hex[3:5]) + 0.0722*channel(hex[5:7])
}
