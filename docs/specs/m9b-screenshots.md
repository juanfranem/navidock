# M9b — Release 1.0: screenshots

Design: [ADR 0054](../adr/0054-documentation-layout-and-checks.md). Depends on M9a (pages to put the images in).

## Goal
The README and the user docs show what NaviDock looks like, with screenshots anyone can regenerate with one command, from invented data, without contacting any real service.

## Scope
- In: a Playwright screenshot script with its own config, canned data, a network guard, `make screenshots`, the PNGs in `docs/images/`, references from README and `docs/user/`, a CI smoke run, image checks in `internal/docscheck`.
- Out: pixel comparison in CI (fonts differ between machines), animated GIFs/videos, screenshots in Spanish, the plugin author guide's images (none needed).

## Acceptance criteria
- [x] AC1: `cd web && npm run screenshots` (and `make screenshots`) builds nothing itself (`make screenshots` depends on `web-build`), starts the real binary through its own Playwright config `web/playwright.screenshots.config.ts` (separate port and temp data dir, so it never touches the e2e server's data), seeds a config through the API, and writes these files to `docs/images/` (or to `$NAVIDOCK_SHOTS_DIR` if set): `dashboard-light.png`, `dashboard-dark.png`, `mobile.png`, `edit-mode.png`, `add-card.png`, `card-form.png`, `connections.png`, `theme-editor.png`, `plugin-preview.png`, `login.png`.
- [x] AC2 *(no real services)*: the browser context routes every request: requests to the server origin pass (except those in AC3), everything else is aborted and recorded; the run fails if any request was aborted. The server only fetches upstream when asked through `/api/values`, `/api/status`, `/api/cards/*/image`, `/api/cards/*/action`, `/api/plugins/*`, `/api/connections/*/test` or `/api/theme/import`; the first four are fulfilled in the browser (AC3), and a request to any of these paths that reaches the server fails the run. So neither the browser nor the server contacts anything but loopback. The binary starts with an empty temp data dir (no secrets, no plugins).
- [x] AC3 *(deterministic data)*: `/api/values`, `/api/status` (link checks), `/api/cards/*/image`, `/api/plugins/preview` and `/api/plugins` are fulfilled from fixtures in `web/screenshots/fixtures/` (JSON, plus one invented camera image drawn for the purpose); timestamps in the fixtures are relative to the fixed clock of AC4; link card icons use built-in letter icons or self-made SVGs served from fixtures (no third-party logos).
- [x] AC4 *(reproducible)*: fixed `page.clock` time, `timezoneId: 'UTC'`, `locale: 'en-US'`, `colorScheme` per shot, `reducedMotion: 'reduce'`, fixed viewports (desktop 1440×900, mobile 390×844, `deviceScaleFactor: 1`), and the script waits for each card's value to render before capturing. Two consecutive runs on the same machine give byte-identical PNGs (checked with `sha256sum` in the PR description).
- [x] AC5: the README shows `dashboard-light.png` near the top and `dashboard-dark.png`/`mobile.png` in a small gallery; each `docs/user/` page shows the shot for its topic (dashboards: edit mode, add card, theme editor; integrations: card form, connections; login: login; plugins: plugin preview).
- [x] AC6: `internal/docscheck` fails if a file in `docs/images/` is not referenced by any Markdown file, if a referenced image is missing (already AC3 of M9a), or if a PNG is larger than 400 KB.
- [x] AC7: CI's `e2e` job runs the screenshot script after the e2e suite with `NAVIDOCK_SHOTS_DIR` set to a temp dir, so a UI change that breaks a selector fails the PR; the committed images are not compared.
- [x] AC8: fixture content is invented and neutral: hostnames under `.lan` / `example.com`, people's names absent (Jellyfin users hidden as by default), media titles that are public-domain works or made up.

## Design notes
- Files: `web/screenshots/shots.ts` (one `test()` per image, using the `test` with `cspGuard` from `web/e2e/helpers.ts` so the screenshots also prove the CSP holds), `web/screenshots/fixtures/`, `web/playwright.screenshots.config.ts` (`testDir: 'screenshots'`, `testMatch: '*.ts'`, `workers: 1`, webServer like `playwright.config.ts` with `NAVIDOCK_E2E_PORT`-style port offset and its own data dir). `package.json` gets `"screenshots": "playwright test -c playwright.screenshots.config.ts"`; the e2e config's `testMatch` already excludes it.
- The seeded board: a "Home" board with sections "Media" (Jellyfin now playing in `progress`, Sonarr calendar, Radarr queue), "Home" (Home Assistant entities with a light switch, Frigate camera), "Server" (Unraid array in `status`, Docker containers), "Links" (link cards with status dots, one `tile` variant, a `stat` variant), "News" (news feed, AEMET forecast). Values are the same shapes as the e2e fixtures; reuse them where they exist.
- Signed-in shots (`plugin-preview`, `edit-mode`) use the `X-Test-User` trusted header like the e2e suite; `login.png` turns login on first.
- `deviceScaleFactor: 1` keeps files small; if text looks blurry on GitHub, 2× is allowed as long as AC6's size limit holds (use `page.screenshot({ type: 'png', animations: 'disabled', caret: 'hide' })`).

## Security considerations
No outbound requests from the browser or the server during the run (AC2); no secrets, no real hosts or names in fixtures (AC8). The script never runs against a user's instance (it starts its own binary on loopback).

## Test strategy
The script is itself a Playwright run against the real binary with intercepted APIs; CI runs it as a smoke test (AC7). Go test for the image checks (AC6).

## Risks / open questions
- `page.clock` must be installed before the app's first poll; install it in `beforeEach` before `page.goto`.
- If the UI's relative-time formatting uses `Intl.RelativeTimeFormat`, the fixed locale keeps it stable; check the `es` bundle is not loaded by the browser's language (force `en` through the locale setting the app reads).

## Implementation notes
- The clock is `page.clock.setFixedTime` (timers keep running, `Date.now()` is fixed); fixture times are written as `@now-25m`, `@now+2d` or `@day+1` and resolved against it.
- The trusted-proxy header only names a user while login is on (M3d), so the signed-in shots (all edit-mode shots, not only `edit-mode` and `plugin-preview`) turn login on through the API first and off afterwards; the account menu shows `admin`.
- The camera image is a hand-drawn SVG (`fixtures/camera.svg`), served by the canned image route; link icons are letters or three self-made SVGs.
- `connections.png` stores invented placeholder keys in the run's temp data dir so the list shows set-up connections; nothing reaches a service.
- Byte-identical runs needed Chromium's software raster (`--disable-gpu --disable-partial-raster --force-color-profile=srgb` in the screenshot config): with the default raster, the antialiased corners of one header button differed by one colour step between runs.
- The script found a real layout bug, fixed here: the plugin preview's host legend overlapped the host list (`.hint`'s negative margin won over `.legend`).
