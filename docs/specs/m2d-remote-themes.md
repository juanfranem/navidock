# M2d — Themes from a URL 🔒

Decided by the maintainer in #21: **B** (one-time server-side import), recorded in [ADR 0011](../adr/0011-custom-css-and-theme-import.md). Theme files (option A) are not built; imported themes carry colours and mode only.

## Goal
In the theme dialog, a user pastes the web address of a theme someone published; NaviDock downloads it once, checks it, and shows it as a preview the user can apply and save.

## Scope
- In: a theme file format, `POST /api/theme/import`, the outbound rules of ADR 0007 shared with the status check, an "Import from a web address" field in the theme dialog, en/es strings.
- Out: theme file export/upload (option A, not chosen), CSS inside themes (not decided), automatic updates, a gallery.

## Theme file format
```json
{ "navidockTheme": 1, "mode": "dark", "light": { "accent": "#2f6fed" }, "dark": { "bg": "#0b0d10" } }
```
`navidockTheme` must be `1`; the rest is exactly the M2a `settings.theme` object, with the same strict rules (ADR 0009). Unknown keys are rejected.

## Acceptance criteria
- [x] AC1 (Go): the outbound rules (no proxy, link-local / metadata / NAT64-embedded addresses refused after DNS resolution, TLS 1.2+, timeouts) live in one package, `internal/outbound`, used by the status check and the importer; the existing blocked-destination table runs against it unchanged.
- [x] AC2 (Go): `POST /api/theme/import` with `{"url": "<http(s) URL>"}` fetches it once (`GET`, `User-Agent: NaviDock/<version>`) and answers `200 {"theme": {...}}` with the canonical theme (defaults left out).
- [x] AC3 (Go): errors, each with a stable code: not an absolute http(s) URL → `400 invalid_url`; not JSON / wrong body → `400 bad_request` (or `415` for a non-JSON content type); blocked destination, connection error, timeout or a non-200 answer → `502 fetch_failed`; body over 64 KiB → `502 too_large`; not a theme file (`navidockTheme` ≠ 1, unknown keys, invalid JSON) → `422 invalid_theme`; invalid colour or mode → `422 invalid_theme` with the problems (paths like `light.bg`).
- [x] AC4 (Go): redirects are followed at most 3 times and only to http(s); every hop goes through the same address check (a redirect to `169.254.169.254` → `fetch_failed`, nothing sent there); after a public address, a local or private one is refused (#26, default until the maintainer answers); one deadline covers the whole fetch, a slow body included.
- [x] AC5 (Go): requests from other sites are refused by the existing cross-origin protection (`403`), like every other write.
- [x] AC6 (Playwright): the theme dialog has an "Import from a web address" field; importing a theme served by a local test server previews it on the page behind the dialog; Apply + Save stores it; a bad address and a non-theme answer show translated errors and leave the current theme alone.
- [x] AC7: all new strings exist in `en` and `es`; no new dependency; JS size reported in the PR.

## Design notes
- `internal/outbound`: `NewClient(Options{Timeout, InsecureTLS, MaxRedirects})` returns an `*http.Client` whose dialer refuses blocked addresses (moved from `internal/status`), with no proxy. `MaxRedirects` 0 = do not follow (status check); the importer uses 3 and refuses non-http(s) targets.
- `internal/server/themeimport.go`: body up to 4 KiB; the response body is read with a 64 KiB + 1 limit; strict decode into `{navidockTheme, mode, light, dark}`; validation through `config.ValidateTheme`. Only the validated theme goes back to the browser, never the fetched bytes or remote error text.
- Web: `#lib/api/theme.js` `importTheme(url)`; `ThemeDialog` replaces its local copy with the result (live preview as in M2a). Nothing is saved until Apply + Save.

## Security considerations
- New outbound path (SSRF surface): user-triggered only, one request (plus at most 3 redirects), ADR 0007 address rules on every connection, TLS always verified, short timeout, size limit.
- What comes back to the browser is a validated list of hex colours and a mode, so the endpoint cannot be used to read other services' responses. Its error codes do show whether an address answers, as `/api/status` already does (accepted, ADR 0011).
- A public theme site cannot redirect the fetch into the home network (#26).
- No CSP change; nothing remote is loaded when the dashboard is viewed.

## Test strategy
- Go: `httptest` servers for success, non-200, slow answers (short timeout in tests), large bodies, redirects (to an allowed server and to a blocked address), invalid themes; the blocked-address table moved with the code.
- Playwright: a small Node HTTP server on 127.0.0.1 started by the test serves the theme files; never the internet.

## Options considered (S3, before the decision)
- **A.** Theme files only — not chosen.
- **B.** One-time server-side import from a URL — **chosen**.
- **C.** Live remote stylesheet — rejected (third party controls the dashboard, sees every viewer).
- **D.** Browser fetches the theme — rejected (widens `connect-src`, needs CORS).
