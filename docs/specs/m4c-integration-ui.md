# M4c — Integrations: card forms, views & stat variant (UI)

Design: [ADR 0015](../adr/0015-integration-settings-schema.md) (field schema, generated form, manifest translations), [ADR 0016](../adr/0016-integration-polling-and-cache.md) (values API, polling), [ADR 0017](../adr/0017-integration-values-and-stat-variant.md) (views, conditions, error codes, `stat` variant). Builds on M4a (catalog) and M4b (values). Depends on none of the open questions in [ADR 0019](../adr/0019-m4-security-decisions.md).

## Goal
The dashboard can show integration cards and the editor can add and edit them, with a settings form generated from each card type's fields. Still no built-in integration ships (M4e, M4f), so a normal install sees only one change: "Add card" asks for the card type when there is more than one.

## Scope
- In: catalog and values API clients; TS field validator running the shared Go cases; manifest text lookup; `SchemaForm`; integration card dialog (fields, variant `compact`/`stat`, size); type picker on "Add card"; `IntegrationCard` with `list`, `forecast` and `stat` renderers, loading/stale/error states; 14 inline-SVG condition icons; values polling with `startPolling`; edit-mode faces for integration cards; `en`/`es` texts.
- Out: connections and secrets (M4d); real integrations (M4e, M4f); remote images in values (ADR 0019 Q5).

## Acceptance criteria
- [x] AC1 (Vitest): `getCatalog()` parses `GET /api/integrations` (bad entries dropped, network/HTTP errors reported); `getValues(ids)` parses `GET /api/values` (unknown shapes ignored per card) and sends only ids.
- [x] AC2 (Vitest): `validateOptions(fields, options, path)` and `canonicalOptions(fields, options)` pass every case of `internal/integration/testdata/fields-cases.json` (the file Go runs), so client and server agree.
- [x] AC3 (Vitest): `integrationText(manifest, key, locale)` returns the current locale's text, then `en`, then the key itself; never HTML (rendered as text).
- [ ] AC4 (Playwright, intercepted `/api/integrations`): "Add card" with integration types in the catalog shows a type picker (Link + each card type by its translated label); with none it opens the link form directly, as before.
- [ ] AC5 (Playwright): the integration card dialog renders each field type (text, url, number, boolean, select, list with add/remove rows), starts from the field defaults and the card type's default size, shows field errors live after the first Apply (same codes and texts as the link form), offers `stat` only for card types with `stat: true`, and saves the canonical options with `PUT /api/config` (intercepted). Editing an existing integration card reopens it with its options; its edit-mode face shows the card type label.
- [ ] AC6 (Playwright, intercepted `/api/values`): a `list` card shows its items (titles as links only for http/https, source and relative time), a `forecast` card shows place and days with condition icons and min/max, a `stat` variant shows value, unit, label and icon. Text with markup is shown as text.
- [ ] AC7 (Playwright): states: loading skeleton before the first value; a stale value is shown normally; an error with a previous value shows the value dimmed plus the translated error; an error without a value shows only the translated error (`upstream_status` includes the status code); unknown error codes fall back to a generic text.
- [ ] AC8 (Vitest + Playwright): values are polled with `startPolling` for the integration cards of the board on screen (ids only, one request for all of them, nothing while the tab is hidden); boards without integration cards make no `/api/values` request.
- [ ] AC9: every new user-facing string exists in `en` and `es` (the i18n parity test passes); condition names and error codes are translated; the 14 condition icons are inline SVG with `aria-hidden` plus a translated text label.
- [ ] AC10: `npm run lint`, `npm run check`, Vitest and Playwright pass; initial JS stays under the 150 kB gzip budget (reported in the PR); `ui-verifier` checks the new screens on desktop and mobile in light and dark.

## Design notes
- `web/src/lib/api/integrations.ts` (`getCatalog`, `getValues`, types `Manifest`, `CardSpec`, `Field`, `Choice`, `ValueResult`).
- `web/src/lib/integrations/fields.ts` (validator, canonical form, defaults), `text.ts` (`integrationText`), `catalog.svelte.ts` (catalog state, loaded once after the session, reloaded when the session key changes like the config), `values.svelte.ts` (values per card id).
- `web/src/lib/integrations/SchemaForm.svelte` (one control per field type; list rows with add/remove buttons, `maxItems` respected), `IntegrationDialog.svelte` (uses `FormDialog`), `TypePicker.svelte`.
- `web/src/lib/components/cards/IntegrationCard.svelte` dispatching to `ListView.svelte`, `ForecastView.svelte`, `StatView.svelte`; `ConditionIcon.svelte` (one `<svg>` per condition, drawn with `currentColor`).
- `Section.svelte` renders `IntegrationCard` for card types found in the catalog; types missing from the catalog keep the "unsupported" placeholder. `Board.svelte` polls values beside status checks.
- The Vitest suite reads the shared cases file from `../internal/integration/testdata/fields-cases.json` with `node:fs`, so there is one source of truth.
- `CardValue` becomes a union: link options or integration options (`type` added); `EditBoard.applyCard` stores the type for new cards.

## Security considerations
- Values are rendered as text only (no `{@html}`); links are rendered only when `http:`/`https:` (the server already drops others, the UI checks again), with `rel="noopener noreferrer"`.
- Manifest texts are rendered as text.
- No remote images or styles; icons are inline SVG.
- The browser sends only card ids to `/api/values`; options never leave the saved config.

## Test strategy
- Vitest: API parsing, the shared field cases, text lookup, polling of integration ids (fake visibility source).
- Playwright: `page.route` intercepts `/api/integrations`, `/api/values` and `GET`/`PUT /api/config` (the real server has no integration types until M4e), for the picker, the dialog, the views and the states.
- `ui-verifier` on the new card views and dialog.

## Risks / open questions
- The real server refuses integration cards until a built-in exists, so end-to-end saving against the real server is first tested in M4e.
