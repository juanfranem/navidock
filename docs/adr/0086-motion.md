# 0086 — Motion: CSS first, Svelte for what mounts and moves, durations as tokens

Status: proposed (M22a). Extends [0057](0057-theme-style-options.md): the new custom properties follow the same rules as the style tokens.

## Context
The interface has almost no motion: two `@keyframes` (a skeleton pulse, a spinner), each with its own `prefers-reduced-motion` rule. M22 asks for a staggered card entrance, a hover lift, animated numbers and bars, skeletons, dialog transitions and smooth drag and drop, and later parts add toasts, a side panel and a two-step picker. The limits: initial JavaScript under 150 kB gzip, no animation library (Svelte's own `transition`/`animate`/`motion` only), `prefers-reduced-motion` honoured, Custom CSS still able to override, and end-to-end tests and documentation screenshots that stay deterministic.

## Options
1. **Svelte transitions everywhere** (`in:fly` with a delay per card, `transition:` on dialogs). One mechanism, but it runs in JavaScript on the dashboard's first paint, puts `svelte/transition` in the initial chunk, and Svelte does not turn transitions off for reduced motion by itself.
2. **CSS only.** Free in JavaScript and off the main thread, but CSS cannot animate an element that is being removed from the page, a keyed list that reorders, or a number.
3. **CSS first, Svelte where CSS cannot do it, one set of duration tokens for both.**

## Decision
Option 3.

### Tokens
Defined once on `:root` in `web/src/lib/theme/theme.css`:

| Token | Default | Used for |
|---|---|---|
| `--motion-fast` | `120ms` | hover, press, focus |
| `--motion-base` | `200ms` | dialogs, panels, toasts, bars, drag and drop |
| `--motion-slow` | `400ms` | card entrance, number changes |
| `--motion-stagger` | `30ms` | the delay between one card's entrance and the next |
| `--ease-out` | `cubic-bezier(0.2, 0, 0, 1)` | everything that enters or settles |

A single rule, `@media (prefers-reduced-motion: reduce) { :root { … } }`, sets the four durations to `0s`. No component writes its own reduced-motion rule any more (the two existing ones are replaced by the tokens). Custom CSS is linked after the app's stylesheet, so a user can slow motion down or turn it off with the same tokens; the themes guide gets that recipe. No theme option is added: nothing in the roadmap needs motion per theme, and a word can be added later (ADR 0057).

### Who animates what
| Effect | Mechanism |
|---|---|
| Card entrance, staggered | CSS `@keyframes` on `.cell` (opacity and a short rise), `animation-delay: calc(min(var(--i), 12) * var(--motion-stagger))`, `--i` = the card's index on the board. Runs when the element is created (page load, board change), never on a data refresh, never in edit mode. |
| Hover lift | CSS `transition` on `transform` and `box-shadow`, inside `@media (hover: hover)`. Only cards whose whole face is a link or button move; the others only change shade. |
| Bars (progress, gauge, disk) | CSS `transition` on the fill. |
| Skeleton | one shared CSS shimmer class in `card.css`, replacing the pulse in `IntegrationCard`. |
| Dialogs | CSS `@keyframes` on `dialog[open]` and `dialog[open]::backdrop`. Entrance only: the dialogs are destroyed on close, and an exit animation would need every dialog to delay its own removal. |
| Numbers | `Tween` from `svelte/motion` between two successive values. The first value is shown at once (no count-up from zero); screen-reader text and the tooltip always carry the final value. |
| Drag and drop reorder | `animate:flip` from `svelte/animate` on the keyed cells and sections of edit mode (lazy chunk). |
| Things that mount and unmount (toasts, side panel, picker steps) | `transition:fade` / `transition:fly` from `svelte/transition`, in the chunks of those features. |

### One source for durations
`web/src/lib/motion/motion.ts` exports `parseDuration(text): number` (pure: `"200ms"`, `"0.2s"`, `"0s"` → milliseconds) and `motionMs(token: 'fast' | 'base' | 'slow'): number`, which reads the token from `getComputedStyle(document.documentElement)`. Every Svelte `transition`, `animate` and `Tween` takes its duration from `motionMs`. Reduced motion and Custom CSS therefore act on JavaScript-driven motion too, with no second `matchMedia` path.

### Tests and screenshots
The Playwright configs for e2e, screenshots and the docs check set `reducedMotion: 'reduce'`, so existing tests and pictures do not depend on timing. One e2e file opts back into `no-preference` to prove the animations exist, and proves they are off under `reduce`. The demo GIFs and the tour video keep motion on.

## Consequences
- New components must use the tokens and `motionMs`; a fixed duration ignores reduced motion and Custom CSS.
- `svelte/motion` (`Tween`) enters the initial chunk; `svelte/transition` and `svelte/animate` stay in lazy chunks unless a view-mode component needs them. M22a reports the measured initial JS.
- Dialogs have no exit animation. If one is wanted later, it is a change to the shared dialog wrapper only.
- `animate:flip` moves elements under the pointer while dragging; the sortable action must not treat a cell that is still animating as a new drop target (M22a tests it).

## Sources
- Svelte: [`svelte/motion`](https://svelte.dev/docs/svelte/svelte-motion), [`svelte/animate`](https://svelte.dev/docs/svelte/svelte-animate), [`svelte/transition`](https://svelte.dev/docs/svelte/svelte-transition).
- [`prefers-reduced-motion`](https://developer.mozilla.org/en-US/docs/Web/CSS/@media/prefers-reduced-motion) (MDN); Playwright [`reducedMotion`](https://playwright.dev/docs/api/class-testoptions#test-options-reduced-motion).
