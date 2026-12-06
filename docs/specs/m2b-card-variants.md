# M2b — Card variants & list sections

## Goal
Users choose how each card looks (compact or tile) and can turn a section into a dense list instead of a grid ([ADR 0010](../adr/0010-card-variants-and-section-layout.md)).

## Scope
- In: schema v5 (card `variant`, section `layout`), shared variant/layout stylesheet, `tile` variant, `list` section layout in view and edit mode, form fields, en/es strings.
- Out (explicitly deferred): `stat`/glance variant (M4, needs integration values), per-board or global default variant, custom row heights.

## Acceptance criteria
- [x] AC1 (Go): Schema v5 adds optional card `variant` (`"compact"` | `"tile"`) and section `layout` (`"grid"` | `"list"`); `migrate v4→v5` is a no-op; a v4 fixture loads, is rewritten as v5 with `config.v4.bak`; omitted values stay omitted in the canonical form.
- [x] AC2 (Go): any other `variant` / `layout` value → `invalid_format` at `boards[i].sections[j].cards[k].variant` / `boards[i].sections[j].layout`. No client mirror: the forms only offer valid values (selects), so a mirror would be code used by tests alone; the server stays the authority.
- [x] AC3 (Playwright): every card wrapper has `data-type` and `data-variant` (`compact` when omitted); a `tile` card renders its icon above its label (icon box bottom ≤ label top) and centred, with nothing clipped even in a one-row cell; a `compact` card looks as today (existing e2e tests keep passing unchanged).
- [x] AC4 (Playwright): a `list` section has `data-layout="list"`, renders its cards in one column at full section width, each row shorter than `--row-h`, regardless of card `w`/`h`; switching the section back to grid restores the previous sizes (the file still has them).
- [x] AC5 (Playwright): the card form has a translated "Style" choice (Compact / Tile); the section form has a translated "Layout" choice (Grid / List); changes preview in the draft and persist on Save; the width/height fields are hidden for cards in a list section.
- [x] AC6 (Playwright): keyboard and pointer reordering (M1c) work inside a list section, and moving a card from a list section to a grid section keeps its `w`/`h`.
- [x] AC7: all new strings in `en` and `es`; no CSP violation in the suite; initial JS size reported in the PR.

## Design notes
- Go: `Card.Variant string \`json:"variant,omitempty"\``, `Section.Layout string \`json:"layout,omitempty"\``; enum checks in `Validate`; `CurrentVersion = 5`.
- Web: one shared stylesheet (`web/src/lib/components/cards/card.css`, imported once by the layout) keyed on `.section[data-layout]`, `.cell[data-variant]` and a `.card-face` class on the view card and the edit-mode face; it overrides the components' own scoped styles (which keep the compact look). In a list section the `.cards` grid becomes one column with `grid-auto-rows: auto` and cells ignore `--w`/`--h`.
- `tile`: column flex, larger icon (3rem, shrunk in a one-row cell so it fits), centred one-line label.
- List rows reuse the `compact` inner layout with reduced padding; a `tile` card in a list section renders as compact (documented, keeps rows uniform).
- Edit mode (`EditBoard.svelte`) renders the same `data-layout`; `sortable.ts` already works from element rectangles, so only the container style changes.

## Security considerations
None new: enum values only, validated server-side; no outbound requests, no CSP change.

## Test strategy
- Go table tests (`variant_test.go`); the v4→v5 migration and backup are covered by the existing per-version loop in `migrate_test.go`.
- Playwright with seeded configs measuring bounding boxes; existing drag & drop tests duplicated for a list section.

## Risks / open questions
- If M2b is implemented before M2a, swap the schema versions (each sub-milestone bumps by one; order in the roadmap is M2a → M2b).
