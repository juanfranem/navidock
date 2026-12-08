# Jellyfin

What is new, what is playing and how big your libraries are on your Jellyfin server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Jellyfin: recently added

![The Jellyfin recently added card: new movies, episodes and albums with when they were added](../../images/cards/jellyfin.latest.png)

`jellyfin.latest`: The newest movies, episodes or music albums of your Jellyfin server, with when they were added, each linking to the item in Jellyfin's web client. The card shows the whole server's items, not one user's. ([in the gallery](../cards.md#jellyfinlatest))

### Jellyfin: now playing

![The Jellyfin now playing card: two streams, each with its title, the app, a progress bar and its state](../../images/cards/jellyfin.now-playing.png)

`jellyfin.now-playing`: What your Jellyfin server is playing right now: title, the app it plays on, a progress bar, playing or paused and when it ends. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). The compact style shows the number of streams. ([in the gallery](../cards.md#jellyfinnow-playing))

### Jellyfin: libraries

![The Jellyfin libraries card: four big numbers, one per library, such as Movies and Shows](../../images/cards/jellyfin.libraries.png)

`jellyfin.libraries`: How much each of your Jellyfin libraries holds (movies, shows, music albums, books…) under the names you gave them, with numbers written the way your language writes them. Counts the whole server. ([in the gallery](../cards.md#jellyfinlibraries))

## Connect

Add a "Jellyfin server" in **Connections** with the address you open Jellyfin at (a sub-path such as `/jellyfin` behind a reverse proxy works) and an API key from Jellyfin's Dashboard → API Keys. To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

NaviDock only reads, but Jellyfin API keys are not tied to a user and act with administrator rights: Jellyfin has no read-only keys ([ADR 0025](../../adr/0025-jellyfin-integration.md)). Keep the key secret, and revoke it in Dashboard → API Keys if it leaks.

## Options

### `jellyfin.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show | 10 |

### `jellyfin.now-playing`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |

### `jellyfin.libraries`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `jellyfin.latest` | every 10 minutes |
| `jellyfin.now-playing` | every 30 seconds while the board is open |
| `jellyfin.libraries` | every 30 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
