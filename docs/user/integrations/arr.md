# Upcoming (Sonarr, Radarr, Lidarr)

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

One list of what is coming from your Sonarr, Radarr and Lidarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Upcoming (Sonarr, Radarr, Lidarr)

![The Upcoming card: episodes, movies and albums of the next days from Sonarr, Radarr and Lidarr in one list, each row naming its app](../../images/cards/arr.upcoming.png)

`arr.upcoming`: The monitored episodes, movies and albums of the next 1–30 days (default 7) from up to three apps in one list, soonest first, cut to 1–50 items (default 10). Each row keeps the link of the app's own calendar card and starts its second line with the app's name: `Sonarr · S02E06 · Episode title`, `Radarr`, `Lidarr · Artist`. Movies are shown once, at their first release date in the window. In the compact style the card shows how many items were found in the window. ([in the gallery](../cards.md#arrupcoming))

If an app does not answer (the server is down, the key was rejected or is missing), the card still shows the others and puts one row at the top for it: "Sonarr did not answer" or "Sonarr: check the API key", and it is tried again at the next refresh. Only when every app you chose fails does the card show an error. Those rows are not counted in the card's number nor in its item limit.

## Connect

No connection needed of its own: the card uses the connections you saved for [Sonarr](sonarr.md), [Radarr](radarr.md) and [Lidarr](lidarr.md). Its form has one choice per app, each listing the connections of that app (**Manage connections** opens the dialog); leave an app on **Not used** to skip it, and choose at least one. To read two servers of the same app, add a second card. Removing a connection that an Upcoming card uses is refused until you change the card.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the keys allow. Each app is asked with its own address and its own API key: a key is only ever sent to the address it was saved for, and never to another app, even when two apps share one address behind a reverse proxy.

## Options

### `arr.upcoming`

| Option | Meaning | Default |
|---|---|---|
| `sonarr` | The Sonarr server to read, or "Not used" | not used |
| `radarr` | The Radarr server to read, or "Not used" | not used |
| `lidarr` | The Lidarr server to read, or "Not used" | not used |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |

At least one of `sonarr`, `radarr` and `lidarr` must be chosen.

## Refresh

| Card | Refreshed |
|---|---|
| `arr.upcoming` | every 10 minutes |

## What guests see

Guests see this card like the other Sonarr, Radarr and Lidarr cards. Guests never see the connections' addresses or keys, links to your servers are removed, and each server's address in a text shows as its connection's name (see [Connections and secrets](../integrations.md#connections-and-secrets)).
