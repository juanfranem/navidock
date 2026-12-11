# M22o — Resize by dragging

## Goal
In edit mode the user resizes a card or a section by dragging its corner. The size jumps between the sizes NaviDock already uses (grid units of 1 to 4) instead of following the pointer freely, so the result is always a size the board can show.

## Scope
- In: a resize handle on the bottom-right corner of each card and section in edit mode; snapping to grid units; the same limits as the size picker; a keyboard way to do the same; `en` + `es`.
- Out (explicitly deferred): free (pixel) sizes; resizing from other corners or edges; resizing several items at once; changing the stored sizes (`w`, `h`, `span` stay 1–4 units).

## Acceptance criteria
- [x] AC1: `snapSize(start, dx, dy, unit, limits)` returns the grid size nearest to the dragged corner, clamped to `limits` (table test: rounding at half a unit, both axes, clamping at the minimum and maximum, a negative drag).
- [x] AC2: in edit mode every card in a grid section has a resize handle on its bottom-right corner; dragging it shows an outline of the snapped size while dragging and, on release, sets the card's `w` × `h` in the draft; sizes outside the card type's limits are never shown or stored.
- [x] AC3: every section has a resize handle; dragging it sideways changes its `span` (1–4 board columns) the same way; the height of a section is not resized.
- [x] AC4: cards in a list section have no resize handle (their size is not used there).
- [x] AC5: the handle is a button named "Resize" plus the card's or section's title; with focus on it, the arrow keys change the size by one unit within the limits, and the new size is announced as text ("2 × 1", "3 columns").
- [x] AC6: Escape during a drag puts the original size back; nothing is saved until the user saves the board, as with every other edit.
- [x] AC7: the handle works with touch (pointer events) and does not start a move drag; the move handle does not start a resize.
- [x] AC8: the outline animates with the motion tokens and jumps at once with reduced motion.

## Design notes
- Sizes and limits come from the same place as M22j's size picker (the manifest's min/max size fields; 1–4 for sections, as `rangeInt` in `internal/config/validate.go` checks); `snapSize` lives next to `sizeFromKey` in `web/src/lib/edit/`.
- The unit is the measured width of one grid column plus the gap (and one row height plus the gap for cards), read once when the drag starts.
- Pointer events with `setPointerCapture`, the same approach as the existing drag and drop, no new dependency.

## Tests
- Vitest: `snapSize` (AC1); the keyboard step reuses `sizeFromKey` (AC5).
- Playwright: drag a card corner and a section corner and check the stored size after saving (AC2, AC3); no handle in a list section (AC4); keyboard resize and announcement (AC5); Escape (AC6); touch emulation (AC7); the motion-on file (AC8).
- ui-verifier: resizing in light and dark, desktop, tablet and mobile width; a card at its type's maximum; a 4-column section.

## Screenshots
Regenerate `edit-mode.png`; re-record `demo-edit.gif` with a resize; update the "Edit a card" and section steps in `docs/user/dashboards.md`.

## Security considerations
No new request, input type or stored value: the sizes are the existing `w`, `h` and `span`, checked by the server as today. No open decision.

## Risks / open questions
- Narrow screens: a section is drawn at `min(span, visible columns)`, so resizing there works on the visible columns (drag and arrow keys start from and clamp at that count). A resize made on a narrow screen therefore stores at most the visible column count; a release without movement writes nothing.
