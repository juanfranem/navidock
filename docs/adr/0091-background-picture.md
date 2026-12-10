# 0091 — Background picture: one uploaded file in the data directory, announced by a config response header

Status: proposed (M22n).

## Context
Users want a photo behind the dashboard ([#206](https://github.com/juanfranem/navidock/issues/206)). The maintainer chose **upload** (answer B, recorded in [the M22b spec](../specs/m22b-style.md#security-decisions)): an admin uploads the picture, it is stored in the data directory and served from the same origin; PNG, JPEG or WebP only, sniffed from the bytes; a size limit; no remote address; no CSP change (`img-src` already has `'self'`). That decision is not reopened here. What is left: how the file is stored and served, how the UI learns that a picture exists and when it changed, how it mixes with the theme's background word ([ADR 0089](0089-style-refresh.md)), and the limits.

Constraints: standard library only (no `golang.org/x/image`), idle RAM < 50 MB, and the e2e and ui-verifier checks fail on console errors, so a page without a picture must not request one and get a 404.

## Options

### Q1. Where the "a picture exists, version X" fact lives
1. **A field in `settings`** (`settings.background.picture: "<hash>"`), written by the UI after the upload. A client-writable value that must match a file it does not control; needs a schema bump; travels in exports and theme files, which must never carry it; can drift from the file (restore an old `config.json`, delete the file by hand).
2. **A separate `GET /api/background/info`** returning `{version}` or 204. Server-owned, but one more request on every page load for every visitor.
3. **A response header on `GET /api/config`**, `X-NaviDock-Background: <version>`, set when a picture is stored. Server-owned, no extra request, no schema change. There is a precedent: `X-NaviDock-Redacted` on the same response. `/api/config` is fetched with `cache: 'no-store'` and served `no-store`, so the header is never stale.

### Q2. Upload format
1. **`multipart/form-data`.** Familiar for forms, but needs `ParseMultipartForm` (temp files, extra limits) for one file.
2. **Raw body `PUT /api/background`** (`fetch(url, {method: 'PUT', body: file})`). One `http.MaxBytesReader`, one byte slice to sniff. The request's `Content-Type` is ignored.

### Q3. Picture versus the background word
1. **Layer the picture under the word's gradients.** The aurora or dots would paint over the photo; rarely wanted.
2. **The picture replaces the word while it exists**; the word stays saved and comes back when the picture is deleted. Custom CSS can still override `--page-bg`.

### Q4. Saved with the draft or at once
1. **Part of the settings draft**, stored on Save. The file would have to wait in the browser or in a server-side staging slot until Save, and Cancel would have to clean it up.
2. **Stored at once** by its own request, like connection secrets (ADR 0023). Not part of undo or Cancel. The panel says so next to the control.

## Decision
Q1 = 3, Q2 = 2, Q3 = 2, Q4 = 2.

**Storage.** A small package `internal/background` keeps one file, `<data>/background` (no extension; mode as `atomicfile` writes it), written with `atomicfile.WriteFile`. `Open(dataDir)` reads it once at start, checks it with the same rules as an upload, and keeps only `{contentType, version, modTime}` in memory (`version` = first 16 hex characters of the SHA-256 of the bytes). A file that fails the check is ignored with a warning in the log (not deleted), so a hand-edited data directory never stops NaviDock. The bytes are not kept in memory between requests. A `GET` whose `If-None-Match` matches gets 304 without touching the file; otherwise `Store.Read` reads the bytes (at most 5 MiB) and their info together under the store's lock, closes the file, and `http.ServeContent` sends them. Reading instead of streaming keeps the type and version paired with the bytes during a replace, and on Windows an open file would make a replace or remove fail while a slow client downloads.

**Checks** (in this order; the server never decodes pixels):
- size: at most **5 MiB** (`MaxBytes = 5 << 20`), through `http.MaxBytesReader` → 413 `too_large`;
- type: `http.DetectContentType` on the bytes must be `image/png`, `image/jpeg` or `image/webp` → otherwise 415 `unsupported_image`;
- dimensions: PNG and JPEG through `image.DecodeConfig` (with `image/png` and `image/jpeg` registered), WebP by reading the canvas size from the RIFF header (`VP8` with its trailing space, `VP8L` or `VP8X` chunk; about 40 lines, the standard library has no WebP decoder). A header that cannot be read → 415 `unsupported_image`; each side at most **8192 px** and width × height at most **7680 × 4320** (8K, 33.2 MP) → 422 `image_too_large`. This protects the viewers' browsers (a 33 MP picture decodes to about 130 MB) from a picture that is small on disk and huge in pixels.

**HTTP.** One route, `t.protected("/api/background", …)`: `GET`/`HEAD` are read class (whoever can see the dashboard, guests included when guest access is on), `PUT` and `DELETE` are write class (signed-in users; NaviDock has no lower role, so they are the admins), and the global cross-origin protection already refuses cross-site writes.
- `PUT` → 200 `{"version": "<16 hex>"}`; replaces any earlier picture.
- `DELETE` → 204, also when there is none.
- `GET`/`HEAD` → 404 `not_found` when there is none; otherwise the bytes with `Content-Type` from the stored sniff, `X-Content-Type-Options: nosniff`, `Content-Disposition: inline`, `Content-Security-Policy: default-src 'none'` (as `images.go` does), `Cross-Origin-Resource-Policy: same-origin`, `Cache-Control: private, no-cache` and `ETag: "<version>"`.
- Other methods → 405 with `Allow: GET, HEAD, PUT, DELETE`.

**Announcing.** `GET`/`HEAD /api/config` sets `X-NaviDock-Background: <version>` when a picture is stored, on both the full and the redacted (guest) copy. The UI keeps it next to the config's ETag and, when present and matching `^[0-9a-f]{16}$`, sets `--page-picture: url("/api/background?v=<version>")` on `<html>` with `style.setProperty` and the attribute `data-nd-picture`. The `v` parameter only busts the browser cache; the server ignores it. After its own `PUT`/`DELETE` the UI updates that state from the response at once; other open tabs see the change on their next config load.

**Painting.** `theme.css`, after the background-word rules: `:root:where([data-nd-picture]) { --page-bg: var(--page-picture) center / cover no-repeat fixed, var(--bg) fixed; }`. Glass cards ([ADR 0089](0089-style-refresh.md)) blur over it as they already do over a Custom CSS picture. `?safe` mode leaves the picture out, as it leaves out Custom CSS.

**Not carried.** The picture is not in `config.json`, the config export, theme files or theme import: no schema bump (`config.CurrentVersion` and `SCHEMA_VERSION` in `web/e2e/helpers.ts` stay). It is in the data directory, so the documented backup (copy the whole directory) includes it; the backup table gains a `background` row.

## Consequences
- No new dependency, no schema change, no CSP change, no extra request for visitors without a picture, one cached request for those with one.
- The header is a second public contract on `/api/config` besides the body; it is documented in the API notes with `X-NaviDock-Redacted`.
- A restored older `config.json` never points at a missing file, because nothing in it points at the file.
- An export does not move the picture to another install; the user uploads it again there (documented).
- The WebP header reader is our own parser of untrusted bytes: it reads at most the first 30 bytes, is bounds-checked and has its own fuzz test.

## References
- Go `net/http.DetectContentType` (WHATWG MIME sniffing, includes `image/webp`): <https://pkg.go.dev/net/http#DetectContentType>
- Go `image.DecodeConfig`: <https://pkg.go.dev/image#DecodeConfig>
- WebP container (RIFF, VP8/VP8L/VP8X chunks and canvas size): <https://developers.google.com/speed/webp/docs/riff_container>
- `Cross-Origin-Resource-Policy`: <https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Cross-Origin-Resource-Policy>
