# M22c — Section icons

## Goal
A section can show an icon next to its title, chosen from a built-in set in the section's settings.

## Scope
- In: the glyph set and `Glyph.svelte`; `section.icon` in the config (server and web validation, schema bump); an icon picker in the section form; the icon in view and edit mode; the Lucide credit in `docs/about/licenses.md`; `en` + `es`.
- Out (explicitly deferred): custom or uploaded icons, emoji picker, icons for boards, using the glyphs in pickers (M22d, M22g, M22h).

## Acceptance criteria
- [x] AC1: `glyphs.ts` has exactly the 24 ids of [ADR 0089](../adr/0089-style-refresh.md) part 3, each with non-empty path data; `Glyph.svelte` draws an `<svg aria-hidden="true">` that uses `currentColor`.
- [x] AC2: the server accepts a section with `icon` set to one of the ids and rejects any other value with `invalid_format` at `boards.N.sections.N.icon`; the web validator gives the same answers (shared cases file).
- [x] AC3: `config.CurrentVersion` goes up by one with a no-op migration; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows; a section without an icon is stored without the key.
- [x] AC4: the section form has a labelled group of icon choices plus "None", usable with the keyboard, each choice with a translated accessible name.
- [x] AC5: a section with an icon shows it before its title in view mode and in edit mode; a section without a title shows no icon.
- [x] AC6: choosing an icon, saving and reloading keeps it; choosing "None" removes it (e2e).
- [x] AC7: `docs/about/licenses.md` credits Lucide (ISC, MIT for Feather-derived icons) under "Web interface", and the PR reports the initial JS (gzip) before and after.

## Design notes
- `web/src/lib/icons/glyphs.ts`: `export const GLYPHS: Record<GlyphId, string>` (24×24 path data, stroke icons), `GLYPH_IDS`. `Glyph.svelte` takes `id` and `size`.
- Go: `sectionIcons` next to the section type in `internal/config`; the list order is the picker's order.
- `SectionDialog.svelte` gains the picker (a radio group drawn as a grid of glyph buttons); `SectionValue` gains `icon?: GlyphId`.
- Names: i18n keys `icon.<id>`; the category ids reuse the `edit.category.<id>` texts.

## Tests
- Go: validation table and migration test (AC2, AC3).
- Vitest: `glyphs.spec.ts` (AC1, ids equal the Go list through the shared cases file), `validate.spec.ts` (AC2).
- Playwright: `edit.e2e.ts` gains AC4–AC6.
- ui-verifier: a board with icons on some sections, light and dark, grid and list sections, mobile width; the section form with the picker open; focus ring on the choices.

## Screenshots
Regenerate `dashboard-light.png`, `dashboard-dark.png`, `mobile.png`, `tablet.png`, `edit-mode.png` after adding icons to the sections of `web/screenshots/fixtures/board.json`; the example dashboards in `docs/examples/` may use them.

## Security considerations
One new config value from a fixed list, validated on the server. The glyphs are path data compiled into the app; nothing is loaded.

## Risks / open questions
- 24 glyphs cost about 2.5 kB gzip in the initial chunk (AC7 measures it).
