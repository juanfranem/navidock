# AEMET forecast

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The weather of a Spanish town (daily and hourly forecast) and the weather warnings of a region, from the Spanish weather service. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### AEMET forecast

![The AEMET forecast card: four days with the sky, the lowest and highest temperature and the chance of rain](../../images/cards/aemet.forecast.png)

`aemet.forecast`: The 7-day forecast of a Spanish municipality (sky, min/max, chance of rain) from [AEMET OpenData](https://opendata.aemet.es); the compact style shows today's maximum. ([in the gallery](../cards.md#aemetforecast))

### AEMET hourly forecast

![The AEMET hourly forecast card: one row per hour with the sky, the temperature and the chance of rain](../../images/cards/aemet.hourly.png)

`aemet.hourly`: The next 12 to 48 hours (24 by default), starting with the current hour in the town's own time (the Canary Islands keep their local time), one row per hour with the sky, the temperature and the chance of rain in %, for example "14:00 · 15 °C · 40 %"; the compact style shows the current temperature. ([in the gallery](../cards.md#aemethourly))

### AEMET weather warnings

![The AEMET weather warnings card: active warnings with their level, phenomenon, zone and start](../../images/cards/aemet.warnings.png)

`aemet.warnings`: The active and upcoming warnings of one region (or all of Spain), most severe first. AEMET's yellow, orange and red levels show as the information, warning and error markers; each row names the phenomenon, the zone ("+1" when the same warning covers more zones) and when it starts, and hovering it shows the exact period. The texts come from AEMET in Spanish whatever the language of NaviDock. At most 50 warnings are listed. The compact style shows how many warnings are active; the card says so when there are none. ([in the gallery](../cards.md#aemetwarnings))

## Connect

Add an "AEMET OpenData account" in **Connections** with your free API key (keys expire every 3 months), then add a card. For the municipality, type the name of the town (accents and capitals do not matter) and pick it from the list with the arrow keys and Enter, or the mouse. The list of Spanish municipalities, from the Spanish statistics institute (INE), is part of NaviDock and loads only when a card form opens, so nothing is sent anywhere to search it. You can also type the 5-digit INE code (e.g. 28079 for Madrid), which is what the card stores; cards saved with a code keep working. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

Nothing to choose: the key belongs to your AEMET OpenData account. It is sent only to `opendata.aemet.es`, and NaviDock only reads forecasts and warnings. Because keys expire every 3 months, replace the key in the connection when the card says it was rejected.

## Options

The 5-digit code of a municipality is the number after "-id" in the address of the town's page on aemet.es, for example 28079 for Madrid (`…/municipios/madrid-id28079`); the form finds it for you by name.

### `aemet.forecast`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `municipality` | The town, picked by name in the form; stored as its 5-digit INE code (28079 for Madrid) | required |

### `aemet.hourly`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `municipality` | The town, picked by name in the form; stored as its 5-digit INE code | required |
| `hours` | How many hours to show, 12 to 48 | 24 |

### `aemet.warnings`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `area` | The region, or all of Spain (`esp`), chosen from a list | required |

## Refresh

| Card | Refreshed |
|---|---|
| `aemet.forecast` | every 30 minutes |
| `aemet.hourly` | every 30 minutes |
| `aemet.warnings` | every 15 minutes |

## What guests see

Guests see all three cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
