# M20c — Widgets: countdown & world clocks

## Goal
A board can count down to a date and show the time in up to 6 cities in one card, with no service and no network.

## Scope
- In: a new host card type `countdown`; a `zones` list on the existing `clock` card (world clocks, up to 6 cities); config validation, schema bump v15 (migration is a no-op); forms; `en` + `es`; docs and gallery image.
- Out (explicitly deferred): recurring or repeating countdowns, notifications at zero, counting up from a past date, analogue faces.

## Acceptance criteria
- [x] AC1: schema version +1 (v15, no-op migration; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows); `countdown` and `clock.zones` validate (Go table tests, migration test).
- [x] AC2: `countdown` options: `title` (≤ 60 runes, optional), `target` (required, `YYYY-MM-DDTHH:MM`, a real calendar date and time), `timeZone` (optional, same rules as the clock). Unknown fields and bad values are refused with the existing codes (shared cases `host-cases.json`, run by Go and Vitest).
- [x] AC3: `clock.zones`: 0–6 entries `{timeZone (required, clock zone rules), label (≤ 60 runes, optional)}`; more than 6 is `too_many`; `zones` together with a top-level `timeZone` is refused (shared cases).
- [x] AC4: countdown logic (Vitest, fixed dates): target in a zone becomes the right instant (incl. a DST zone); remaining time splits into days, hours, minutes; zero or past is "done".
- [x] AC5: the countdown card renders "N days H h M min" with `Intl` unit formatting in the UI language, updates every minute without reload, and shows a translated finished state at zero; an unknown zone shows a translated error (Playwright with a fixed clock).
- [x] AC6: a clock with `zones` renders one row per city (label or the zone's city name, time, date when on) with `Intl`, ticking like the single clock; a zone the browser does not know shows a row error (Vitest + Playwright).
- [x] AC7: `countdown` is in the "add card" picker; both widgets can be added and edited in edit mode, and no `/api/values` request is made (Playwright).
- [x] AC8: every new string is in `en` and `es`; `docs/user/cards.md`, `dashboards.md` and `docs/images/cards/countdown.png` cover them (docs test reads the option keys from the code).

## Design notes
- Choices: world clocks extend the `clock` card (`zones`) rather than add a type, as the roadmap says "a clock card with up to 6 cities". The countdown is a new type since it has no clock face.
- `target` is a wall-clock time (no offset) read in `timeZone`, or in the viewer's zone when empty, so "New Year" can mean each viewer's midnight or one fixed instant. Conversion uses `Intl.DateTimeFormat.formatToParts` (offset probing), no dependency. The server checks the shape and the calendar with `time.Parse`; only the browser knows zone names.
- Units use `Intl.NumberFormat` `style: 'unit'`, so no plural strings are needed.
- `zones` and `timeZone` are exclusive to avoid a silently ignored field; the dialog hides the single zone field once a city is added.

## Security considerations
Pure browser rendering of user text (Svelte interpolation, length-capped). No outbound request, no secret. Nothing open.

## Risks / open questions
- A wall-clock time that does not exist (DST gap) resolves with the offset from before the change (the "compatible" rule), e.g. 02:30 on the spring-forward day in Madrid is 03:30.
