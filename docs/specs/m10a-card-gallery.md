# M10a — Docs: card gallery with a screenshot of every card

## Goal
A reader can see what every card looks like before adding it: one user page lists every card type with a picture, what it is for and its options.

## Scope
- In: a new page `docs/user/cards.md` (in the site nav and the user guide index); one screenshot per card type (`link` and every built-in integration card) in `docs/images/cards/`, made by the existing screenshot script from canned data; a docs test that fails when a built-in card type has no screenshot or no entry in the page.
- Out (explicitly deferred): card styles and views side by side (M10b); one page per integration (M10c, `integrations.md` stays as it is and the gallery links to it); example dashboards (M10d); Spanish screenshots.

## Acceptance criteria
- [x] AC1: `make screenshots` writes `docs/images/cards/<card type>.png` for `link` and for every card type of `builtin.All()` (dots kept, e.g. `jellyfin.now-playing.png`), each showing only that card with canned values, at a fixed width, light theme.
- [x] AC2: the screenshot run still fails on any request that would leave the server or reach an upstream (the existing guard), and the gallery fixtures cover every built-in card type: a Vitest or Playwright-side check fails when a card type of `/api/integrations` has no fixture.
- [x] AC3: `docs/user/cards.md` has, per card type, a heading, the screenshot, one or two sentences on what it is for, its options (name, meaning, default) and a link to the integration's section in `integrations.md` for the connection steps.
- [x] AC4: a Go docs test (`internal/docscheck`) fails when a built-in card type or `link` has no `docs/images/cards/<type>.png`, when the page does not reference that image, or when `docs/images/cards/` holds an image of a card type that does not exist.
- [x] AC5: every option key of every built-in card's field schema appears as inline code in that card's section of the page (same docs test), so a new option cannot go undocumented.
- [x] AC6: the page is in `zensical.toml` nav and in `docs/user/README.md`; `make docs-validate` passes (lint, doc tests, strict build, site check).
- [x] AC7: image budget: each card image ≤ 60 kB and the existing oversized/unreferenced image checks pass.

## Design notes
- `web/screenshots/`: a new `cards.ts` spec (same Playwright config) seeds one board whose only section holds the card under test, answers `/api/values` from a new `fixtures/cards.json` keyed by card type, and screenshots the card element (`locator.screenshot`), not the page. One test per card type, generated from the fixture keys, so adding a card means adding a fixture.
- Cards with images (`frigate.camera`, thumbnails) reuse the canned `camera.svg` route answer already in `lib.ts`.
- The Go test reads card types and field keys from `builtin.All()` manifests, as `TestBuiltinCardsDocumented` does.
- Section anchors in `cards.md`: GitHub and the docs site drop the dots of a heading, so `jellyfin.latest` is `#jellyfinlatest` and `jellyfin.now-playing` is `#jellyfinnow-playing`; M10c links with those.

## Security considerations
None: docs and a test-only script. The screenshot guard keeps blocking every outbound request.

## Risks / open questions
- Pixel differences between Windows and CI fonts: the CI smoke run only checks that the script runs, images are committed from one machine (as in M9b).
