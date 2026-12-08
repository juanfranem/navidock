# M11d — Widgets: Open-Meteo forecast (no key)

## Goal
Anyone, anywhere, gets a weather forecast card without an API key. AEMET stays for Spain.

## Scope
- In: built-in integration `openmeteo` with card `openmeteo.forecast` (`forecast` view + `stat`), following the `new-integration` skill; fixed origin `https://api.open-meteo.com`; place given as latitude/longitude plus a display name; units; docs section, gallery entry.
- Out (explicitly deferred): place search by name (needs the geocoding API: a second origin and typed text sent to it), hourly forecast, air quality, a self-hosted Open-Meteo URL.

## Acceptance criteria
- [ ] AC1: options: `name` (≤ 60, optional label), `latitude` (−90..90), `longitude` (−180..180), `units` (`metric` | `imperial`, default `metric`), `days` (1–7, default 5). Field-schema validation with table tests.
- [ ] AC2: one `GET https://api.open-meteo.com/v1/forecast` with `latitude`, `longitude`, `daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max`, `timezone=auto`, `forecast_days=N` (+ `temperature_unit=fahrenheit` for imperial); no key, no connection; the origin is fixed in code.
- [ ] AC3: WMO `weather_code` values map onto the host's existing condition vocabulary (every code in the Open-Meteo docs table has a mapping; unknown codes fall back to a neutral condition). Table test over all documented codes.
- [ ] AC4: the value passes `CheckValue` for `forecast`; `stat` = today's max with the unit; TTL 30 min.
- [ ] AC5: error mapping: HTTP 400 with `{"error":true,"reason":…}` → an options error without echoing upstream text to the UI; 429 → rate-limited; 5xx/timeouts → the usual upstream error. Body capped by `ReadBody`.
- [ ] AC6: tests use handcrafted fixtures in `testdata/` built from the [Open-Meteo forecast API docs](https://open-meteo.com/en/docs), served by `httptest`; never the network.
- [ ] AC7: strings in `en` and `es`; the integrations doc, card gallery (screenshot + options) and docs tests cover the new card; the attribution "Weather data by Open-Meteo.com" (CC BY 4.0) appears in the docs.
- [ ] AC8: Playwright: adding the card with canned `/api/values` shows the forecast.

## Design notes
A public integration like AEMET minus the connection. The free Open-Meteo API is for non-commercial use with a daily request cap: the 30 min TTL and the shared cache keep a homelab far below it; the docs say so.

## Security considerations
An outbound request to one fixed public origin with only coordinates in the query; no secret, no user-supplied URL. This is the AEMET/YouTube pattern already decided (ADR 0018, 0019); nothing open. Coordinates are in the config (visible to whoever can read it), as the AEMET municipality is.

## Risks / open questions
- None.
