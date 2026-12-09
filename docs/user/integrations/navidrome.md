# Navidrome

**Category:** [Media](../integrations.md#media)

What your Navidrome server is playing, how big its library is and what was added lately. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Navidrome: now playing

![The Navidrome now playing card: two tracks, each with its title, artist and album, and the app playing it](../../images/cards/navidrome.now-playing.png)

`navidrome.now-playing`: What your Navidrome server is playing right now: the track, the artist and album and the app. Navidrome does not report a position, so there is no progress bar. User names are left out unless you turn on `showUsers`. ([in the gallery](../cards.md#navidromenow-playing))

### Navidrome: library

![The Navidrome library card: three big numbers, Artists, Albums and Songs](../../images/cards/navidrome.library.png)

`navidrome.library`: How many artists, albums and songs the server holds, with numbers written the way your language writes them. ([in the gallery](../cards.md#navidromelibrary))

### Navidrome: recently added

![The Navidrome recently added card: new albums with their artist and when they were added](../../images/cards/navidrome.recent.png)

`navidrome.recent`: The newest albums, newest first, with the artist and when each was added, linking to the album in Navidrome. ([in the gallery](../cards.md#navidromerecent))

## Connect

Add a "Navidrome server" in **Connections** with the address you open Navidrome at (a sub-path behind a reverse proxy works), the user name and that user's password. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads. Use a Navidrome user without administrator rights; it only needs to be able to listen. NaviDock stores the password on the server and never sends it: with every request it sends Navidrome the user name, a random value and a hash of the password and that value (the Subsonic "token" sign-in, a new random value each time), and only to the server address of the connection. A redirect to another address gets none of them. The password never appears in a link. If it leaks, change it in Navidrome.

Navidrome does not remember the random values it has seen, so anyone who captures one request over plain `http` can reuse that user name, value and hash until the password changes. Use an `https` address. After a wrong password NaviDock stops sending it until you save a new one or press **Test**, and allows 4 wrong passwords per server every 2 hours.

## Options

### `navidrome.now-playing`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |
| `showUsers` | Show who is listening; turn it on only if everyone who sees the board may know | off |

### `navidrome.library`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |

### `navidrome.recent`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |
| `limit` | How many albums to show, 1 to 20 | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `navidrome.now-playing` | every 30 seconds while the board is open |
| `navidrome.library` | every 30 minutes |
| `navidrome.recent` | every 10 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address, user name or password, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
