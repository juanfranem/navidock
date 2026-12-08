# AEMET forecast

The weather forecast of a Spanish town, from the Spanish weather service. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### AEMET forecast

![The AEMET forecast card: four days with the sky, the lowest and highest temperature and the chance of rain](../../images/cards/aemet.forecast.png)

`aemet.forecast`: The 7-day forecast of a Spanish municipality (sky, min/max, chance of rain) from [AEMET OpenData](https://opendata.aemet.es); the compact style shows today's maximum. ([in the gallery](../cards.md#aemetforecast))

## Connect

Add an "AEMET OpenData account" in **Connections** with your free API key (keys expire every 3 months), then add a card with the 5-digit INE municipality code (e.g. 28079 for Madrid). To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

Nothing to choose: the key belongs to your AEMET OpenData account. It is sent only to `opendata.aemet.es`, and NaviDock only reads the forecast. Because keys expire every 3 months, replace the key in the connection when the card says it was rejected.

## Options

The municipality code is the number after "-id" in the address of the town's page on aemet.es, for example 28079 for Madrid (`…/municipios/madrid-id28079`).

### `aemet.forecast`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `municipality` | The 5-digit INE code of the town, for example 28079 for Madrid | required |

## Refresh

| Card | Refreshed |
|---|---|
| `aemet.forecast` | every 30 minutes |

## What guests see

Guests see it. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
