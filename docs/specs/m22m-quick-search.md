# M22m — Quick search (Ctrl+K), optional

## Goal
Pressing Ctrl+K (Cmd+K on a Mac) opens a search box that jumps to a board or opens a link of the dashboard, without reaching for the mouse.

This milestone is optional: the maintainer approved it as the last part of M22, to be done only if the earlier parts leave room.

## Scope
- In: the shortcut and a header button; a dialog with a search box and results; results for boards, link cards and the entries of bookmark cards; `en` + `es`.
- Out (explicitly deferred): searching inside integration data (titles of films, containers…); web search engines; actions such as "add card" or "open settings"; changing the shortcut.

## Acceptance criteria
- [x] AC1: `searchIndex(doc, label)` lists every board, every link card and every bookmark entry of the loaded document with its title, kind, board name and target; cards without a link are left out.
- [x] AC2: `searchRank(index, query)` returns at most 20 results, matches without regard to case or accents, puts matches at the start of the title first, then matches at a word start, then other matches, and keeps the document order inside each rank; an empty query returns the boards.
- [x] AC3: Ctrl+K or Cmd+K opens the dialog from any view-mode page and focuses the search box; the shortcut does nothing in edit mode, on the sign-in page, or while another dialog is open; a header button with a translated name opens it too.
- [x] AC4: the box is a combobox with a listbox of results (`aria-activedescendant`); the arrow keys move, Enter chooses, Escape closes and returns focus to where it was; the number of results is announced.
- [x] AC5: choosing a board goes to it; choosing a link opens it with the card's own target setting (same tab or new tab) and `rel="noopener noreferrer"` when it opens a new one.
- [x] AC6: a signed-out visitor on the guest view finds only what the guest view contains.
- [x] AC7: the dialog's code is a separate chunk loaded on first use; the initial JS (gzip) grows by less than 1 kB and is reported.

## Design notes
- `web/src/lib/search/search.ts` (pure `searchIndex`, `searchRank`, built from the document already in `configState`; no request, no storage) and `QuickSearch.svelte`, imported with `import()` by a small key listener in `routes/+layout.svelte`.
- No new dependency: ranking is a simple substring ordering, enough for a dashboard's few hundred entries; a fuzzy-matching library is not needed.
- The dialog is the existing `FormDialog` shell with the entrance of [ADR 0086](../adr/0086-motion.md).

## Tests
- Vitest: `search.spec.ts` (AC1, AC2, AC6 with a redacted fixture document).
- Playwright: new `search.e2e.ts` (AC3–AC5, AC7 by asserting the chunk is requested only after the shortcut).
- ui-verifier: the dialog empty, with results and with none; light and dark; desktop and mobile width; keyboard only; a screen-reader pass of the combobox.

## Screenshots
Add `quick-search.png` and a short "Quick search" part in `docs/user/dashboards.md`. The header gains a button, so `dashboard-light.png`, `dashboard-dark.png`, `mobile.png` and `tablet.png` are regenerated.

## Security considerations
The index is built in the browser from the document the server already sent to this visitor, so it cannot show more than the visitor may see (AC6). Links are opened with the address stored in the card, as a click on the card does. No open decision.

## Risks / open questions
- Ctrl+K is taken by some browsers for their own search field; the listener calls `preventDefault` only when the dashboard has focus, and the header button is the fallback.
