# 0010 — Card variants and list sections

## Context
M2 asks for card styles "tile, compact, list, glance/stat". Cards sit in a CSS Grid with a fixed row height (`--row-h`) and `w`/`h` grid units (ADR 0004). In other dashboards a list-vs-grid choice applies to a whole group of items, and "stat" widgets show a value that comes from an integration.

Two of the four styles do not fit "a card variant" cleanly:
- **list**: a list row should be short (auto height), but a grid cell is always `h × --row-h` tall. A per-card "list" would just be a small card in a tall cell.
- **glance/stat**: shows a big value with a label. No card type has a value until integrations exist (M4); designing the value contract now would be speculative.

## Options
1. **Card-level `variant` for everything** (`tile|compact|list|stat`). Simple model, but `list` cannot be dense in a fixed-row grid and `stat` has nothing to show.
2. **Card-level `variant` for the inside of a card + section-level `layout` for grid vs list; `stat` with M4.** Each concept lives where the layout engine can honour it.
3. Board-wide style switch only. Too coarse: users mix a list of bookmarks with app tiles on one board.

## Decision
Option 2, schema **v5** (migration 4→5 is a no-op):
- Card `variant` (on the card, not in `options`, so every future card type gets it): `"compact"` (default when omitted: icon left, label right, today's look) or `"tile"` (large icon above a centred label). Other values → `invalid_format` at `….cards[k].variant`.
- Section `layout`: `"grid"` (default when omitted) or `"list"`: one column, rows of automatic height, card `w`/`h` kept in the file but ignored while the section is a list (switching back restores the grid sizes).
- Card shell styles (background, padding, radius, hover) move into a shared stylesheet keyed on `data-variant`, so card types only render their content. Card wrappers carry `data-type` and `data-variant` attributes (used by tests; also the natural hooks for M2c custom CSS if it is approved).
- **`stat`** is added in M4 together with the integration value contract; the roadmap's M4 entry lists it.

## Consequences
- M2b ships two card variants plus list sections, which covers tile, compact and list; glance/stat moves to M4.
- Adding a variant later is a new enum value plus CSS, with a schema bump per ADR 0004.
- `w`/`h` editing is hidden for cards in list sections, so the form shows only what has an effect.
