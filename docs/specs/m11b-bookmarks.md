# M11b — Widgets: bookmarks group card

## Goal
Several links live in one card, so a board can hold a compact list of bookmarks instead of one card per link.

## Scope
- In: host card type `bookmarks` ([ADR 0058](../adr/0058-host-widget-cards.md)): a title and 1–20 links (label, URL, optional icon); form with add / remove / reorder; schema bump; `en` + `es`; gallery entry.
- Out (explicitly deferred): status ping per bookmark; importing browser bookmarks; nested groups; drag and drop inside the form (buttons and keyboard only).

## Acceptance criteria
- [ ] AC1: schema version +1 with a no-op migration; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows.
- [ ] AC2: options: `title` (≤ 60 runes, optional), `links` (1–20), each `{label (required, ≤ 60), url, icon (optional)}`; `url` and `icon` follow exactly the rules of the `link` card (same validation functions; `javascript:` and other schemes refused). Go table tests, error paths like `options.links[2].url`.
- [ ] AC3: the card renders the title and each link as an anchor with the same `target`/`rel` behaviour and icon rendering as `LinkCard` (remote icons only while "Load icons from other sites" is on); long lists scroll inside the card.
- [ ] AC4: the form adds, removes and moves links up/down with buttons that work from the keyboard, shows per-row errors, and refuses a 21st link.
- [ ] AC5: the add/edit/remove flow in edit mode works and makes no `/api/values` request (Playwright).
- [ ] AC6: strings in `en` and `es`; gallery page, screenshot and docs test cover `bookmarks`.
- [ ] AC7: initial JS under 150 kB gzip; report the number.

## Design notes
Reuse the URL and icon checks of `validateLink` and the icon rendering of `LinkFace`; do not copy them.

## Security considerations
Same surface as the link card (user-typed URLs opened by the browser, icons under the remote-icons setting and CSP). No new decision.

## Risks / open questions
- None.
