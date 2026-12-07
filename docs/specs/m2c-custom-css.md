# M2c — Custom CSS 🔒

Decided by the maintainer in #20: **A + S2.1 + S2.2(a)**, recorded in [ADR 0011](../adr/0011-custom-css-and-theme-import.md). The options that were on the table are kept at the end of this file.

## Goal
Advanced users can paste their own CSS in edit mode to restyle the dashboard beyond the colour tokens of M2a, without weakening the CSP.

## Scope
- In: schema v6 `settings.customCss` (max 64 KiB), `GET /api/custom.css`, a `<link>` to it from the page, a safe mode (`?safe`), a per-request CSP that drops remote images when "load icons from other sites" is off, a "Custom CSS" dialog in edit mode, en/es strings.
- Out: live preview of unsaved CSS (it would need an inline `<style>`, which the CSP forbids on purpose; the CSS applies after Save), a CSS parser or content filter (S2.2(a)), remote stylesheets and theme files (M2d).

## Acceptance criteria
- [x] AC1 (Go): schema v6 adds optional `settings.customCss`; migration v5→v6 is a no-op (backup `config.v5.bak` by the existing loop); more than 65536 bytes → `too_long` at `settings.customCss`; empty CSS is left out of the stored file.
- [x] AC2 (Go): `GET`/`HEAD /api/custom.css` returns the stored CSS with `Content-Type: text/css; charset=utf-8`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-cache` and an ETag of the CSS; a matching `If-None-Match` → `304`; no CSS → `200` with an empty body; other methods → `405`.
- [x] AC3 (Go): the CSP is chosen per request: with `blockRemoteIcons` on, `img-src 'self' data:`; off, `img-src 'self' data: http: https:`; a saved change applies to the next response without a restart; every other directive is unchanged.
- [x] AC4 (Playwright): with saved custom CSS `body { background: rgb(1, 2, 3) }`, the page links `/api/custom.css` and the body background is `rgb(1, 2, 3)`; no CSP violation.
- [x] AC5 (Playwright): `/?safe` does not link the custom CSS, shows a translated "safe mode" notice, and edit mode still opens; the notice stays while navigating between boards.
- [x] AC6 (Playwright): edit mode has a "Custom CSS" button opening a dialog with a text area; Apply + Save applies the CSS; emptying it and saving removes the link and the `customCss` key; more than 64 KiB shows the translated `too_long` error and keeps the dialog open.
- [x] AC8 (Vitest + Playwright): a saved or imported change to "load icons from other sites" reloads the page once edit mode is closed, so its CSP matches; until then remote icons are not tried (letters), so the page never trips its own CSP.
- [x] AC7: all new strings exist in `en` and `es` (parity test); initial JS size reported in the PR.

## Design notes
- Go: `Settings.CustomCSS string \`json:"customCss,omitempty"\``; `MaxCustomCSS = 64 << 10` (bytes). `config.Store` keeps the parsed `Settings` of the stored document next to its bytes (`Store.Settings()`), so per-request work does not re-parse JSON.
- CSP: `contentSecurityPolicy` builds the two variants once (remote images allowed/blocked); `securityHeaders` picks one per request from `Store.Settings().BlockRemoteIcons`.
- `/api/custom.css` lives under `/api/` (same cross-origin protection, same 404 fallback) and is served from memory.
- Web: the layout adds `<svelte:head><link rel="stylesheet" href="/api/custom.css?v=<config etag>"></svelte:head>` when the **saved** document has `customCss` and safe mode is off. The `v` parameter changes on every save, so the browser refetches. Safe mode is read once from the URL at startup and lasts until the page is reloaded without `?safe`.
- The page keeps the CSP it was loaded with. `configState` records whether that policy allows remote images (first load) and flags `needsReload` when a save or import changes the setting; the layout reloads once edit mode is closed, and `LinkFace` shows letters while the page policy blocks remote images.
- Dialog: `CustomCssDialog.svelte` next to `ThemeDialog.svelte`, monospace `<textarea>`, hint that the CSS applies after Save and how to use `?safe`, size check mirrored from the server (`too_long`).

## Security considerations
- CSS never becomes JavaScript; no `<style>` element or constructable stylesheet is used; `style-src-elem 'self'` keeps blocking remote `@import`; `font-src 'self'` blocks remote fonts.
- Remote images via `url()` follow the same rule as icons: allowed unless "load icons from other sites" is off, then blocked by the per-request `img-src`.
- No content filtering (S2.2(a)): the CSP is the enforcement. Same trust level as the rest of the config until M3.

## Test strategy
- Go table tests for validation, the endpoint (headers, 304, methods) and both CSP variants through `server.New` after a `Replace`.
- Playwright with seeded configs: computed styles, `?safe`, dialog flow, size error.

## Options considered (S2, before the decision)
- **A. Same-origin stylesheet served by NaviDock** — chosen.
- **B. Inline injection** (`<style nonce>` or constructable stylesheets): per-request HTML rewriting, or silently outside the CSP.
- **C. No free-form CSS**: only tokens.
- **S2.1** per-request `img-src` — chosen. **S2.2** (a) size only — chosen; (b) text matching; (c) CSS parser.
