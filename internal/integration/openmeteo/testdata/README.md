# Open-Meteo fixtures

Handcrafted from the Open-Meteo forecast API documentation, https://open-meteo.com/en/docs
(response structure: `daily` arrays plus a `time` array, `daily_units`; error
format: HTTP 400 with `{"error":true,"reason":"..."}`; WMO weather codes table).
The numbers are invented; no real response, no personal data.

- `forecast-metric.json`: five days in Celsius.
- `forecast-imperial.json`: two days in Fahrenheit (`temperature_unit=fahrenheit`).
- `forecast-gaps.json`: nulls and an unknown weather code, to check the lenient parts.
- `error-400.json`: the 400 error body.
- `air-quality-current.json`: the `current` block of the air-quality API
  (https://open-meteo.com/en/docs/air-quality-api): `european_aqi`, `pm10`, `pm2_5`, `uv_index`.
- `air-quality-gaps.json`: nulls in `current`, to check the lenient parts.
