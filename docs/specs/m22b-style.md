# M22b — Style: elevation, type scale, new backgrounds and glass cards

## Goal
The default dashboard has depth and a clear hierarchy of text, and a theme can choose translucent "glass" cards and two new page backgrounds.

## Scope
- In: shadow, text-size and card-surface tokens; the default look retuned with them; the words `glass` (cards), `aurora` and `dots` (background) in the server, the interface, the theme editor (`en` + `es`) and the themes guide; config schema bump; theme file version 3; regenerated pictures.
- Out (explicitly deferred): section icons (M22c); a background-picture setting (stays a Custom CSS recipe, see below); a sweep of every component's font sizes; card headers and big numbers (M22i).

## Acceptance criteria
- [ ] AC1: `theme.css` defines `--shadow-1`, `--shadow-2`, `--text-xs` … `--text-2xl`, `--weight-title`, `--card-surface` and `--card-backdrop`; the rules that set them from style words stay inside `:where()`.
- [ ] AC2: with the default theme a card's computed `box-shadow` is not `none`; with `cards: raised` it differs from the default; with `cards: outline` it is unchanged from today.
- [ ] AC3: section titles, card titles and the stat number use the text tokens (their computed font sizes follow a Custom CSS override of the token).
- [ ] AC4: the server and the web validator accept `cards: glass`, `background: aurora` and `background: dots`, and still reject any other word (shared `cases.json`).
- [ ] AC5: with `cards: glass` a card's background colour has alpha below 1 and its `backdrop-filter` is not `none`; with any other word both are as today.
- [ ] AC6: `aurora` and `dots` set `--page-bg` to a value that contains no `url(`; the page background changes with the theme's `bg` and `accent`.
- [ ] AC7: `config.CurrentVersion` goes up by one with a migration that leaves a document unchanged; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows.
- [ ] AC8: a theme that uses a new word is exported as `"navidockTheme": 3`; a version 1 or 2 file with a new word is refused; version 3 is refused if it has an unknown word; version 1 and 2 files still import.
- [ ] AC9: a saved Custom CSS that sets `--card-shadow: none` and `--text-lg` wins over the built-in values (e2e).
- [ ] AC10: the theme editor offers the new words with translated names in `en` and `es`.

## Design notes
- Decisions: [ADR 0089](../adr/0089-style-refresh.md) parts 1 and 2; rules inherited from [ADR 0057](../adr/0057-theme-style-options.md).
- Card faces paint `background: var(--card-surface)` and `backdrop-filter: var(--card-backdrop)`: one line in each card component (`LinkCard`, `IntegrationCard`, the host cards) and in `card.css`.
- Words: `styleOptions` in `internal/config/theme.go`, `STYLE_OPTIONS` in `web/src/lib/theme/tokens.ts`, `cases.json`, `theme.css`, `ThemeDialog.svelte`, i18n.
- Theme file version: `internal/server/themeimport.go` and the export in the theme editor choose the lowest version able to express the theme.

## Tests
- Go: table tests for the words, the migration and theme import versions (AC4, AC7, AC8).
- Vitest: `theme.spec.ts` (tokens present, defaults in sync, `:where()`), `validate.spec.ts` (words), theme export version.
- Playwright: `theme.e2e.ts` gains AC2, AC5, AC6; `customcss.e2e.ts` gains AC9.
- ui-verifier: the dashboard in the default theme, light and dark; each bundled theme; `glass` over `aurora`, `dots`, `gradient` and over a Custom CSS picture; text contrast of cards on every background; mobile width.

## Screenshots
Regenerate everything: `make screenshots` (all of `docs/images/*.png` and `docs/images/cards/`). Review the bundled example themes in `docs/images/theme-*.png`; one of them may adopt `glass` or `aurora` to show the words.

## Security considerations
No new input type: three more words in fixed lists, validated on the server like the existing ones. A theme file still cannot carry CSS or an address.

### Open security decisions
None needed for this milestone. One option was left out on purpose and would need the maintainer if wanted later:
- **A background-picture field in the interface** (an address in the settings, or an upload). Options: A) keep it as the documented Custom CSS recipe, governed by "Load icons from other sites" (today's behaviour); B) an address field in Settings → Appearance, stored outside the theme and under the same setting; C) upload into the data directory behind a new endpoint. **Recommendation: A.** B adds a second place for something Custom CSS already does; C adds a file-writing endpoint. Asked in [#206](https://github.com/juanfranem/navidock/issues/206); M22b ships A until answered.

## Risks / open questions
- `backdrop-filter` is slow on weak devices; it is opt-in and the guide says so.
- The default look changes for every existing install on upgrade; the changelog entry says how to get the old look (`--card-shadow: none` in Custom CSS).
