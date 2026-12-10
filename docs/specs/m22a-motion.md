# M22a — Motion

## Goal
The dashboard moves a little: cards arrive one after another, link cards lift under the pointer, bars and numbers change smoothly, dialogs fade in and cards slide while being dragged. Visitors who ask for reduced motion get none of it.

## Scope
- In: the motion tokens and the reduced-motion rule; card entrance; hover lift; bar and number transitions; one shared skeleton; dialog entrance; `animate:flip` in edit mode; `motion.ts`; Playwright configs run with reduced motion; a "turn motion off" recipe in the themes guide.
- Out (explicitly deferred): elevation and type scale (M22b), toasts and panels (they reuse these tokens later), exit animations for dialogs, a motion option in the theme.

## Acceptance criteria
- [x] AC1: `theme.css` defines `--motion-fast`, `--motion-base`, `--motion-slow`, `--motion-stagger` and `--ease-out`; under `prefers-reduced-motion: reduce` the four durations compute to `0s`. No other file in `web/src` has a `prefers-reduced-motion` rule.
- [x] AC2: `parseDuration` returns milliseconds for `"200ms"`, `"0.2s"`, `"0s"`, `" 120ms "` and `0` for an empty or unknown text.
- [ ] AC3: on a board with several cards, each `.cell` has an entrance animation and a later card has a larger `animation-delay` than an earlier one, capped at 12 steps; in edit mode cells have no entrance animation.
- [ ] AC4: with reduced motion, a card's computed `animation-duration` and a link card's `transition-duration` are `0s`.
- [ ] AC5: hovering a link card changes its `transform`; a card that is not a link or button does not move.
- [ ] AC6: when a `counts`/`stat` number changes between two polls the shown text passes through intermediate values and ends on the new one; the first value appears at once; the accessible text is always the final value.
- [ ] AC7: one skeleton class in `card.css` is used by integration cards while loading (the `pulse` keyframes in `IntegrationCard.svelte` are gone).
- [ ] AC8: an opened dialog and its backdrop have an entrance animation that uses `--motion-base`.
- [ ] AC9: moving a card with the pointer and with the keyboard still ends in the same place as before (existing drag-and-drop e2e tests pass with motion on), and the cards between origin and target animate to their new place.
- [x] AC10: the PR reports initial JS (gzip) before and after; it stays under 150 kB.

## Design notes
- Decision and the full table of "who animates what": [ADR 0086](../adr/0086-motion.md).
- `--i`: `Board.svelte` passes each section the number of cards before it; `Section.svelte` sets `style:--i` on `.cell`.
- Numbers: the tween lives in one place (`CountNumber.svelte` and the stat number of `StatView.svelte` share a small `tweened.svelte.ts` helper built on `Tween` from `svelte/motion`, duration from `motionMs('slow')`).
- Bars: `ProgressView`, `GaugeView`, `StatusView` fills get `transition: width var(--motion-base) var(--ease-out)` (or `transform` where the fill is scaled).
- Dialog entrance: global rules for `dialog[open]` and `dialog[open]::backdrop` in `theme.css`.
- Edit mode: `animate:flip={{ duration: motionMs('base') }}` on the keyed `.cell` and `.section` blocks of `EditBoard.svelte`; `sortable.js` ignores drop targets that are mid-animation if oscillation shows up.

## Tests
- Vitest: `motion.spec.ts` (AC2); `theme.spec.ts` gains the token list and the single reduced-motion rule (AC1, by reading the CSS files); tween helper with fake timers (AC6).
- Playwright: `playwright.config.ts`, `playwright.screenshots.config.ts` and `playwright.docs.config.ts` set `reducedMotion: 'reduce'`. New `motion.e2e.ts` uses `test.use({ reducedMotion: 'no-preference' })` for AC3, AC5, AC8, AC9 and a `reduce` block for AC4. Existing `edit.e2e.ts` drag tests stay green.
- ui-verifier: the dashboard (dark and light, desktop and mobile width) loading and after a poll; a dialog opening; dragging a card across sections; the same with the system set to reduced motion.

## Screenshots
None regenerated: the pictures are taken with reduced motion and the resting look does not change. `docs/user/themes.md` gets the recipe.

## Security considerations
None: CSS and client-side animation only; no input, request or stored value is added.

## Risks / open questions
- `animate:flip` under an active pointer drag can make the drop target flicker; AC9 guards it.
- Entrance animation on a board with 100+ cards: the 12-step cap keeps the last card under half a second.
