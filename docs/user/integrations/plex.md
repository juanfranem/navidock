# Plex

**Category:** [Media](../integrations.md#media)

What is playing, what was added lately and how big your libraries are on your own Plex Media Server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

**Warning: a Plex token reaches your whole Plex account.** A Plex token gives access to your whole Plex account, not only this server. NaviDock sends it only to the server address you give it, never to plex.tv. Read [Connect](#connect) before you add it.

## Cards

### Plex: now playing

![The Plex now playing card: three streams, each with its cover, title, the app, a progress bar and its state](../../images/cards/plex.now-playing.png)

`plex.now-playing`: What your Plex server is playing right now: the cover, title, the app it plays on, a progress bar, playing, paused or buffering and when it ends. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). Turn off "Show covers" to leave the pictures out. The compact style shows the number of streams. This card is for signed-in users only. ([in the gallery](../cards.md#plexnow-playing))

### Plex: recently added

![The Plex recently added card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../../images/cards/plex.latest.png)

`plex.latest`: The newest movies, episodes and music albums of the libraries of your Plex server, as a grid of covers: posters for movies and shows (an episode shows its show's poster), square covers for albums. Each tile has the title, the year, episode or artist, and when it was added. Hidden libraries are left out. An item without a cover keeps its place and shows its title in a grey box. Covers are small copies NaviDock asks your Plex server for and keeps for an hour, so the server sends each cover once an hour, not on every refresh. ([in the gallery](../cards.md#plexlatest))

### Plex: libraries

![The Plex libraries card: three big numbers, one per library, such as Movies and TV Shows](../../images/cards/plex.libraries.png)

`plex.libraries`: How much each of your Plex libraries holds, under the names you gave them, with numbers written the way your language writes them. Hidden libraries are left out, and so is one that fails to answer. ([in the gallery](../cards.md#plexlibraries))

## Connect

Add a "Plex server" in **Connections** with the address of your own server and its Plex token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

- **Server address.** Use the address of the server itself, for example `http://192.168.1.10:32400`. The long `https://…plex.direct:32400` address that Plex gives your server works too; its certificate only matches that name, so use that exact address, or the `http` one on your network with the certificate check skipped. A sub-path behind a reverse proxy is kept. A server address on plex.tv, such as `app.plex.tv`, is refused by name.
- **Token.** In Plex Web open an item, then **⋯ → Get Info → View XML**, and copy the `X-Plex-Token` value from the address of the page that opens. NaviDock sends it to your server in a header, never in an address.
- **No plex.tv.** NaviDock does not sign in through plex.tv, does not look up your servers there and does not follow a redirect that leaves your server's address (another host, scheme or port).
- **Hidden libraries.** A library you left out of Home and of global search in Plex counts as hidden: the cards do not show it.

## Key permissions

A Plex token is the key of your whole Plex account: it can do everything you can, on every server you can reach, and Plex has no read-only token. NaviDock only reads, but treat the token like a password: keep it secret and sign out the device it came from (Plex account → **Authorized Devices**) if it leaks. NaviDock stores it in `secrets.json` in the data directory, never in `config.json` or an export, and sends it only to the address you saved it for.

## Options

### `plex.now-playing`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream; only signed-in users see it | on |

### `plex.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 24 | 12 |

### `plex.libraries`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `plex.now-playing` | every 30 seconds while the board is open |
| `plex.latest` | every 10 minutes; each cover is kept for an hour |
| `plex.libraries` | every 10 minutes |

## What guests see

Guests see the recently added and libraries cards: they show the libraries you curate, not who watches what. Guests do not see covers while sign-in is on: the covers are served only to signed-in users, so a guest sees the same tiles with the title in place of the picture. With sign-in off, everyone sees the covers.

The now playing card is for signed-in users only: it shows "Sign in to see this card" to guests, and NaviDock asks your server nothing for them. Guests never see the connection's address or token, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
