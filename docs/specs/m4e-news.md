# M4e — Integrations: news (RSS/Atom)

Design: [ADR 0014](../adr/0014-integration-contract.md)–[0018](../adr/0018-integration-network-and-access.md). Answers used: [ADR 0019](../adr/0019-m4-security-decisions.md) **Q3 = B** (link-status rules + no local after public), **Q5 = A** (plain text only, no images), **Q6 = A** (no TLS skip for feeds). Depends on M4c; independent of M4d (feeds need no secret and no connection).

## Goal
A user adds a "News" card with one or more RSS/Atom feed URLs and sees the newest items as plain text links; the `stat` variant shows how many items arrived in the last 24 hours.

## Scope
- In: `internal/integration/news` (manifest, fetch, RSS 2.0 + Atom 1.0 parsing, merge/sort/dedupe, HTML → text); `internal/integration/textenc` (ISO-8859-1, ISO-8859-15, Windows-1252 → UTF-8; shared with M4f, created by whichever lands first); `NoLocalAfterPublic` on integration fetches if M4d1 has not already turned it on; registration in `builtin.All()`; `en`/`es` texts; handcrafted fixtures; the `new-integration` skill (`.claude/skills/new-integration/SKILL.md`) documenting the recipe with this package as the example.
- Out: RSS 0.9x/1.0 (RDF) and JSON Feed (`invalid_response`); thumbnails and HTML content (Q5 = A); conditional GET (`ETag`/`If-Modified-Since`); feed discovery from an HTML page; per-card refresh interval; TLS skip (Q6 = A).

## Acceptance criteria
- [x] AC1: manifest `news` with card `news.feed`: fields `sources` (`list` of `url`, required, `maxItems` 10) and `limit` (`number`, 1–50, default 10); view `list`, `stat: true`, TTL 15 min, default size 2×3; labels in `en` and `es`; registry and `GET /api/integrations` include it. A card saved through `PUT /api/config` on the real server is accepted (first end-to-end save of an integration card).
- [x] AC2: RSS 2.0 fixture → items with `title`, `url` (`link`, else `guid` when `isPermaLink` is not `false` and it is an http/https URL), `time` from `pubDate` (RFC 822/1123 with numeric or named zones, 2- or 4-digit year, optional weekday; unparseable → no time), `summary` from `description`, `source` = channel `title`.
- [x] AC3: Atom 1.0 fixture → `title` (text or html type reduced to text), `url` from `link rel="alternate"` (or a link without `rel`) resolved against the feed URL (relative links), `time` from `updated` else `published` (RFC 3339), `summary` from `summary` else `content`, `source` = feed `title`.
- [x] AC4: HTML in titles/summaries is reduced to text: tags removed, `<script>`/`<style>` contents dropped, `<br>`/`<p>` become spaces, entities decoded with `html.UnescapeString`, whitespace collapsed, then `CheckValue` limits (title ≤ 300, summary ≤ 500, source ≤ 100). Items without a title are skipped; links other than http/https are dropped (item kept without link).
- [x] AC5: encodings: UTF-8 (with or without BOM), ISO-8859-1 and Windows-1252 fixtures (declared in the XML prolog) decode to the same text; any other declared encoding → `invalid_response`. XML with an external entity or DTD is not expanded (`encoding/xml` default) and HTML named entities in content are accepted (`Decoder.Entity = xml.HTMLEntity`).
- [x] AC6: several sources are fetched at most 2 at a time within one card fetch under the 20 s deadline; items are merged, de-duplicated by URL (else title + source), sorted by time descending (items without time after dated ones, in feed order) and cut to `limit`. If at least one source succeeds the value is served; if all fail, the first source's error code is returned. Each body is read with `ReadBody(resp, 2 MiB)` (larger → `invalid_response`).
- [x] AC7: status mapping: 401/403 → `upstream_unauthorized`, 429 → `upstream_rate_limited`, other non-2xx → `upstream_status`, non-feed XML or HTML → `invalid_response`; redirects (≤ 3) are followed; a public feed redirecting to a loopback/private address → `blocked_address` (Q3 = B), a feed typed with a LAN/loopback address works.
- [x] AC8: `stat`: `value` = number of merged items whose time is within 24 h of `env.Now` (as text), no unit, `label` = the feed title when there is one source, omitted otherwise.
- [x] AC9: `go test -race ./...`, lint, and a Playwright flow against the real server (add a News card pointing at a local fixture server started by the test, see items) pass; the `new-integration` skill exists and lists: package layout, manifest + i18n, fixtures from official docs, `httptest` tests, registration, connection step (if M4d is merged; otherwise added by M4f).

