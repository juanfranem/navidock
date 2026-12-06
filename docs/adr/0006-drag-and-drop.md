# 0006 — In-house Pointer Events drag & drop for edit mode

## Context
Edit mode must reorder cards inside a section, move cards between sections, and reorder sections (ADR 0004: positions are list indices). It must work with mouse and touch (phones/tablets are common dashboard editors), be usable from the keyboard, and stay inside the JS budget (< 150 kB gzip initial; edit-mode code can be lazy-loaded). No heavy UI kits.

## Options
1. **Native HTML5 Drag and Drop API** (`draggable`, `dragstart`/`dragover`/`drop`): zero code to ship, but poor and inconsistent touch support, no control over the drag preview, and awkward to drive in tests.
2. **A library**: `svelte-dnd-action` (touch + keyboard support, mature, but its npm metadata targets Svelte 3/4 and it uses separate mouse/touch handlers, [repo](https://github.com/isaacHagoel/svelte-dnd-action)); SortableJS (framework-agnostic, mutates the DOM behind Svelte's back, ~tens of kB). Both add a dependency for a feature we can cover in a few hundred lines.
3. **In-house sortable on Pointer Events**: one Svelte action (`use:sortable`) using `pointerdown`/`pointermove`/`pointerup` with `setPointerCapture` and `touch-action: none` on the drag handle ([MDN Pointer Events](https://developer.mozilla.org/en-US/docs/Web/API/Pointer_events)), hit-testing drop targets with `document.elementsFromPoint`, and emitting a single `move(from, to)` intent. The DOM is never mutated directly; the action updates the draft document and Svelte re-renders.

## Decision
Option 3.
- The logic splits into a **pure reducer** `moveCard(doc, {from:{section,index}, to:{section,index}})` / `moveSection(doc, board, from, to)` (Vitest, table-driven, no DOM) and a **thin action** that turns pointer gestures into those calls (Playwright, mouse and touch emulation).
- Dragging starts only from a visible handle (on touch, scrolling elsewhere keeps working) after a small movement threshold (5 px) so taps still open the card editor.
- Keyboard alternative: focus the handle, `Space` to pick up, arrow keys to move, `Space` to drop, `Escape` to cancel; announced through an `aria-live` region with translated messages.
- Lives in the lazily-loaded edit-mode chunk.

## Consequences
- No dependency; the view-only path ships none of this code.
- We own edge cases (auto-scroll near viewport edges, drop into an empty section); they are listed as acceptance criteria in the M1c spec.
- The same action is reusable for reordering boards later if wanted.
