# M20b — Widgets: air quality & UV (Open-Meteo)

## Goal
Anyone, anywhere, gets the air quality and UV index of a place on the board without an API key, next to the M11d forecast.

## Scope
- In: a second card `openmeteo.air-quality` on the existing `openmeteo` integration (`list` view + `stat`), same place options as the forecast; docs, gallery entry, i18n en + es.
- Out (explicitly deferred): the US AQI scale (European AQI only: one band table, no extra option), pollen, hourly or forecast air quality, a self-hosted Open-Meteo URL.

## Acceptance criteria
- [x] AC1: card `openmeteo.air-quality` takes `name`, `latitude`, `longitude` with the forecast's validation (reused); table tests.
- [x] AC2: one `GET https://air-quality-api.open-meteo.com/v1/air-quality` with `latitude`, `longitude`, `current=european_aqi,pm10,pm2_5,uv_index`, `timezone=auto`; no key, no connection; the origin is fixed in code.
- [x] AC3: European AQI maps to the bands good (≤20), fair (≤40), moderate (≤60), poor (≤80), very poor (≤100), extremely poor (>100); the UV index to low (<3), moderate (<6), high (<8), very high (<11), extreme (≥11). Table tests over every boundary.
- [x] AC4: the value is a `list` of up to four rows (air quality, PM2.5, PM10, UV): each band is a translated `titleKey` (a text label, never colour alone) with the number in `source` (the row's second line; the list shows `summary` only as a tooltip), and a `level` (`info`/`warning`/`error`) from moderate upwards; a missing or non-finite field leaves its row out; no field at all is `invalid_response`. It passes `CheckValueWith`. `stat` = the AQI number, label = the place name; TTL 30 min.
- [x] AC5: error mapping as the forecast: 400 → `invalid_options` without upstream text, 429 → rate-limited, 5xx → upstream error; body capped; invalid body → `invalid_response`.
- [x] AC6: strings in `en` and `es` for every key (test); fixtures handcrafted from the Open-Meteo air-quality docs in `testdata/`, served by `httptest`.
- [ ] AC7: docs: card gallery, integration page, picker lists and docs tests cover the new card.
- [ ] AC8: Playwright: adding the card with canned `/api/values` shows the rows with their band texts.

## Design notes
Same package and validation as the forecast; `Fetch` dispatches on `card.Type`. A `list` fits better than `gauge`: the gauge view cannot show a band word, and the list shows a labelled marker for warning/error. Integration version goes to 1.1.0 (new card type).

## Security considerations
One more fixed public origin (`air-quality-api.open-meteo.com`) with only coordinates in the query; no secret, no user-supplied URL. Same pattern as M11d (ADR 0018, 0019); nothing open.

## Risks / open questions
- None. Attribution (CC BY 4.0) in the docs as for the forecast.
