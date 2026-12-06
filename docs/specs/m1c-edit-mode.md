# M1c — Edit mode with drag & drop

## Goal
From the web UI the user can create, edit, delete and reorder boards, sections and link cards — including drag & drop with mouse, touch and keyboard — and save or discard all changes at once.

## Scope
- In: edit toggle, draft/save/cancel flow, forms for boards/sections/link cards, client-side validation mirroring ADR 0004, drag & drop (ADR 0006) for cards and sections, keyboard moves, conflict (`412`) and `422` handling, unsaved-changes guard.
- Out (explicitly deferred): drag-to-resize handles (size is set in the card form), moving cards between boards, undo history, status ping (M1d), card variants (M2).

## Acceptance criteria
- [ ] AC1: An "Edit" toggle in the header enters edit mode. The edit-mode code (forms, sortable action) is loaded with a dynamic `import()` and is not part of the initial JS (checked in the build output; PR reports both sizes).
- [ ] AC2: In edit mode every change applies to a draft copy; "Save" sends one `PUT` with the ETag the draft was based on and leaves edit mode on `200`; "Cancel" discards the draft (asks for confirmation if dirty). Navigating away or closing the tab with a dirty draft triggers the browser's `beforeunload` prompt.
- [ ] AC3: Boards: add (title → auto slug, editable), rename, change slug, delete (confirmation), move left/right. Slug format and uniqueness are validated in the form before saving; after saving a renamed slug, the URL follows the board.
- [ ] AC4: Sections: add to the current board, edit title and span (1–4), delete (confirmation when it has cards).
- [ ] AC5: Link cards: add to a section and edit through a dialog with label, URL, icon, "open in new tab", width (1–4) and height (1–4); invalid values (e.g. `javascript:` URL, empty label, over-long text) show translated inline errors and block saving the dialog; delete with confirmation.
- [ ] AC6: Pure reducers `moveCard(doc, from, to)` and `moveSection(doc, boardId, from, to)` (Vitest, table-driven): same-section reorder, cross-section move, move into an empty section, first/last positions, no-op moves, out-of-range indices rejected; the input document is not mutated.
- [ ] AC7: Pointer drag & drop: dragging a card by its handle reorders it within a section and moves it to another section (including an empty one); dragging a section handle reorders sections. Covered by Playwright with mouse and with touch emulation (`hasTouch`); a tap on a card (movement < 5 px) opens its editor instead of dragging; page auto-scrolls when dragging near the viewport edge.
- [ ] AC8: Keyboard: on a focused handle, `Space` picks up, arrow keys move (crossing to the neighbouring section at the ends), `Space` drops, `Escape` cancels and restores the position; each step is announced in a translated `aria-live` message (Playwright).
- [ ] AC9: Save errors: `412` shows a translated dialog offering "Reload and discard my changes" or "Overwrite" (re-`GET`s the ETag and `PUT`s the draft); `422` keeps edit mode open and shows the server's problems mapped to the offending board/section/card (by `path`) as translated messages.
- [ ] AC10: New ids are generated client-side with `crypto.getRandomValues` (8 chars from `[A-Za-z0-9_-]`), unique within the draft (Vitest), and the feature works over plain HTTP on a LAN IP (no `crypto.randomUUID`; e2e runs on `http://127.0.0.1`).

## Design notes
- ADRs: [0004 data model](../adr/0004-config-data-model-and-layout.md), [0005 API](../adr/0005-config-rest-api.md), [0006 drag & drop](../adr/0006-drag-and-drop.md).
- Draft: `structuredClone(doc)` on entering edit mode; `dirty` = draft serialised ≠ original serialised (cheap at this size).
- Reducers and validators live in `#lib/config/` (`moves.ts`, `validate.ts`), share rules with M1b's `safeHref`, and are the only things that mutate (by returning new documents).
- `use:sortable` action in `#lib/edit/sortable.ts`: groups (`cards` across all sections of the board, `sections` within a board), emits `{from, to}`; renders a placeholder slot during drag and moves a translucent clone with `transform` (no layout thrash). Handles get `touch-action: none`; the rest of the card keeps normal scrolling.
- Dialogs use the native `<dialog>` element (`showModal()`), no UI kit.
- Slug auto-generation: lowercase, strip diacritics (`normalize('NFD')`), non-alphanumerics → `-`, trim, truncate 40, suffix `-2`, `-3` on collision.

## Test strategy
- Vitest: reducers, validators (same table as the Go rules in M1a AC3 — keep a shared fixture list `web/src/lib/config/testdata/cases.json` and a Go test that reads the same file from `web/src/lib/config/testdata/` so both sides stay in sync), slug generation, id generation, dirty detection.
- Playwright (real binary, temp data dir): create board → section → card → save → reload persists; drag with mouse and touch; keyboard move; cancel discards; `412` by editing in two pages; `422` via a request intercept that returns a fixture error.
- `ui-verifier` agent for edit mode on desktop and mobile widths.

## Security considerations
- Same URL rules client-side as server-side; the server remains the authority.
- Writes go through the CSRF-protected `PUT` (M1a). The open write API until M3 is decision **S2** (M1a spec).

## Risks / open questions
- If the shared Go/TS validation fixture proves awkward across module boundaries, fall back to duplicated table tests with a comment pointing to ADR 0004.
- The edit chunk must stay small; if it exceeds ~30 kB gzip, review before merging.
