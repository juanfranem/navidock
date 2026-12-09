# M11c — Widgets: web search card

## Goal
A board has a search box: type, press Enter, and the chosen search engine opens with the text.

## Scope
- In: host card type `search` ([ADR 0058](../adr/0058-host-widget-cards.md)) with a fixed list of engines plus a custom address, as decided in [ADR 0061](../adr/0061-m11-m14-security-decisions.md) Q1 = B; schema bump; `en` + `es`; gallery entry.
- Out (explicitly deferred): search suggestions (would send every keystroke to the engine), searching the board's own cards, several engines in one card, bang shortcuts.

## Acceptance criteria
- [x] AC1: schema version +1 with a no-op migration; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows.
- [ ] AC2: options: `engine` (one of `duckduckgo`, `google`, `bing`, `brave`, `startpage`, `kagi`, `qwant`, `ecosia`, `custom`; default `duckduckgo`), `url` (only with `custom`, required then), `newTab` (default true), `placeholder` (≤ 60 runes, optional). Unknown fields and values refused (Go table tests + shared cases with the TS validator).
- [ ] AC3: a custom `url` must be an absolute `http` or `https` address with a host, at most 500 characters, no user info, containing the placeholder `%s` exactly once, in the path or the query (not in the scheme or the host). Anything else, including `javascript:` and `data:`, is refused with `invalid_url` on the server and in the form (shared cases).
- [ ] AC4: the address opened is built in one pure function: the engine's fixed template (a table in the code, each `https`) or the custom one, with `%s` replaced by `encodeURIComponent(text)`. Unit tests cover every engine, text with `&`, `#`, `%`, spaces, quotes and non-ASCII, and prove the host of the result always equals the host of the template.
- [ ] AC5: the card is a form with one labelled text input and a submit button; Enter or the button opens the address (new tab with `noopener,noreferrer`, or the same tab when `newTab` is off); empty or blank text does nothing; the input is cleared after a search. The typed text is never sent to NaviDock's server (Playwright records requests) and is not kept in storage.
- [ ] AC6: the board's Content-Security-Policy is unchanged and the card works under it (Playwright under the real server's headers).
- [ ] AC7: the form (engine select; address field shown only for `custom`, with the `%s` hint) adds, edits and removes the card in edit mode; in edit mode the search box does not navigate.
- [ ] AC8: strings in `en` and `es` (engine names are proper nouns in a table, not translated); gallery page, screenshot and docs test cover `search`; the docs say the text goes straight from the browser to the engine.
- [ ] AC9: initial JS under 150 kB gzip; report the number.

## Design notes
Navigation uses `window.open(url, '_blank', 'noopener,noreferrer')` or `location.assign(url)` from the submit handler, not an HTML form `action`, so no `form-action` CSP change is needed. Engine templates live in one TS table mirrored by the Go list of engine ids (shared cases keep them equal).

## Security considerations
Decided in ADR 0061 Q1 = B. The custom address is set by whoever can edit the board, the same trust as a link card's URL: only `http`/`https`, the typed text can only fill the `%s` slot and is percent-encoded, so it cannot change the host or add a scheme. Opening with `noopener,noreferrer` keeps the engine from reaching the board's window or seeing its address. Nothing open.

## Risks / open questions
- None.
