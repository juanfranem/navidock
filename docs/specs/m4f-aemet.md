# M4f — Integrations: AEMET forecast

Design: [ADR 0014](../adr/0014-integration-contract.md)–[0018](../adr/0018-integration-network-and-access.md), [ADR 0023](../adr/0023-integration-connections-and-secrets.md). Answers used: [ADR 0019](../adr/0019-m4-security-decisions.md) Q1 = A and Q2 = A through M4d (the key is a connection secret), Q4 = A (bound to AEMET's fixed origin), Q6 = A (no TLS skip). Q3 does not apply (fixed host). Depends on M4d3 (the key must be enterable from the panel).

## Goal
A user creates an "AEMET OpenData" connection with their API key, adds an "AEMET forecast" card with a municipality code, and sees the 7-day forecast (sky, min/max, chance of rain); the `stat` variant shows today's maximum.

## Scope
- In: `internal/integration/aemet` (manifest with a connection, `OptionsValidator` for the municipality code, two-step fetch, `ConnectionTester`, decoding, mapping to the `forecast` view and `stat`); `internal/integration/textenc` if M4e has not created it; registration in `builtin.All()`; `en`/`es` texts including where to get a key; handcrafted fixtures; `new-integration` skill gains the connection step.
- Out: hourly forecast, warnings (avisos), observation data; municipality search by name (the help text links AEMET's municipality list); `issuedAt` (AEMET's `elaborado` has no zone and the static binary has no tz database; omitted).

## Acceptance criteria
- [ ] AC1: manifest `aemet`: connection `{labelKey, fields: [], origin: "https://opendata.aemet.es", insecureTls: false, secret: {in: "header", name: "api_key", labelKey, helpKey}}` (help text: keys are requested at `https://opendata.aemet.es/centrodedescargas/altaUsuario` and expire after 3 months); card `aemet.forecast` with fields `connection` (required) and `municipality` (`text`, required, `maxLength` 5), view `forecast`, `stat: true`, TTL 30 min, default size 2×2. `ValidateOptions`: municipality must match `^[0-9]{5}$` → else `invalid_format`.
- [ ] AC2: step 1 `GET {base}/api/prediccion/especifica/municipio/diaria/{code}` with `Accept: application/json`; the `api_key` header is present (host-injected, asserted by the `httptest` handler) and the integration code never reads it. Body read with `ReadBody(…, 1 MiB)`.
- [ ] AC3: step-1 JSON `{descripcion, estado, datos, metadatos}`: `estado` (or, if absent, the HTTP status) 200 → step 2; 401 → `upstream_unauthorized`; 404 → `upstream_status` (404); 429 → `upstream_rate_limited`; other → `upstream_status`; malformed JSON or missing `datos` → `invalid_response`.
- [ ] AC4: step 2 follows `datos` only when its scheme and host equal the base URL's (otherwise `invalid_response`, no request made); it is sent through the same client, so the key header is added only because the origin matches; body ≤ 1 MiB.
- [ ] AC5: decoding: the `charset` of `Content-Type` selects UTF-8, ISO-8859-1, ISO-8859-15 or Windows-1252 (`textenc`); with no charset, valid UTF-8 is used as is, otherwise ISO-8859-15. A Latin-encoded fixture ("Cádiz", "Nuboso con lluvia") decodes to the same text as the UTF-8 one.
- [ ] AC6: mapping: element 0 of the array → `place` = `nombre`; up to 7 `prediccion.dia` → `date` = first 10 chars of `fecha`, `min`/`max` = `temperatura.minima`/`maxima`, `condition` from `estadoCielo` and `precipProb` from `probPrecipitacion`, each taking the period `00-24`, else `12-24`, else `00-12`, else the first entry with a non-empty value. Days missing min/max are skipped; no day → `invalid_response`.
- [ ] AC7: `estadoCielo` → condition (night suffix `n` ignored): 11 clear; 12, 13, 17 partly-cloudy; 14, 15 cloudy; 16 overcast; 23–26 rain; 43–46 drizzle; 33–36 and 71–74 snow; 51–54 and 61–64 thunderstorm; 81, 82, 83 fog; empty or unknown → unknown. Table test covers every code; the descriptions in the fixtures and AEMET's `metadatos` are the source of the table.
- [ ] AC8: `stat` = `{value: <first day's max>, unit: "°C", label: place, condition: first day's condition}`.
- [ ] AC9: `TestConnection` runs step 1 only for municipality `28079` and maps errors as AC3 (`upstream_unauthorized` → the UI's "wrong or expired key" text). Without a saved secret the card shows `missing_secret` (M4d2) and no request reaches the server.
- [ ] AC10: `go test -race ./...` and lint pass; a Playwright flow against the real server with intercepted `/api/values` adds an AEMET connection (key typed, `PUT …/secret` asserted) and a card; the `new-integration` skill documents the connection step.

## Design notes
- `aemet.New()` uses `https://opendata.aemet.es/opendata`; the unexported `newWithBase(base string)` is used by tests with an `httptest` URL, and the manifest's connection `origin` is derived from that base so the M4d2 injector matches the test server's origin.
- Response structs only for the fields used (`nombre`, `prediccion.dia[].fecha`, `estadoCielo[]{value, periodo}`, `probPrecipitacion[]{value, periodo}`, `temperatura{maxima, minima}`); unknown fields ignored (AEMET adds fields over time). `value` in `estadoCielo` is a string; in `probPrecipitacion` a number (accept both number and numeric string).
- Error codes are the generic ones (ADR 0017); the "expired key" wording is the generic `upstream_unauthorized` text set in M4d3.

## Security considerations
- The key is a M4d connection secret: stored in `secrets.json` (Q1 = A), write-only (Q2 = A), bound to `https://opendata.aemet.es` and the `aemet` integration (Q4 = A), injected by the host as the `api_key` header; never a query parameter, never logged.
- The `datos` URL is followed only on the same scheme and host; since it is the bound origin it also carries the key header (ADR 0023 Decision 2), and nothing else does.
- No TLS skip (Q6 = A): the connection spec has `insecureTls: false` and a fixed origin.

## Test strategy
- Fixtures in `internal/integration/aemet/testdata/`, handcrafted from the [AEMET OpenData API specification](https://opendata.aemet.es/dist/index.html) (`/api/prediccion/especifica/municipio/diaria/{municipio}`: responses 200/401/404/429 with `descripcion`, `estado`, `datos`, `metadatos`; security scheme `api_key` in header) and the field description returned at `metadatos`: `step1-ok.json`, `step1-401.json`, `step1-404.json`, `step1-429.json`, `daily-utf8.json`, `daily-latin1.json` (ISO-8859-15 bytes), `daily-night-codes.json`, `daily-missing-periods.json`.
- One `httptest` server serves both steps (its own URL as `datos`), checks the `api_key` header, and a second server checks that a foreign `datos` host is never contacted. Tests run through the `Fetcher` with an in-memory secret source. No network.

## Risks / open questions
- AEMET changes payload details occasionally; unknown fields are ignored and missing ones skip the day rather than fail the card.
- Keys expire every 3 months (AEMET notice, Oct 2026): users will see `upstream_unauthorized` and replace the key in Connections; nothing to automate.
