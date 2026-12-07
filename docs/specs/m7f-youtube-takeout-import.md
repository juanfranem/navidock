# M7f — YouTube: import subscriptions from Google Takeout

Design: [ADR 0040](../adr/0040-youtube-channel-feeds.md) (channel feeds, no key); fields [ADR 0015](../adr/0015-integration-settings-schema.md). Depends on M7a. Independent of the open M7 security questions: no key, no OAuth, nothing uploaded.

## Goal
A user editing a YouTube card picks the `subscriptions.csv` from their Google Takeout export and the channel ids of their subscriptions fill the card's "Channels" list, without typing them one by one.

## Scope
- In: a field hint `import` in the integration field schema (Go `Field.Import`, value `youtube-takeout`, allowed only on a `list` of `text`), set on the `youtube.videos` `channels` field; an "Import from Google Takeout" action under that list in the card form; a browser-side CSV reader and merge (lazily loaded); `en`/`es` texts; README line.
- Out (explicitly deferred): splitting more than 50 channels into several cards (the form edits one card; the overflow is reported instead and can be handled by hand); the older Takeout `subscriptions.json`; Data API / OAuth import of the user's own subscriptions (Q2); choosing which channels to import (the user deletes rows afterwards).

## Acceptance criteria
- [ ] AC1: `integration.Field` has `Import string \`json:"import,omitempty"\``; `CheckManifest` accepts `import: "youtube-takeout"` on a `list` of `text` and reports `cards[i].fields[j].import` with `unknown_type` for any other value or for any other field type/items; the `youtube.videos` `channels` field declares it and `GET /api/integrations` lists it.
- [ ] AC2: `parseTakeout(text)` (Vitest, fixtures in `web/src/lib/integrations/testdata/`) reads RFC 4180 CSV — UTF-8 BOM, CRLF or LF, quoted fields with commas, doubled quotes and line breaks — and returns the channel ids in file order, deduplicated. The id of a row is the first cell that is exactly `UC` + 22 of `[A-Za-z0-9_-]` (surrounding spaces trimmed), so the header text does not matter: the English (`Channel Id,Channel Url,Channel Title`) and Spanish (`ID del canal,URL del canal,Título del canal`) exports give the same ids. A first row with no id is the header; later non-empty rows with no id are counted as `skipped`; blank lines are ignored. A file with no id at all is an error `no_ids`.
- [ ] AC3: `mergeChannels(current, ids, max)` drops blank rows of `current`, appends the ids not already present (an existing row counts as present when it is the id or a `youtube.com/channel/<id>` address), stops at `max` (50) rows and returns `{ rows, added, duplicates, overflow }`; existing rows are never removed or reordered.
- [ ] AC4: `readTakeout(file)` refuses a file over 1 MiB with `too_large` without reading it, and reads the file only in the browser (`File.text()`); nothing is sent to the server until the user saves the card, and then only the ids as ordinary options.
- [ ] AC5: the card form shows, for a list field with `import: "youtube-takeout"`, a button "Import from Google Takeout" (es: "Importar de Google Takeout") that opens a file picker limited to `.csv`; after a file is read a polite live region (`role="status"`) reports, in the current language, how many channels were added, how many were already listed, how many rows were skipped and how many did not fit the limit of 50; errors (`too_large`, `no_ids`, unreadable file) are reported in the same region. The importer code is loaded only when a file is chosen.
- [ ] AC6: Playwright on the real server: in a new YouTube card, importing a generated Spanish-header CSV (BOM, CRLF, a quoted title with a comma, a duplicate) fills the Channels list with the ids, the card saves with exactly those ids; importing a file with 52 ids into a card that already has one id fills 50 rows and reports 3 not added; a non-Takeout file reports the "no channel ids" message and leaves the list unchanged.

## Design notes
- Extension point: a manifest hint rather than a check on `manifest.id === 'youtube'` in the form, so the generic `SchemaForm` stays free of integration names and the server stays the place that says what a field is. The hint only selects a browser-side reader; a plugin that sets it gets the same harmless button. The value set is closed (`youtube-takeout`) so the UI never runs code named by a manifest.
- `web/src/lib/integrations/takeout.ts`: `parseTakeout`, `mergeChannels`, `readTakeout`, a small hand-written CSV state machine (no dependency). Imported with `import()` from `SchemaForm` on file selection, so it stays out of the initial JS.
- The ids go into the list exactly as the user would type them; the server's existing validation (M7a AC3) still checks them on save.
- Messages are host strings (`form.takeout.*`) in the main dictionaries: they belong to the form, not to the integration's manifest texts.

## Security considerations
- The file never leaves the browser: it is read with `File.text()`, only strings matching the channel id pattern are kept, and they reach the server only as card options on save (validated there as in M7a). Titles and URLs from the file are discarded, never rendered as HTML.
- Bounded work: files over 1 MiB are refused before reading; at most 50 rows end up in the field.

## Risks / open questions
- Takeout's CSV layout may change; detecting the id by pattern instead of header/position keeps localised and reordered exports working.
