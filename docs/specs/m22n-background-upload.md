# M22n — Background picture upload in Settings → Appearance

## Goal
A signed-in user uploads a PNG, JPEG or WebP picture in Settings → Appearance and it is shown behind every board for everyone who can see the dashboard; they can replace or remove it. Nothing is loaded from another site.

## Scope
- In: `internal/background` (store and checks), `PUT`/`GET`/`HEAD`/`DELETE /api/background`, the `X-NaviDock-Background` header on `GET /api/config`, painting the picture through `--page-bg`, the upload/replace/remove control on the Appearance panel (en + es), user docs (themes guide, backup table, API notes).
- Out (explicitly deferred): several pictures or one per board, a picture per colour scheme, cropping/position/blur/dim controls (Custom CSS can override `--page-bg`), moving the picture in the config export or theme files, a remote address for the picture (refused by #206).

## Acceptance criteria
- [x] AC1 (Go, `internal/background`): table test over fixtures in `internal/background/testdata/` (tiny PNG, JPEG, WebP lossy VP8, lossless VP8L and extended VP8X; a GIF; an SVG; HTML renamed `.png`; a truncated PNG; a PNG and a WebP whose headers declare 9000 × 10 and 8000 × 5000): the three image types are accepted with their sniffed type and version (16 hex of SHA-256); GIF, SVG, HTML and unreadable headers give `unsupported_image`; a side over 8192 px or more than 7680 × 4320 pixels gives `image_too_large`. A fuzz test of the WebP header reader never panics.
- [x] AC2 (Go, store): `Put` writes `<data>/background` through `atomicfile` and replaces an earlier one; `Delete` removes it and is a no-op when there is none; `Open` on a directory with a valid file restores `{contentType, version}`, and with an invalid file (or none) reports no picture without an error.
- [x] AC3 (Go, `internal/server`): `PUT /api/background` with a valid body returns 200 `{"version": …}` whatever the request `Content-Type` says; a body over 5 MiB gives 413 `too_large`, a wrong type 415 `unsupported_image`, too many pixels 422 `image_too_large`; `DELETE` returns 204 (with or without a picture); other methods 405 with `Allow`.
- [x] AC4 (Go, access): with a fake gate, `PUT` and `DELETE` without write access give 401/403 and leave the file unchanged; `GET` follows read access (allowed to a guest when guest access is on, refused when it is off); a cross-site `PUT` (`Sec-Fetch-Site: cross-site`) is refused by the CSRF guard. The route-table test lists `/api/background` as class `method`.
- [x] AC5 (Go, serving): `GET` with a picture returns the bytes with the stored `Content-Type`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'`, `Content-Disposition: inline`, `Cross-Origin-Resource-Policy: same-origin`, `Cache-Control: private, no-cache`, `ETag`, and 304 on a matching `If-None-Match`; without a picture it returns 404.
- [ ] AC6 (Go, announcing): `GET` and `HEAD /api/config` carry `X-NaviDock-Background: <version>` when a picture is stored, on the full and the redacted copy, and no such header when there is none; the config document and `config.CurrentVersion` are unchanged.
- [ ] AC7 (Vitest): `api/background.ts` (`uploadBackground`, `deleteBackground`, never throw, map 413/415/422 to error keys) and the config loader keep the header only when it matches `^[0-9a-f]{16}$`; a pure `pictureStyle(version, safe)` returns the `--page-picture` value and `data-nd-picture`, or nothing for no version, a bad version or `?safe`.
- [ ] AC8 (Playwright, `background.e2e.ts`): on Settings → Appearance, uploading `web/e2e/fixtures/background.png` shows a preview and the page background uses `/api/background?v=…` without pressing Save; a reload and a guest visit (guest access on) still show it; **Replace** with another file changes the `v`; **Remove** goes back to the theme's background word; an `.svg` and an over-size file show the localized error and change nothing. A fresh install loads the board with no request to `/api/background` and no console error.
- [ ] AC9 (Playwright/Vitest): the control is only on the Appearance panel, which guests never reach (ADR 0088); while a picture is set the Background word field shows the hint that the picture replaces it; every new string exists in `en` and `es` (the i18n key test passes).
- [ ] AC10: initial JS (gzip) is reported in the PR and grows by at most 1 kB (the upload code lives in the lazy settings chunk; only `pictureStyle` and the header read are in the layout); idle RAM is reported with a 5 MiB picture stored and does not grow by more than 1 MB (the bytes are not kept in memory).

## Design notes
Decision: [ADR 0091](../adr/0091-background-picture.md) (storage, checks, one route, header, painting).
- Server: `internal/background` (`Store` with `Open(dataDir)`, `Put([]byte) (Info, error)`, `Delete()`, `Current() (Info, bool)`, `Path()`; `Check([]byte) (Info, error)` with the error codes as constants; `webpSize([]byte)`). `server.Options` gains `Background *background.Store` (nil: no header and the route answers 404, for tests that do not care; `main` always sets it); `cmd/navidock/main.go` opens it from `-data`. Handler in `internal/server/background.go`; the header is set in `configHandler` before `writeConfig`.
- Limits: `MaxBytes = 5 << 20`, `MaxSide = 8192`, `MaxPixels = 7680 * 4320`. Only `image.DecodeConfig` (with `image/png` and `image/jpeg` imported for their side effect) and our WebP header reader run; pixels are never decoded on the server.
- UI: `web/src/lib/api/background.ts`; `configState` gains `background?: string` from the header (`web/src/lib/api/config.ts`); `+layout.svelte` applies `pictureStyle` (in `web/src/lib/theme/picture.ts`) to `document.documentElement` next to the theme attributes; `theme.css` gains the `[data-nd-picture]` rule after the background words.
- Appearance panel: a "Background picture" fieldset under Style: a small preview (the same URL), **Upload** (an `<input type="file" accept="image/png,image/jpeg,image/webp">` behind a button) that becomes **Replace**, **Remove**, a line saying the picture is saved at once (not by Save), the limits (PNG, JPEG or WebP, up to 5 MB and 8K) and a status/error line with `role="status"`. Busy state disables the buttons while a request runs.
- Error codes → i18n keys: `too_large` → `background.error.tooLarge`, `unsupported_image` → `background.error.type`, `image_too_large` → `background.error.pixels`, anything else → `background.error.generic`.
- Docs: `docs/user/themes.md` (a "Background picture" section, with how Custom CSS can darken or move it via `--page-bg`), `docs/user/troubleshooting.md` backup table (`background` row: the picture, not secret), the export section (the picture is not in the export), API notes (`X-NaviDock-Background` next to `X-NaviDock-Redacted`). Screenshot: add `background-picture.png` (Appearance panel with a picture set, glass cards) from a canned fixture picture in `web/screenshots/`.
- No schema bump: `config.CurrentVersion` and `SCHEMA_VERSION` in `web/e2e/helpers.ts` stay as they are.

## Tests
- Go: `internal/background/background_test.go` (AC1, AC2, table-driven, fixtures generated once with `image/png`/`image/jpeg` encoders and handcrafted WebP headers from the RIFF spec, checked in under `testdata/`), `FuzzWebPSize`; `internal/server/background_test.go` (AC3–AC5 with `httptest` and a fake gate); `config_test.go` (AC6). All run with `-race`.
- Vitest: `background.spec.ts`, `config.spec.ts` (header), `picture.spec.ts` (AC7).
- Playwright: `web/e2e/background.e2e.ts` with fixtures `background.png`, `background-2.jpg`, `background.svg` and an over-size file created in the test from a buffer (AC8, AC9).

## Verification
- **ui-verifier**: Appearance panel with no picture, while uploading, with a picture, and with each error; dashboard with a picture under each card style (flat, outline, raised, glass) in light and dark, at desktop, tablet and mobile width; the Background word hint; keyboard path to Upload/Replace/Remove and visible focus; `?safe` shows no picture; no console errors on a fresh install.
- **security-reviewer must run** (trigger: file upload, user-supplied bytes served back, new write route, own binary parser). Points to check: sniffing ignores the client type and name; size and pixel limits before any write; the WebP reader is bounds-checked and fuzzed; served headers (`nosniff`, `default-src 'none'`, CORP, inline); write class on `PUT`/`DELETE`, CSRF guard; no path built from user input (the file name is fixed); the `v` value from the header is validated before it goes into a CSS `url()`.

## Security considerations
Decided by the maintainer on [#206](https://github.com/juanfranem/navidock/issues/206) (answer B, see [M22b spec](m22b-style.md#security-decisions)): admin upload, stored in the data directory, same origin, PNG/JPEG/WebP sniffed from the bytes, size limit, no remote address, no CSP change. This spec only fills in the details within that decision (limits, headers, route class); nothing is open.
- Only write-class requests change the picture; NaviDock has no role below a signed-in user, so "admin" is the write class of ADR 0012.
- The fixed file name means no path traversal; `atomicfile` means a failed write never leaves half a picture.
- The picture is visible to whoever can see the dashboard, guests included when guest access is on; the Appearance panel says so.

## Risks / open questions
- `background-attachment: fixed` is ignored on iOS Safari; the picture scrolls there. Accepted.
- A busy photo can make plain text hard to read; glass cards and Custom CSS (`--page-bg` with a dark overlay) are the answer, documented in the themes guide.
- An `.avif` or `.heic` from a phone is refused; the error says which types work.
