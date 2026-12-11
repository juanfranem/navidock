# M22k — Edit mode with real cards

## Goal
Edit mode shows the board as it will look: the real cards, dimmed, instead of grey boxes with a type name. Edit, Duplicate and Delete appear on the card under the pointer or the focus.

## Scope
- In: real card bodies in edit mode; the action overlay; Duplicate; `en` + `es`.
- Out (explicitly deferred): interacting with a card in edit mode (links, buttons and embeds stay inactive); live updates while editing; multi-select.

## Acceptance criteria
- [x] AC1: in edit mode a saved card renders the same body as on the dashboard, with its last received value, dimmed and `inert`; clicking a link card in edit mode does not navigate.
- [x] AC2: a card added in this editing session, and any embed (iframe) card, shows a placeholder with logo and name instead of a live body.
- [x] AC3: entering edit mode starts no polling and makes no card data request; leaving it resumes updates as today (request log).
- [x] AC4: pointing at a card or focusing it shows Edit, Duplicate and Delete as buttons named with the card's title; on devices without hover they are always visible; all three are reachable with Tab in board order.
- [ ] AC5: `duplicateCard(doc, cardId, newId)` returns the document with a copy placed right after the original in the same section, with a new id, the same options and connection, and no change to any other card (table test, including a full section).
- [ ] AC6: Duplicate adds the copy to the draft, moves focus to it and announces it; Delete and Edit behave as before; drag and drop and the keyboard move commands work on real cards as they did on boxes.
- [ ] AC7: reordering animates with the motion tokens and jumps at once with reduced motion.
- [ ] AC8: the existing edit e2e suite passes with its selectors unchanged (`host-face`, `integration-face` test ids stay on the cell).

## Design notes
- `CardBody.svelte` is extracted from the dashboard's card rendering and used by `Dashboard`, `EditBoard` and M22j's `CardPreview`; edit mode passes `frozen` so the body reads `valuesState` without subscribing to updates.
- `duplicateCard` lives in the existing `web/src/lib/edit/moves.ts`; the id comes from the editor's existing id helper.
- Overlay: one `CardActions.svelte` positioned over the cell; visibility by `:hover`, `:focus-within` and `@media (hover: none)`. Reorder animation: `animate:flip` ([ADR 0086](../adr/0086-motion.md)).

## Tests
- Vitest: `moves.spec.ts` gains `duplicateCard` (AC5).
- Playwright: `edit.e2e.ts` (AC1, AC2, AC4, AC6, AC8), request log (AC3), the motion-on file for AC7; a touch-emulation case for AC4.
- ui-verifier: edit mode of the fixture dashboard in light and dark, desktop, tablet and mobile width; a board with embeds and new cards; the overlay on a 1×1 card; keyboard-only reorder and duplicate; a dense board for drag performance.

## Screenshots
Regenerate `edit-mode.png`; re-record `demo-edit.gif` and `tour.mp4`; update `docs/user/dashboards.md` (Duplicate, where the actions are).

## Security considerations
Embeds are deliberately not loaded in edit mode, so the editor shows no third-party frame it did not show before. No new request, input or stored value. No open decision.

## Risks / open questions
- Rendering many real cards while dragging can be slower than boxes on a Raspberry Pi's browser; if the ui-verifier measures dropped frames, bodies are replaced by the placeholder during a drag.
