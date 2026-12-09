# Emby

**Category:** [Media](../integrations.md#media)

What is new, what is playing and how big your libraries are on your Emby server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Emby: recently added

![The Emby recently added card: new movies, episodes and albums with when they were added](../../images/cards/emby.latest.png)

`emby.latest`: The newest movies, episodes or music albums of your Emby server, with when they were added, each linking to the item in Emby's web client. The card shows the whole server's items, not one user's. ([in the gallery](../cards.md#embylatest))

### Emby: now playing

![The Emby now playing card: two streams, each with its title, the app, a progress bar and its state](../../images/cards/emby.now-playing.png)

`emby.now-playing`: What your Emby server is playing right now: the title, the app it plays on, a progress bar, playing or paused and when it ends. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). The compact style shows the number of streams. ([in the gallery](../cards.md#embynow-playing))

### Emby: libraries

![The Emby libraries card: four big numbers, one per library, such as Movies and Shows](../../images/cards/emby.libraries.png)

`emby.libraries`: How much each of your Emby libraries holds (movies, shows, music albums…) under the names you gave them, with numbers written the way your language writes them. Counts the whole server. ([in the gallery](../cards.md#embylibraries))

## Connect

Add an "Emby server" in **Connections** with the address you open Emby at (a sub-path behind a reverse proxy works) and an API key from Emby's Dashboard → Advanced → API Keys. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads, but Emby API keys are not tied to a user and act with administrator rights: Emby has no read-only keys. Keep the key secret, and delete it in Dashboard → Advanced → API Keys if it leaks. NaviDock sends it only to the server address of the connection, as the `X-Emby-Token` header, never in a link.

## Options

### `emby.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 20 | 10 |

### `emby.now-playing`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |

### `emby.libraries`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `emby.latest` | every 10 minutes |
| `emby.now-playing` | every 30 seconds while the board is open |
| `emby.libraries` | every 30 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
