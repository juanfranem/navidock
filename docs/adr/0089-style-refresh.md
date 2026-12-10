# 0089 — Style refresh: more tokens, new style words, built-in glyphs for sections

Status: proposed (M22b, M22c). Extends [0057](0057-theme-style-options.md) and keeps its rule and that of [0011](0011-custom-css-and-theme-import.md): a theme carries words, never CSS or an address.

## Context
The default look is flat: cards without an edge on the page, one text size for almost everything, section titles without an icon, a page background that is a colour or one gradient. M22 asks for elevation, a stronger type scale, section icons and an "optional background image or gradient with translucent cards". Custom CSS must keep overriding everything, and theme files are downloaded from the internet, so a theme must still be unable to make a browser fetch anything.

## Decisions

### 1. Elevation and type scale are tokens, tuned in the default look
New custom properties on `:root`, used by the components instead of fixed values:
- `--shadow-1`, `--shadow-2`: a resting and a raised shadow built from `--border` and black with low alpha. `--card-shadow` (ADR 0057) now defaults to `--shadow-1`; the `raised` word maps to `--shadow-2`; `outline` is unchanged.
- `--text-xs` … `--text-2xl` (0.75, 0.8125, 0.9375, 1.125, 1.5, 2 rem) and `--weight-title`. Section titles, card titles, the header and big numbers use them; a sweep of every component is not part of this milestone, the tokens are the rule for new code.
- `--card-surface` (default `var(--card-bg)`) and `--card-backdrop` (default `none`): what a card face paints and its `backdrop-filter`.

ADR 0057 allows this ("the look of a word can be tuned in a release without touching saved themes"). It gives up that ADR's "the defaults draw exactly what was drawn before": the refresh changes the default look on purpose, and every documentation screenshot is regenerated. All rules stay inside `:where()`, so Custom CSS wins as before, and the themes guide lists the new variables.

### 2. New words, no image setting
- `cards` gains **`glass`**: `--card-surface` becomes the card colour at about 70 % opacity and `--card-backdrop` a blur. It is a word the user chooses, because blur is costly on a Raspberry Pi behind a wall tablet.
- `background` gains **`aurora`** (two soft blurs of the accent colour) and **`dots`** (a faint dot grid). Both are CSS gradients computed from the theme's own colours: no image file and no address.
- **A background picture stays a Custom CSS recipe.** The themes guide already documents it (`--page-bg: … url(…)`), and it is governed by the existing "Load icons from other sites" setting and the page's `img-src`. Options not taken: an image address inside the theme (a downloaded theme could then make every visitor's browser call another site, which ADR 0011 forbids), an image address in the dashboard settings (the same thing Custom CSS does, with a second place to configure it), and an upload endpoint (a new way to write files into the data directory; nothing in the roadmap needs it). `glass` works over that picture too.
- Adding words is a schema change (ADR 0057): the config schema version goes up by one (17 when this was written), with a migration that changes nothing. A theme file that uses one of the three new words states `"navidockTheme": 3`; versions 1 and 2 stay valid and may not use them, so an older NaviDock refuses the file by its version instead of by an unknown word.

### 3. Section icons are words too, drawn from one built-in glyph set
- `section.icon`: optional, one word of a fixed list (`sectionIcons` in `internal/config`, mirrored in the web validator, both run the same cases file). Config schema version up by one more (18 when this was written), no-op migration.
- The list is the integration categories of ADR 0070 plus general ones: `media`, `arr`, `downloads`, `network`, `server`, `monitoring`, `home`, `apps`, `info`, `other`, `link`, `star`, `folder`, `cloud`, `shield`, `camera`, `music`, `book`, `game`, `tools`, `chart`, `weather`, `news`, `calendar` (24).
- One file, `web/src/lib/icons/glyphs.ts`, holds the path data and one component, `Glyph.svelte`, draws it with `currentColor`. The same set is the icon of a category in the pickers and the fallback of a service without a logo ([0087](0087-service-logos.md)), so there is one icon vocabulary.
- The path data is copied from [Lucide](https://lucide.dev) (ISC licence; the icons it inherited from Feather are MIT), credited in `docs/about/licenses.md`. Options not taken: drawing 24 icons by hand (slow and uneven), an icon package as a dependency (the bundler would still need per-icon imports and the repository a new dependency for 24 paths), an emoji picker (emoji differ on every device and ignore the theme's colours; a user can still type one in the title).
- Cost: about 2.5 kB gzip in the initial chunk for the whole set, because sections are part of the view. M22c reports the measured number.

## Consequences
- Three theme-file versions exist; the import and export code picks the lowest version that can express the theme, as today for version 2.
- Adding a glyph is a schema change (both lists, the cases file, translations of its name).
- No new way to load anything from another site was added, so there is no security decision to take here. A background-picture field outside Custom CSS would be one; it is listed as an open option in the M22b spec, with the recommendation not to add it.

## Sources
- Lucide [licence](https://github.com/lucide-icons/lucide/blob/main/LICENSE) (ISC; MIT for the Feather-derived icons).
- [`backdrop-filter`](https://developer.mozilla.org/en-US/docs/Web/CSS/backdrop-filter) (MDN).