## Design notes
- `news.New()` for production; tests use the same constructor (the feed URL is the card option, so `httptest` URLs work directly).
- Parsing: one `xml.Decoder` per body with `CharsetReader = textenc.Reader`, `Strict = true`, `Entity = xml.HTMLEntity`; decode into small structs for `rss/channel/item` and Atom `feed/entry` (namespace `http://www.w3.org/2005/Atom`); root decides the format.
- HTML → text: a small tokenizer over the string (state machine for tags, comments, `<script>`/`<style>`), ~80 lines with table tests; output is text rendered by Svelte as text, so imperfect stripping is cosmetic, never a security issue.
- `textenc.Reader(label string, r io.Reader) (io.Reader, error)`: labels `utf-8`, `iso-8859-1`/`latin1`, `iso-8859-15`, `windows-1252`/`cp1252` (case-insensitive); tables for the 8 ISO-8859-15 and 27 Windows-1252 code points that differ from Latin-1.

## Security considerations
- Q3 = B: user URLs follow the link-status rules (link-local and cloud metadata refused after DNS) plus no local address after a public one; only saved cards are fetched; adding a card needs write access.
- Q5 = A: only plain text, item links http/https only (`rel="noopener noreferrer"`, already in M4c), no images or other remote resources.
- Q6 = A: no TLS-skip option on news cards.
- XML: no DTD/external entity expansion; size cap per source; at most 10 sources × 2 MiB, 2 at a time per card.

## Test strategy
- Fixtures in `internal/integration/news/testdata/`, handcrafted from the [RSS 2.0 specification](https://www.rssboard.org/rss-specification) and [RFC 4287 (Atom)](https://www.rfc-editor.org/rfc/rfc4287) examples: `rss2.xml`, `rss2-latin1.xml`, `rss2-cp1252.xml`, `atom.xml` (relative links, html/xhtml text constructs), `html-entities.xml`, `rss1-rdf.xml` (refused), `not-a-feed.html`, `invalid.xml`.
- `httptest` servers serve them; redirect tests use two servers. No network.

## Implementation notes
- `integration.StatusError` moved out of the plugin runtime so built-in integrations share it.
- `textenc` also passes `us-ascii` through (a subset of UTF-8); every other label is refused.
- RSS must declare `version="2.x"`; 0.9x is refused like RDF.
- Named RFC 822 zones are mapped to offsets by hand: Go would give unknown abbreviations a zero offset. RFC 3339 in `pubDate` is accepted too.
- `stat` counts items dated after `now − 24 h`, so a feed whose clock runs ahead still counts as recent.
- Values stay under the fetcher's 64 KiB cap: summaries are dropped from the end first, then items.
- Built on M4d1 (#52), which already turns on `NoLocalAfterPublic` with one client per fetch.
- With a built-in integration, "+ Add card" on the real server now asks for the type first; `edit.e2e.ts` picks "Link".

- Review fixes (PR #54):
  - An empty `<link/>` or `href=""` is no link (it resolved to the feed's own URL and made items look like duplicates); the RSS `guid` fallback applies.
  - The parser reads the XML as a token stream and keeps only the elements a card shows: at most 100 items per source, 64 KiB of text per element, no attributes or inner markup kept. Before parsing, a quote-aware scan (comments, CDATA, declarations skipped) refuses a tag with more than 256 attributes or nesting deeper than 64: `encoding/xml` holds a tag's attributes and every open element at once. A 2 MiB hostile body now peaks under 24 MiB above the start (it was ~160 MiB); the test samples the heap during the parse. Script and style inside Atom xhtml are dropped like in HTML. A declaration with an internal subset or nested markup (`<!DOCTYPE x [ … ]>`, `<!DOCTYPE x <!-- … -->>`) is refused: encoding/xml and XML end it at different places, which could hide the rest of the body from the scan.
  - Each source gets its own client (`Env.NewHTTP`), so "no local address after a public one" (Q3 = B) follows each typed URL's redirects: a public and a LAN feed can share a card, and neither can redirect from a public address into the LAN. This is how the rule already reads per redirect chain; sources are unrelated URLs the user typed.

## Risks / open questions
- Private feeds (FreshRSS, Miniflux, Nextcloud News) often carry a token in the URL (`?token=`, `user:pass@`). Like link card URLs, feed URLs are plain card options in `config.json`. Moving such tokens into the secrets store is left to the connections work (M4d2/M4d3): a feed connection with a secret query parameter would be additive.
- Some feeds are not well-formed XML; with `Strict = true` they show `invalid_response`. Relaxing later is additive.
- The real-server Playwright test needs a local feed server; start it from the Playwright config (`webServer`) or a fixture route in the test, never an external URL.
