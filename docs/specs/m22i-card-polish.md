# M22i — Card polish

## Goal
Cards on the dashboard look finished: a clear header with the service logo and a status dot, large main numbers, artwork behind media cards, and empty or error states that explain themselves.

## Scope
- In: a shared card header (logo, title, status dot); the "big number" style for cards whose main value is one figure, with a small trend line only where the value already carries a series; artwork backdrops on cards that already show a cover; a shared empty/error state with a glyph and one line of text; `en` + `es`; all pictures regenerated.
- Out (explicitly deferred): new data from any integration (no new field, no history kept by the server); new card types; a per-card switch for the backdrop; logos for plugin cards.

## Acceptance criteria
- [x] AC1: every integration card shows the shared header: `ServiceLogo` (or its fallback), the card title and a status dot whose state (ok, stale, error, loading) also has a text alternative; a card with `hideTitle` keeps hiding it.
- [x] AC2: `statusOf(value)` maps the card's value state to ok, stale, error or loading, and is the only place that decides it (table test).
- [x] AC3: cards whose main value is one figure render it with `--text-2xl` and `--weight-title`, with unit and label smaller; long figures shrink or wrap without overflowing a 1×1 card.
- [x] AC4: a card whose value already holds a series (for example a history array) draws it as a trend line with `sparklinePath(points, width, height)`; a card without a series draws none, and no integration response changes.
- [x] AC5: media cards that already show a cover use it as a blurred, dimmed backdrop through `--card-backdrop`; the text keeps a contrast of at least 4.5:1 on it; with covers off, or with "Load icons from other sites" off for a remote cover, there is no backdrop and no extra request.
- [x] AC6: a card with no items shows the shared empty state (glyph, one translated line); a failed card shows the shared error state with the existing message and, where it exists today, the "Key missing" action.
- [x] AC7: Custom CSS can still restyle the header, the number and the backdrop (the new rules sit in `:where()` and use tokens); an e2e sets a custom `--card-backdrop: none` and the backdrop is gone.
- [x] AC8: the dashboard makes no request it did not make before this milestone (request log compared in e2e for the fixture dashboard); initial JS (gzip) is reported and stays under 150 kB.

## Design notes
- Tokens and backdrop variable: [ADR 0089](../adr/0089-style-refresh.md). Logos: [ADR 0087](../adr/0087-service-logos.md). Number and entrance motion: [ADR 0086](../adr/0086-motion.md).
- `web/src/lib/integrations/CardHeader.svelte`, `CardState.svelte` (empty and error), `BigNumber.svelte` (wraps the existing `CountNumber`), `sparkline.ts` (pure path builder, inline `<svg>`, no chart library).
- The backdrop reuses the URL the card already loads for its cover (the same `<img>` source as a CSS `background-image` on a pseudo-element), so the CSP and the remote-icons rule apply unchanged.
- The header is in the initial chunk, so the logo URL map of M22d is too; AC8 reports its cost (URLs only, about 1 kB gzip).

## Tests
- Vitest: `statusOf` table (AC2), `sparklinePath` (AC4: empty, one point, flat, rising series), number formatting for AC3.
- Playwright: `integrations.e2e.ts` cases for header, empty and error states with the existing fixtures (AC1, AC6); `customcss.e2e.ts` for AC7; request log for AC5 and AC8.
- ui-verifier: the fixture dashboard in light and dark, every style word of `cards` (flat, outline, raised, glass), desktop, tablet and mobile width; a 1×1 card with a long number; a media card with and without cover; contrast on backdrops; reduced motion.

## Screenshots
Regenerate everything: `make screenshots` (all of `docs/images/`, including `docs/images/cards/*.png`, which the picker of M22h bundles) and `make docs-media` (GIFs and tour). Check the guard of ADR 0090 (pictures folder under 2.5 MB) after regenerating.

## Security considerations
No new source of images: the backdrop is the cover the card already displays, under the same "covers" option, the same remote-icons setting and the same CSP. Logos are the bundled files of M22d. No open decision.

## Risks / open questions
- About 70 card renderers share `IntegrationCard.svelte`, but those with their own layout need a look each; if the PR passes about 1500 changed lines, backdrops (AC5) move to a second PR of the same milestone.
- Few cards carry a series today; AC4 may apply to two or three cards only. That is accepted: keeping history is not part of M22.

## Implementation notes
- **Backdrop variable.** `--card-backdrop` already means the glass `backdrop-filter` (ADR 0089), so reusing it for a picture would have broken the `glass` word. The cover goes through a new `--card-art` (a whole `background` value: veil plus cover, set in `:where(.card.has-art)`), and the cover URL sits in `--card-cover` (inline, from the same URL as the `<img>`). Custom CSS drops it with `.card-face { --card-art: none }` (e2e). No new request: the browser reuses the cover's own request (checked in e2e).
- **Contrast.** The veil is the card colour at 82 % over the cover and the secondary text colour is 88 % of the text colour in a card with a backdrop; `art.spec.ts` checks 4.5:1 for light and dark themes over black, white and grey covers. A card in error drops the backdrop (the error colour is not tuned for it).
- **Backdrop scope.** Only the `posters` view (the one that shows covers from the card's own image route, so never a remote cover). List and progress rows with small thumbnails keep their thumbnails only.
- **Header.** `CardHeader` replaces the `<h3>` each view drew itself, so there is still exactly one heading per card. A status card with a summary keeps the summary's host name as its heading and the header title becomes plain text; a `stat` tile has no heading either (its label names it). One-row cells and one-high stat tiles have no room: they show only the status dot in the corner. `hideTitle` does not exist in the code base yet, so there is nothing to keep (M22j adds it).
- **Status.** `statusOf` is in `integrations/cardStatus.ts`. An error over an old value is `stale`, an error with no value is `error`.
- **Big number.** No `BigNumber.svelte`: the two places that show one main figure (the `stat` variant and a `counts` card with one item) get `--text-2xl` / `--weight-title` in their own styles, shrinking with the card width (`22cqi`) down to a `0.75rem` floor (`0.625rem` for figures of more than 6 characters, which wrap onto a second line with the unit following, never an ellipsis), so no wrapper component was needed.
- **Trend line.** Applies to the one-row `chart` card only (its value already holds the series); the full chart view keeps its own chart.
- **Shared states.** The glyphs of `CardState` are inline Lucide paths (ISC, already credited) instead of new entries of the picker's glyph set.
- **Deviation from AC8 (logos).** The header loads one bundled, same-origin logo SVG per service shown (lazy, never a remote site): a request the dashboard did not make before. The e2e records every request of the fixture dashboard and checks it against an allow-list (same-origin `/_app/*`, `/api/*` including the card image route, bundled assets).
