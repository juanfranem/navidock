# M22d — Service logos

## Goal
Services are recognised by their logo: the add-card picker, the connections list and the cards of edit mode show it next to the service name.

## Scope
- In: the vendored logo files with their licence and source record; `logoUrl` and `ServiceLogo.svelte` with the glyph and letter fallbacks; logos in `TypePicker`, `ConnectionsDialog` and the integration faces of `EditBoard`; the licence text served by the app; `docs/about/licenses.md`; long-lived caching of `/_app/immutable/`.
- Out (explicitly deferred): logos on the cards of the dashboard (card headers, M22i); logos brought by plugins; logos for link cards (they keep their own icon option).

## Acceptance criteria
- [x] AC1: `web/src/lib/logos/svg/` holds one SVG per covered integration, named by integration id; every file name is an id of the catalog; `SOURCE.md` names the upstream commit and lists exactly the files present with their upstream names; `LICENSE` is the Apache-2.0 text.
- [x] AC2: no logo file is over 48 kB, the folder is under 250 kB, and no file contains `<script`, an `on…=` attribute, `<foreignObject` or an address on another origin.
- [x] AC3: `logoUrl('jellyfin')` is a path under `/_app/immutable/`, never a `data:` URL; `logoUrl` of an unknown id is `undefined`.
- [x] AC4: `ServiceLogo` renders an `<img alt="">` for an integration with a logo, the category glyph for one without a logo but with a category, and the first letter of its name otherwise.
- [x] AC5: the add-card picker and the connections list show a logo or fallback in every row; edit-mode integration faces show it before the card's name.
- [x] AC6: opening the dashboard in view mode requests no logo file; opening the picker requests only same-origin URLs (e2e records the requests).
- [x] AC7: responses under `/_app/immutable/` carry `Cache-Control: public, max-age=31536000, immutable`; `index.html` and `/api/*` are unchanged.
- [x] AC8: `GET /licenses/dashboard-icons.txt` returns the Apache-2.0 text, and `docs/about/licenses.md` has the "Service logos" entry (set, copyright line, licence, commit, "unmodified") and names the logos in "Trademarks and services".
- [x] AC9: the PR reports initial JS (gzip) and binary size before and after; initial JS stays under 150 kB.

## Design notes
- Decision, licence duties and guards: [ADR 0087](../adr/0087-service-logos.md). The upstream name of each file is found in the set's `svg/` folder (for example `adguard-home.svg` → `adguard.svg`, `pi-hole.svg` → `pihole.svg`, `paperless-ngx.svg` → `paperless.svg`); the pinned commit is the newest one on the day of vendoring.
- `web/src/lib/logos/index.ts`: the glob import with `?no-inline`, `logoUrl(id)`.
- `ServiceLogo.svelte` props: `manifest` (id, category, name) and `size`. Fallback glyph from M22c's `Glyph.svelte`.
- Server: one header in `static()` of `internal/server/server.go` for the `/_app/immutable/` prefix.

## Tests
- Vitest: `logos.spec.ts` reads the folder from disk (AC1–AC3); `ServiceLogo` fallback logic as a pure function `logoKind(manifest)` (AC4).
- Go: `server_test.go` table gains the cache header cases (AC7) and the licence file (AC8, through the static test filesystem).
- Playwright: `integrations.e2e.ts` or a new `logos.e2e.ts` for AC5 and AC6 (request log filtered by `.svg`).
- ui-verifier: the add-card picker, the connections list and edit mode in light and dark; logos that are dark on dark (for example a black logo) remain visible thanks to the tile behind them; a plugin card's fallback.

## Screenshots
Regenerate `add-card.png`, `connections.png`, `edit-mode.png`. Card pictures are not affected.

## Security considerations
Nothing loads from another site: the files are part of the build and are shown only through `<img>`, where an SVG cannot run scripts or fetch resources; the guard test rejects active content anyway. The cache header applies to files that are already public and content-hashed. No open decision.

## Risks / open questions
- A logo with poor contrast on one scheme: the tile behind the logo uses `--icon-bg`; upstream's `-light`/`-dark` variants are not vendored unless the ui-verifier finds a logo that cannot be read.
- Trademark owners can ask for a logo to be removed; removing a file falls back to the glyph without other changes.
