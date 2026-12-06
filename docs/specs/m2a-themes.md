# M2a — Light/dark themes & theme editor

## Goal
Users pick Auto / Light / Dark and change the dashboard colours for each scheme from a theme editor in edit mode, with a live preview; the theme is saved in the config and travels with export/import ([ADR 0009](../adr/0009-theme-model-and-tokens.md)).

## Scope
- In: schema v4 (`settings.theme`), strict server + client validation of token values, a static theme stylesheet with the defaults, applying mode and tokens at runtime, a "Theme" dialog in edit mode, en/es strings.
- Out (explicitly deferred): non-colour tokens (fonts, radius, spacing), built-in theme presets, theme files / themes from a URL (M2d 🔒), custom CSS (M2c 🔒), remembering the theme in `localStorage` to avoid the first-frame flash.

## Acceptance criteria
- [x] AC1 (Go): Schema v4 adds optional `settings.theme` `{mode?, light?, dark?}`; `migrate v3→v4` is a no-op; a v3 fixture loads, is rewritten as v4 and the old file is kept as `config.v3.bak`; a v1 export still imports; an empty theme (and empty palettes) is omitted from the canonical form.
- [x] AC2 (Go): `mode` other than `"light"`/`"dark"` → `invalid_format` at `settings.theme.mode`; palette keys outside `bg, fg, muted, border, cardBg, cardBgHover, iconBg, accent, accentFg, danger, ok` → `unknown_field`; a value not matching `^#[0-9a-fA-F]{6}$` → `invalid_format` at `settings.theme.<light|dark>.<key>` (cases include `red`, `#fff`, `#12345g`, `#123456;x:y`, `#123456}`, `url(x)`, `var(--x)`); an empty string means "default", like an omitted key.
- [x] AC3 (Go + Vitest): one shared table `web/src/lib/theme/testdata/cases.json` (like the link cases) is run by `internal/config` and by `validateTheme` in `#lib/theme/validate.js`; both report the same codes.
- [x] AC4 (Vitest): pure `themeStyle(theme)` returns `{ mode: 'light'|'dark'|undefined, vars: Record<string,string> }` with names `--nd-<scheme>-<kebab-token>`; `applyTheme(root, theme)` sets `data-theme` (or removes it for Auto), sets every var with `style.setProperty`, and removes vars set earlier that are no longer present (tested on a stand-in element recording the calls; Playwright covers the real DOM).
- [x] AC5 (Vitest): the default palettes in `#lib/theme/tokens.js` equal the `var()` fallbacks in `web/src/lib/theme/theme.css` (read from disk; Vitest returns `?raw` CSS empty), for both schemes, so the editor and the stylesheet cannot drift.
- [x] AC6 (Playwright): with a saved `mode: "dark"` and Chromium emulating `colorScheme: 'light'`, `body` has the dark default background; with no mode, the background follows the emulated scheme in both directions; a saved `light.accent: "#ff0000"` makes the Edit button background `rgb(255, 0, 0)` in light mode only. The run records no CSP violation (existing fixture).
- [x] AC7 (Playwright): edit mode has a "Theme" button opening a dialog with a mode choice (Auto / Light / Dark) and, per scheme, a colour input + "Default" reset for each token; changing a colour updates the page behind the dialog immediately (draft preview), Save persists it (reload keeps it), Cancel restores the previous theme.
- [x] AC8: all new strings exist in `en` and `es` (existing parity test); initial JS stays well under budget (report the gzip size in the PR).

## Design notes
- Go: `Settings.Theme Theme \`json:"theme,omitzero"\``; `Theme{Mode string; Light, Dark Palette}` with `omitzero`; `Palette` is a struct with one `string` field per token (`json:"cardBg,omitempty"` …), so strict decoding rejects unknown keys for free. Validation in `validate.go` with a `colorPattern` regex; `CurrentVersion = 4`, migration `3: func(*Document){}`.
- Web: `web/src/lib/theme/theme.css` (imported by `+layout.svelte`, emitted by Vite as a file → allowed by `style-src-elem 'self'`) replaces the `:root` block now in `+layout.svelte`:
  - `:root { color-scheme: light; --bg: var(--nd-light-bg, #f6f7f9); … }`
  - `:root[data-theme='dark'] { color-scheme: dark; --bg: var(--nd-dark-bg, #121418); … }`
  - `@media (prefers-color-scheme: dark) { :root:not([data-theme='light']) { …same as dark… } }`
- `+layout.svelte` runs `$effect(() => applyTheme(document.documentElement, (editMode.editor?.draft ?? configState.doc)?.settings?.theme))`.
- Theme dialog: new `ThemeDialog.svelte` next to `SettingsDialog.svelte`, opened from a "Theme" button beside "Dashboard settings"; `onapply` writes `draft.settings.theme` and deletes empty objects (same pattern as M1e). Live preview while the dialog is open: the dialog edits a local copy and publishes it in `themePreview` (`#lib/theme/preview.svelte.js`), which the layout applies before the draft theme; closing clears it, so the draft theme comes back.
- Existing tokens and their dark values are unchanged; `--row-h` stays a fixed constant.

## Security considerations
- Token values are restricted to 7-character hex colours on the server (authoritative) and client, so they can never carry CSS syntax, URLs or `var()` references — safe today (CSSOM) and if a later milestone writes them into CSS text.
- Tokens are applied through the CSSOM and a same-origin stylesheet: no `<style>` element, no CSP change. No outbound requests.

## Test strategy
- Go table tests for decode/validate/migrate with a `testdata/v3.json` fixture; shared JSON cases for Go/Vitest parity.
- Vitest with jsdom for `themeStyle`/`applyTheme`/`validateTheme` and the defaults drift check.
- Playwright: seed config through the existing helper, `page.emulateMedia({ colorScheme })`, read `getComputedStyle`.

## Risks / open questions
- One frame in the system scheme before the config arrives when a mode is forced (accepted, ADR 0009).
- `<input type="color">` cannot express "unset"; the per-token "Default" reset button covers it.
