# 0015 — Integration settings: field schema and generated forms

## Context
Every integration card has options (AEMET: municipality; news: feed URLs, item count). They must be edited in the web panel ("everything configurable from the web"), validated on the server (strict, stable error codes, ADR 0004/0005) and mirrored in the UI for instant feedback, translated in `en` and `es`, and work unchanged for M8 plugins, whose forms cannot be compiled into the frontend. The frontend budget is < 150 kB gzip initial JS.

Prior art: Home Assistant serialises voluptuous schemas into a field list the frontend renders, with translations shipped by the integration in `strings.json` ([data entry flow](https://developers.home-assistant.io/docs/data_entry_flow_index/), [translations](https://developers.home-assistant.io/docs/internationalization/core/)); Homarr widgets declare options with a small typed builder (text, number, select, multi-text…) ([source](https://github.com/homarr-labs/homarr/tree/dev/packages/widgets/src)); JSON Schema + a form generator (e.g. react-jsonschema-form) is the general-purpose route.

## Options
1. **JSON Schema (a draft-2020-12 subset).** A standard, but both sides need a validator; a JS validator library alone (e.g. Ajv) is ~35 kB gzip and eval-based (CSP `script-src` forbids it), and Go has no standard-library validator. Supporting "a subset" means documenting which subset anyway.
2. **Small in-house field list** (typed fields with a handful of constraints), validated by ~150 lines in Go and ~150 in TS, kept in sync by a shared JSON test-case file (the pattern already used for link validation: `web/src/lib/config/testdata/cases.json`).
3. **Hand-written Svelte form per integration.** Best UX per card, but impossible for M8 plugins and every integration touches the frontend.

## Decision
Option 2. A card spec's `fields` is an ordered list; the options object has exactly those keys (unknown keys → `unknown_field`).

```json
{ "key": "sources", "type": "list", "items": "url", "required": true, "maxItems": 10,
  "labelKey": "news.sources", "helpKey": "news.sources.help" }
```

| `type` | JSON value | Constraints | Form control |
|---|---|---|---|
| `text` | string | `required`, `maxLength` (≤ 2048, default 200) | `<input>` |
| `url` | string, absolute `http`/`https` with host, ≤ 2048 | `required` | `<input type="url">` |
| `number` | integer | `required`, `min`, `max` (both mandatory) | `<input type="number">` |
| `boolean` | bool | – | checkbox |
| `select` | string, one of `choices[].value` | `required`, `choices: [{value, labelKey}]` (1–50) | `<select>` |
| `list` | array of `items` (`text` or `url`) | `required` (≥ 1 item), `maxItems` (≤ 50), items as their type, no duplicates | repeatable input rows |

- `key`: `^[a-z][a-zA-Z0-9]{0,31}$`, unique in the card spec. `default` (optional) has the field's JSON type and is what a new card starts with; omitted optional fields are left out of the stored options (canonical form), as with `link`.
- Error codes are the existing ones (`required`, `too_long`, `out_of_range`, `invalid_url`, `invalid_format`, `duplicate`, `too_many`, `unknown_field`), at paths `boards[i].sections[j].cards[k].options.<key>[n]`. `OptionsValidator` (ADR 0014) may add more problems with the same codes after the declarative checks pass; the UI shows those after a save attempt (`422`), not live.
- No `pattern` constraint: Go RE2 and JS regex dialects differ, and the shared test file could not guarantee parity. Rules that need a regex live in `OptionsValidator`.
- A `secret` type is **not** in this list: secrets never live in card options. Where they live is ADR 0019 Q1; the connection form that holds them is M4d.
- **Translations live in the manifest** (`i18n.en`, `i18n.es`, flat keys), for built-ins and future plugins alike: one mechanism, and plugin strings never need a frontend build. Built-in integrations keep them in `i18n/en.json` + `es.json` next to their Go code (`go:embed`); the registry refuses a manifest whose `labelKey`/`helpKey`/choice labels are missing in `en` or `es` (parity, as `web/src/lib/i18n` does today). The UI looks up the current locale, then `en`, then shows the key.
- The UI gets the schemas from `GET /api/integrations` (ADR 0018 classifies it) and renders one generic `SchemaForm` component; the TS validator mirrors Go and both run `internal/integration/testdata/fields-cases.json`.

## Consequences
- New built-in integrations need no frontend code for their options.
- The six field types cover M4–M7 as far as the roadmap describes them (Home Assistant entity lists = `list` of `text`; \*arr options = `select`/`number`/`boolean`). A new type is an additive contract change with shared cases on both sides.
- Live validation is generic; integration-specific rules surface on save. Acceptable for a handful of fields.
- No form-library dependency; JS cost is one component plus a validator.
