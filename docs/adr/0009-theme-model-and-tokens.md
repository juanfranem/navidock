# 0009 — Theme data model, token validation and how tokens are applied

## Context
M2 adds light/dark themes and a theme editor. Colours already live in CSS custom properties on `:root` (`--bg`, `--fg`, `--card-bg`, … in `+layout.svelte`), with dark values under `@media (prefers-color-scheme: dark)`. We need: where user choices are stored, what values are allowed, and how they reach the page without weakening the CSP from M1e (`style-src 'self' 'unsafe-inline'; style-src-elem 'self'`).

CSP3 facts that constrain the design ([CSP3 §6.8](https://www.w3.org/TR/CSP3/#directive-fallback-list)):
- `style-src-elem` (`<style>`, `<link rel=stylesheet>`, `@import`) and `style-src-attr` (`style="…"`) both fall back to `style-src`. Ours: elements only from `'self'`, attributes allowed through `'unsafe-inline'`.
- Setting a property through the CSSOM (`element.style.setProperty`) is not a "style attribute" parse and is not blocked by browsers (the spec only ties `cssText`/`insertRule` to `'unsafe-eval'`, a note it marks as "needs to be better explained", and no browser enforces it).
- A runtime `<style>` element with user CSS would be blocked by `style-src-elem 'self'`.

## Options
### Storage
1. **`settings.theme` in the config document** (mode + one palette per colour scheme). Travels with export/import, saved with the existing draft/Save flow, validated by the server like everything else.
2. A separate `theme.json` file and endpoint. A second store, a second ETag, a second import path, for no gain.

### Allowed token values
1. **Strict hex colour `^#[0-9a-fA-F]{6}$`** per token, fixed allowlist of token names. Exactly what `<input type="color">` produces; cannot carry `;`, `}`, `url(`, `var(` or anything else, so tokens stay safe even if a later milestone writes them into CSS text.
2. Any CSS colour (`rgb()`, `hsl()`, names, `color-mix()`…). Needs a CSS colour parser on both sides to be safe; little value for a colour picker UI.
3. Free CSS values (sizes, fonts, shadows). That is custom CSS by another name and belongs to the 🔒 M2c decision.

### Applying tokens
1. **CSSOM on `<html>`**: the app sets `--nd-light-<token>` / `--nd-dark-<token>` with `style.setProperty` and a `data-theme` attribute for forced modes; a static stylesheet maps them onto the existing tokens with the built-in defaults as `var()` fallbacks. Not affected by the CSP; colour-scheme switching stays pure CSS.
2. A server-generated `/theme.css` linked from the page. Allowed by `'self'`, but adds an endpoint, cache-busting on every save, and string-building CSS on the server.
3. CSS `light-dark()` with `color-scheme`. Neater, but Baseline only since 2024 (Safari 17.5); wall tablets and old kiosk browsers are common in homelabs.

## Decision
Storage 1, values 1, applying 1. Schema **v4** (migration 3→4 is a no-op):

```json
"settings": {
  "theme": {
    "mode": "dark",
    "light": { "accent": "#2f6fed" },
    "dark":  { "bg": "#0b0d10", "accent": "#8ab4f8" }
  }
}
```

- `mode`: `"light"` or `"dark"`; omitted = follow the system (`prefers-color-scheme`).
- `light` / `dark`: optional palettes. Keys are exactly `bg, fg, muted, border, cardBg, cardBgHover, iconBg, accent, accentFg, danger, ok` (strict decoding rejects others); each value matches `^#[0-9a-fA-F]{6}$`, else `invalid_format` at `settings.theme.<scheme>.<key>`. Omitted = built-in default. Empty objects are omitted from the canonical form (`omitzero`).
- The default palettes live in one stylesheet (`web/src/lib/theme/theme.css`) as `var()` fallbacks, and in one TS table used by the editor to show defaults; a unit test keeps the two in sync.
- The theme follows the edit draft while editing (live preview), like `blockRemoteIcons`.

## Consequences
- No CSP change; the e2e CSP fixture proves it.
- Only colours are themable in M2a. Sizes, fonts and radius stay fixed unless M2c (custom CSS) is approved; no extra token types are added on speculation.
- Before the config is fetched the page uses the defaults for the system scheme, so a user with a forced mode may see one frame of the other scheme. Accepted; caching the theme in `localStorage` is a cheap later fix if it bothers anyone.
- Theme values are plain data, which keeps a future "theme file" (M2d) safe to import without CSS parsing.
