# Open-Meteo forecast

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The weather forecast of any place in the world, with no account or key. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Open-Meteo forecast

![The Open-Meteo forecast card: five days with the sky, the lowest and highest temperature and the chance of rain](../../images/cards/openmeteo.forecast.png)

`openmeteo.forecast`: The forecast of any place in the world (sky, min/max, chance of rain, 1 to 7 days) from [Open-Meteo](https://open-meteo.com); the compact style shows today's maximum. In Spain, the [AEMET forecast](aemet.md) is an alternative. ([in the gallery](../cards.md#openmeteoforecast))

Weather data by [Open-Meteo.com](https://open-meteo.com), licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

## Connect

No connection needed, no key. Type the place's latitude and longitude as decimal degrees with a dot (for example 40.4168 and -3.7038; right-click a place on a map to copy them), an optional name for the card, and metric (°C) or imperial (°F). There is no search by name.

## Key permissions

None: there is no key and no account. Only the coordinates are sent to `api.open-meteo.com`.

## Options

### `openmeteo.forecast`

| Option | Meaning | Default |
|---|---|---|
| `name` | A label shown on the card, up to 60 characters | empty |
| `latitude` | Latitude in degrees, with a dot, from -90 to 90, for example 40.4168 | required |
| `longitude` | Longitude in degrees, with a dot, from -180 to 180, for example -3.7038 | required |
| `units` | `metric` (°C) or `imperial` (°F) | `metric` |
| `days` | How many days to show, 1 to 7 | 5 |

## Refresh

| Card | Refreshed |
|---|---|
| `openmeteo.forecast` | every 30 minutes |

Every 30 minutes keeps a homelab far below the daily request cap of Open-Meteo's free service, which is for non-commercial use.

## What guests see

Guests see it.
