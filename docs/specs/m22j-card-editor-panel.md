# M22j — Card editor as a side panel with preview

## Goal
Editing a card happens in a panel at the side of the board, with a preview of the card that changes while the user types, and its size is chosen by clicking a small grid instead of typing two numbers.

## Scope
- In: the card form shown as a right-hand panel (full-width sheet on mobile); a live preview on top of the form; the visual size picker; `en` + `es`.
- Out (explicitly deferred): previewing an integration card that was never saved with live data (it shows the card's picture); resizing by dragging on the board; the section and board forms (they stay centred dialogs).

## Acceptance criteria
- [x] AC1: the card form opens as a modal panel on the right edge, as high as the window, and as a full-width sheet under 40rem; Escape and the close button cancel it, focus is trapped while open and returns to the card that opened it.
- [x] AC2: `previewSource(card, saved, hasValue)` returns `options` for link and other host cards, `value` for an integration card that is saved and has a last value, and `picture` otherwise (table test).
- [ ] AC3: for a link card, typing the title, changing the icon or the colour updates the preview on each change, before Apply.
- [ ] AC4: for a saved integration card the preview shows its last received value with the options being edited (for example `hideTitle` or a row limit); for a new one it shows the card's picture with a "Preview after saving" note.
- [ ] AC5: the preview makes no request of its own (request log), is `inert` and is hidden from the accessibility tree except for a label "Preview".
- [ ] AC6: the size picker is a 4×4 grid in a `radiogroup` labelled "Size"; clicking or using the arrow keys picks width × height, the choice is announced as text ("2 × 1"), sizes outside the card type's limits are disabled, and the picker is not shown in list sections.
- [ ] AC7: Apply and Cancel behave as before: Apply changes the draft, Cancel leaves it untouched; every existing card-form e2e scenario passes.
- [ ] AC8: the panel slides in with the motion tokens and appears at once with reduced motion.

## Design notes
- `FormDialog.svelte` gains `variant: 'dialog' | 'panel'`; the panel is still a modal `<dialog>` (focus trap and Escape for free), only its position and entrance change. Motion: [ADR 0086](../adr/0086-motion.md).
- `CardPreview.svelte` renders the card body component used by the dashboard with a card object built from the form state; the last value comes from the existing `valuesState`; pictures from `cardPicture` ([ADR 0090](../adr/0090-card-pictures-in-the-app.md)).
- `SizePicker.svelte`; limits from the manifest's existing min/max size fields; `previewSource` in `web/src/lib/edit/preview.ts`.

## Tests
- Vitest: `preview.spec.ts` (AC2); size picker logic `sizeFromKey(current, key, limits)` (AC6).
- Playwright: `edit.e2e.ts` and `integrations.e2e.ts` card-form cases (AC1, AC3–AC7); one case with motion on for AC8.
- ui-verifier: the panel for a link card, a saved integration card and a new one; light and dark; desktop, tablet and mobile width; a long form (many options) scrolls inside the panel with the preview and buttons reachable; keyboard only; screen-reader names of the size picker.

## Screenshots
Regenerate `card-form.png` and `edit-mode.png`; re-record `demo-edit.gif` and `tour.mp4`; update the "Edit a card" steps in `docs/user/dashboards.md` (size is picked on a grid).

## Security considerations
The preview shows data already in the page and asks the server nothing; no new input, endpoint or stored value. No open decision.

## Risks / open questions
- A card body rendered outside the grid may size itself differently; the preview box sets the same custom properties as a grid cell of the chosen size.
