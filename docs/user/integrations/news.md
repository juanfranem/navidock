# News

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

Your RSS and Atom feeds merged into one list. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### News

![The News card: a list of headlines, each with its source and how long ago it was published, and a small picture when the feed offers one](../../images/cards/news.feed.png)

`news.feed`: The newest items of up to 10 RSS 2.0 or Atom 1.0 feeds, merged and sorted by date, as plain-text links, each with a small picture when its feed offers one (see [Pictures](#pictures)). The compact "Glance" style shows how many arrived in the last 24 hours. Feeds on your own network work too; a public feed that redirects into your network is refused. ([in the gallery](../cards.md#newsfeed))

### Pictures

An item shows a small picture to the left of its title when its feed gives one: a `media:thumbnail`, an image `media:content` or an image attachment (`enclosure`). Pictures written inside the text of an item, and the logo of the feed itself, are not used. A picture appears only when all of this holds:

- Its address starts with `https://` and names a site by its name, not by an IP address, `localhost` or a home-network name such as `.local`, `.lan`, `.internal` or `.home.arpa`, on the standard port. Anything else is left out, so a feed cannot make your browser contact a device on your network by its address or home name. A public name that points at a home address cannot be told apart without looking it up, which the server does not do.
- **Edit → Dashboard settings → Load icons from other sites** is on (it is by default). With it off the card shows text only and your browser asks for no picture.

Each picture is downloaded by the visitor's browser straight from the site the feed names, so that site sees the visitor's IP address, as with link icons and YouTube thumbnails (see [Icons and privacy](../dashboards.md#icons-and-privacy)). The NaviDock server downloads nothing for pictures: it only passes on the address found in the feed. In a very narrow card the pictures are hidden and the text stays.

## Connect

No connection needed. Add a **News** card and type the feed addresses.

## Key permissions

None: there is no key and no account.

## Options

### `news.feed`

| Option | Meaning | Default |
|---|---|---|
| `sources` | Feed addresses, one per line, up to 10 | required |
| `limit` | How many items to show | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `news.feed` | every 15 minutes |

## What guests see

Guests see it.
