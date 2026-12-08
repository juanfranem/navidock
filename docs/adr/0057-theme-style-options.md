# 0057 — Theme style options

Status: accepted. Extends [0009](0009-theme-model-and-tokens.md) (theme model) and keeps the rule of [0011](0011-custom-css-and-theme-import.md): an imported theme never carries CSS.

## Context
A theme could only change colours, so every theme looked like the same interface repainted. The maintainer asked for themes that also change the shape of the interface: cards, buttons, corners, type. Custom CSS can already do that, but it is not part of a theme file, it targets class names that are not a stable interface, and a theme downloaded from the internet must not be able to carry it (0011).

## Decision
A theme gets an optional `style` object with six options. Each one holds a word from a fixed list; the first word is the default and is stored as nothing.

| Option | Values | Changes |
|---|---|---|
| `corners` | `rounded`, `square`, `round` | the corner radius of cards, dialogs, buttons and fields |
| `cards` | `flat`, `outline`, `raised` | a border or a shadow around cards |
| `buttons` | `solid`, `outline`, `soft` | how accent buttons and the current board are filled |
| `density` | `normal`, `compact`, `roomy` | the space between cards and sections; `roomy` also makes rows taller |
| `font` | `sans`, `serif`, `mono` | the font family, always from the visitor's device |
| `background` | `plain`, `gradient` | the page background: the `bg` colour, or a gradient from `bg` towards `accent` |

- **Words, not values.** The server and the interface accept only the listed words (`styleOptions` in `internal/config/theme.go`, mirrored by `STYLE_OPTIONS` in `web/src/lib/theme/tokens.ts`, both run the same `cases.json`). What a word looks like lives in `theme.css`. A theme file therefore still cannot inject CSS, a URL or a font from another site, and the look of a word can be tuned in a release without touching saved themes.
- **Applied as attributes.** `applyTheme` sets `data-nd-<option>="<word>"` on `<html>`; `theme.css` maps each to custom properties (`--radius-*`, `--card-shadow`, `--btn-*`, `--gap`, `--gap-lg`, `--row-h`, `--font`, `--page-bg`) that the components use instead of fixed values. No `<style>` element is created, so the Content-Security-Policy is unchanged.
- **One style for both schemes.** Shape does not depend on light or dark, and one set keeps the dialog short.
- **The defaults draw exactly what was drawn before**: the documentation screenshots of the default theme did not change by a pixel.
- **Config schema v10** adds `settings.theme.style`; every v9 document is a valid v10 document.
- **Theme file version 2.** A file with `style` states `"navidockTheme": 2`. Version 1 files stay valid and may not carry `style`, so a NaviDock that only knows version 1 refuses a styled file because of its version instead of reporting a confusing unknown key.

## Alternatives
- **CSS inside theme files**: reopens 0011 (third-party CSS can hide or imitate parts of the interface and load images from other sites) and ties themes to class names.
- **A theme file plus a CSS file to paste into Custom CSS**: two steps for the user, and the CSS breaks when class names change.
- **Free values** (a radius in pixels, a font name): more freedom, but each one needs its own validation and sanitising, and themes could produce broken layouts. Words can be added later; free values are hard to take back.

## Consequences
- Components must use the style custom properties for corners, card shadows, accent buttons, grid gaps and the font. A fixed `border-radius` in a new component will ignore the theme.
- Adding a word or an option is a schema change: both lists, `cases.json`, `theme.css`, the dialog's translations and the themes guide.
- `compact` keeps the row height: shorter rows clipped the content of cards laid out for the default height.
