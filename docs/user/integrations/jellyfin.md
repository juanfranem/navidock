# Jellyfin

**Category:** [Media](../integrations.md#media)

What is new, what is playing and how big your libraries are on your Jellyfin server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Jellyfin: recently added

![The Jellyfin recently added card: new movies, episodes and albums with when they were added](../../images/cards/jellyfin.latest.png)

`jellyfin.latest`: The newest movies, episodes or music albums of your Jellyfin server, with when they were added, each linking to the item in Jellyfin's web client. The card shows the whole server's items, not one user's. ([in the gallery](../cards.md#jellyfinlatest))

### Jellyfin: recently added (covers)

![The Jellyfin recently added (covers) card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../../images/cards/jellyfin.latest-posters.png)

`jellyfin.latest-posters`: The same newest items as the card above, shown as a grid of covers: posters for movies and shows (an episode shows its series' poster), square covers for albums. Each tile has the title, the year, episode or artist, and when it was added, and links to the item in Jellyfin's web client. An item without a cover keeps its place and shows its title in a grey box. Covers are small copies NaviDock asks your Jellyfin server for and keeps for an hour, so the server sends each cover once an hour, not on every refresh. ([in the gallery](../cards.md#jellyfinlatest-posters))

### Jellyfin: now playing

![The Jellyfin now playing card: two streams, each with its cover, title, the app, a progress bar and its state](../../images/cards/jellyfin.now-playing.png)

`jellyfin.now-playing`: What your Jellyfin server is playing right now: the cover, title, the app it plays on, a progress bar, playing or paused and when it ends. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). Turn off "Show covers" to leave the pictures out. The compact style shows the number of streams. ([in the gallery](../cards.md#jellyfinnow-playing))

### Jellyfin: libraries

![The Jellyfin libraries card: four big numbers, one per library, such as Movies and Shows](../../images/cards/jellyfin.libraries.png)

`jellyfin.libraries`: How much each of your Jellyfin libraries holds (movies, shows, music albums, books…) under the names you gave them, with numbers written the way your language writes them. Counts the whole server. ([in the gallery](../cards.md#jellyfinlibraries))

## Connect

Add a "Jellyfin server" in **Connections** with the address you open Jellyfin at (a sub-path such as `/jellyfin` behind a reverse proxy works) and an API key from Jellyfin's Dashboard → API Keys. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads, but Jellyfin API keys are not tied to a user and act with administrator rights: Jellyfin has no read-only keys ([ADR 0025](../../adr/0025-jellyfin-integration.md)). Keep the key secret, and revoke it in Dashboard → API Keys if it leaks.

## Options

### `jellyfin.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show | 10 |

### `jellyfin.latest-posters`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 20 | 12 |

### `jellyfin.now-playing`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream | on |

### `jellyfin.libraries`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `jellyfin.latest` | every 10 minutes |
| `jellyfin.latest-posters` | every 10 minutes; each cover is kept for an hour |
| `jellyfin.now-playing` | every 30 seconds while the board is open |
| `jellyfin.libraries` | every 30 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).

Guests do not see covers while sign-in is on: the covers are served only to signed-in users, so a guest sees the same tiles with the title in place of the picture, and now playing rows without a picture. With sign-in off, everyone sees the covers.
