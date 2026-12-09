# M16c — Add-card picker by category

## Goal
**+ Add card** lists the card types grouped by the same categories as the docs catalog, with a search box to find one fast.

## Scope
- In: the catalog parser keeps each manifest's `category` (the API already serves it, ADR 0070); a pure grouping/filter function; the existing `TypePicker` dialog shows host cards first, then one titled group per category in `Categories` order, plugins and unknown categories under "Other" last; a search box; i18n `en` + `es`.
- Out (explicitly deferred): integration logos (ADR 0070: no logo files).

## Acceptance criteria
- [ ] AC1: `getCatalog` keeps a manifest's `category` and drops a non-string one.
- [ ] AC2: `groupEntries` returns groups in the order media, arr, downloads, network, server, monitoring, home, apps, info, other; an entry without a known category (a plugin) goes to "other"; empty groups are left out.
- [ ] AC3: with a query, `groupEntries` keeps only the entries whose card title, card type or integration id contains it, case-insensitively and ignoring surrounding spaces; no match gives no groups.
- [ ] AC4: the picker shows a titled heading per group (en and es titles, English ones equal the docs titles) and the host cards above them.
- [ ] AC5: typing in the labelled search box hides the host cards and groups that do not match, and shows a "No card matches" message when nothing does; clearing it brings everything back.
- [ ] AC6: the search box has an accessible name, takes focus when the picker opens, and picking a result still opens the card form (e2e).

## Design notes
- `web/src/lib/integrations/pickerGroups.ts`: `groupEntries(entries, query, label)` → `{ category, entries }[]`.
- Group titles: i18n keys `edit.category.<id>` and `edit.category.other` in `en.json`/`es.json`.
- The host cards stay a flat list at the top, filtered by title too.

## Security considerations
None: no new input reaches the server; the query only filters in memory.

## Risks / open questions
- Plugin manifests carry no category, so they all land under "Other".
