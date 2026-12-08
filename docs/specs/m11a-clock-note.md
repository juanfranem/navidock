# M11a — Widgets: clock/date & note cards

## Goal
A board can show the time and date of any time zone and a short plain-text note, without connecting any service.

## Scope
- In: two host card types, `clock` and `note`, next to `link` ([ADR 0058](../adr/0058-host-widget-cards.md)); config validation and schema bump; forms in the card dialog; rendering in the browser with no request to the server; `en` + `es`; gallery entries (screenshot + docs) as M10a requires.
- Out (explicitly deferred): bookmarks (M11b), search (M11c); Markdown or links in notes; analogue clock; several time zones in one card; the `stat`/`tile` variants for these cards.

## Acceptance criteria
- [x] AC1: config schema version +1; a document with `clock` and `note` cards validates, older documents migrate unchanged, and `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows (Go table tests + migration test).
- [x] AC2: `clock` options: `timeZone` (empty = the viewer's zone; otherwise 1–64 chars of `A-Z a-z 0-9 _ + - /`), `hour` (`auto` | `12` | `24`, default `auto`), `showDate` (default true), `showSeconds` (default false), `label` (≤ 60 runes, optional). Unknown fields and bad values are refused with the existing error codes (Go table tests; shared cases with the TS validator when the repo already shares them for `link`).
- [x] AC3: `note` options: `title` (≤ 60 runes, optional), `text` (required, ≤ 2000 runes). Same checks.
- [x] AC4: the clock card shows the time (and date when on) formatted with `Intl.DateTimeFormat` in the UI language and the chosen zone, updates without reload (every second with seconds on, else on the minute), and stops its timer when removed (Vitest with fake timers for the formatting/tick logic; Playwright with a fixed clock).
- [x] AC5: an unknown time zone typed in the form is refused in the form (checked with `Intl.DateTimeFormat`), and a saved card whose zone the browser does not know shows a translated error state instead of breaking the board.
- [x] AC6: the note card renders its text as plain text keeping line breaks (`white-space: pre-wrap`), never as HTML (Playwright: a note containing `<img src=x onerror=…>` shows the characters and runs nothing), and scrolls inside the card when long.
- [x] AC7: both types appear in the "add card" picker and can be added, edited and removed in edit mode; no `/api/values` request is made for them (Playwright).
- [x] AC8: every new string is in `en` and `es`; no hard-coded user-facing text.
- [x] AC9: `docs/user/cards.md` and `docs/images/cards/` cover `clock` and `note`; the M10a docs test reads the host card types from the code so a future host type cannot be left out.
- [x] AC10: initial JS stays under 150 kB gzip; report the number. — *Done: 64.4 kB gzip (16 files preloaded by index.html).*

## Design notes
- Server: `cardTypes` in `internal/config/validate.go` gains the two types with `validate`/`canonical` functions as `link` has; export the list of host card types for the docs test. Time zones are checked by shape only on the server: the binary carries no time zone database and the browser is what renders.
- UI: `ClockCard.svelte`, `NoteCard.svelte` in `web/src/lib/components/cards/`, chosen by card type where `LinkCard` is chosen; form fields beside the link form. Pure formatting/tick helpers in a `.ts` file with unit tests.

## Security considerations
Note text is user input shown to every viewer: rendered as text only (Svelte text interpolation, no `{@html}`), length-capped. No outbound request, no secret. Nothing open.

## Risks / open questions
- `Intl.supportedValuesOf('timeZone')` is used only to suggest names (datalist) where the browser has it.
