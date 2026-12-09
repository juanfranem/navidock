# Immich

**Category:** [Apps](../integrations.md#apps)

How many photos and videos your Immich server holds and how full its disk is. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Immich: library

![The Immich library card: three big numbers, photos, videos and the library size in GiB](../../images/cards/immich.stats.png)

`immich.stats`: How many photos and videos the whole Immich server holds and how much space they take (in GiB), with numbers written the way your language writes them. User names are never read. ([in the gallery](../cards.md#immichstats))

### Immich: disk

![The Immich disk card: a ring showing how full the disk is, with the space used in GiB](../../images/cards/immich.storage.png)

`immich.storage`: A ring showing how full the disk Immich stores its library on is, with the space used in GiB in the middle. The ring turns to a warning from 85 % and to an error from 95 %. ([in the gallery](../cards.md#immichstorage))

## Connect

Add an "Immich server" in **Connections** with the address you open Immich at (a sub-path behind a reverse proxy works) and an API key. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the server's "about" page, so it also tells you whether the key works.

## Key permissions

In Immich, open Account Settings → API Keys → New API Key and tick only `server.about`, `server.statistics` and `server.storage`: NaviDock only reads, and Immich lets you limit a key to these. The key must belong to an **administrator**, because Immich only gives the server statistics to administrators; with another user's key the library card shows "The service refused the credentials". Revoke the key in the same page if it leaks.

## Options

### `immich.stats`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Immich server | required |

### `immich.storage`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Immich server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `immich.stats` | every 10 minutes |
| `immich.storage` | every 5 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)). The cards hold only totals, no names or photos.
