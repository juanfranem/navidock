# M1b — Dashboard view, import & export

## Goal
The user opens NaviDock and sees their boards, sections and link cards in a responsive grid (HA sections style), switches between boards, and can export the config to a file or import one from the web UI.

## Scope
- In: typed API client, board navigation and routes, responsive board/section grid, link card rendering, empty and error states, export download, import with confirmation and error display, en/es strings, e2e against the real binary.
- Out (explicitly deferred): editing (M1c), status ping (M1d), card variants/themes (M2).

## Acceptance criteria
- [x] AC1: `#lib/api/config.ts` exposes `getConfig(): Promise<{doc, etag}>` and `putConfig(doc, etag)` returning `{doc, etag}` or a typed error (`stale` for `412`, `invalid` with `details` for `422`, `http` otherwise). Vitest with a mocked `fetch` covers each status.
- [x] AC2: `/` renders the first board; `/b/<slug>` renders that board; an unknown slug shows a translated "board not found" message with a link to `/`. A board navigation lists all boards in order and marks the active one (`aria-current="page"`).
- [x] AC3: With zero boards the page shows a translated empty state with an "Import config" action; if `GET /api/config` fails it shows a translated error with a retry button.
- [x] AC4: `boardColumns(widthPx)` (pure, Vitest table): `< 600 → 1`, `< 960 → 2`, `< 1280 → 3`, otherwise `4`. The board grid uses that many columns (measured with a `ResizeObserver` on the board container); a section spans `min(span, columns)`.
- [x] AC5: Inside a section, the grid has `4 × effectiveSpan` columns and a fixed row height; a card occupies `min(w, columns)` × `h` cells; cards and sections appear in document order (Playwright at 375 px and 1440 px wide asserts DOM order and that a `span: 2` section is twice as wide as a `span: 1` one at 1440 px and full width at 375 px).
- [x] AC6: A link card is an `<a>` with `href = url` and the label as accessible name; with `newTab` it has `target="_blank" rel="noopener noreferrer"`. The icon is an `<img alt="" loading="lazy">` when `icon` starts with `http://` or `https://` in any letter case (same rule as `config.IsImageURL` in Go) (falls back to the label's first letter on `error`), the text itself when it is short text, the first letter of the label when empty. A helper `safeHref(url)` returns `undefined` for anything that is not an absolute http/https URL, and the card then renders as non-link text (Vitest).
- [x] AC7: Export: a header menu action downloads `navidock-config-YYYY-MM-DD.json` whose content equals the `GET /api/config` body (Playwright download assertion).
- [x] AC8: Import: choosing a file shows a translated confirmation ("this replaces your whole dashboard"); on confirm it `PUT`s with the current ETag and re-renders with the response. A file that is not valid JSON shows a translated error without sending a request; a `422` lists each `details` entry as a translated message for its `code` plus its `path`; a `412` re-fetches and asks to confirm again.
- [x] AC9: All new UI strings are in `en.json` and `es.json` (parity test passes); user content (titles, labels) is never passed through `t()`.
- [x] AC10: Playwright e2e runs the real binary with a temp data dir seeded from `web/e2e/fixtures/config.json` (2 boards, sections with span 1 and 2, link cards with URL icon, text icon and no icon) and covers AC2, AC5–AC8. The PR reports initial JS gzip size (must stay < 150 kB) and idle RSS of the binary.

## Design notes
- Routes: `src/routes/+page.svelte` (first board) and `src/routes/b/[slug]/+page.svelte`; both use a shared `Board.svelte`. With `adapter-static` + SPA fallback (ADR 0001) these are client-rendered; set `prerender = false`/`ssr = false` as needed for the dynamic route.
- State: one module `#lib/config/store.svelte.ts` holding `{doc, etag, status}` with Svelte 5 runes; loaded once on app start.
- Types: `#lib/config/types.ts` mirrors ADR 0004 by hand (no codegen; the document is small). Keep the client-side validation helpers (`safeHref`, icon classification) in `#lib/config/` so M1c reuses them for forms.
- Components: `BoardNav.svelte`, `Board.svelte`, `Section.svelte`, `cards/LinkCard.svelte`, and a `cards/registry.ts` mapping `type → component` (unknown types render a small translated "unsupported card" placeholder, which also covers configs from newer versions in dev).
- Layout CSS: board grid `grid-template-columns: repeat(var(--cols), minmax(0, 1fr))`; sections `grid-column: span var(--span)`; section grid `repeat(calc(4 * var(--span)), minmax(0, 1fr))`, `grid-auto-rows: var(--row-h)` (start with 4.5rem); normal row flow (not `dense`, so the order users drag in M1c is the order they see).
- Header: app title, board nav, a menu with Export/Import (M1c adds the Edit toggle here).
- Export: `Blob` from the raw `GET` body text (not re-serialised) + temporary `<a download>`.
- No new dependencies.

## Test strategy
- Vitest: API client (mocked `fetch`), `boardColumns`, `safeHref`, icon classification, error-code → i18n key mapping.
- Playwright: real binary + seeded data dir (Playwright `webServer` command passes `-data` to a temp copy of the fixture so tests do not mutate it); viewports 375 and 1440; download and file-chooser APIs for export/import; one import of an invalid fixture (`web/e2e/fixtures/invalid-url.json`) for the `422` path.
- `ui-verifier` agent on the final UI.

## Security considerations
- Hrefs are rendered only after `safeHref` (defence in depth; the server already rejects non-http(s) URLs).
- No `{@html}`; all user content goes through normal Svelte text interpolation.
- Icon images are loaded by the browser from user-supplied URLs (open decision **S3** in the M1a spec; recommended default implemented).
- Import replaces everything; the server keeps `config.json.bak` (M1a).

## Risks / open questions
- The `ResizeObserver` column count causes one re-layout after first paint; acceptable. If it flickers, compute the initial value from `window.innerWidth` before mount.
