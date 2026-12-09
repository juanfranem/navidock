# What's Up Docker

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The containers that have a newer image, from What's Up Docker (WUD). Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### What's Up Docker: updates

![The What's Up Docker card: containers with a newer image, each with its current and new version](../../images/cards/wud.updates.png)

`wud.updates`: The containers WUD says have an update, by name (up to 50), each with the version it runs now and the one available, such as `1.24.0 → 1.25.3` (the image name is in the row's tooltip). When the update is a new build of the same tag (a digest change) only the current tag is shown. The card's number is how many containers have an update. NaviDock does not show or follow the links WUD gives for a release. ([in the gallery](../cards.md#wudupdates))

## Connect

Add a "What's Up Docker server" in **Connections** with the address you open WUD at (by default port `3000`, for example `http://192.168.1.10:3000`; a sub-path behind a reverse proxy works). If you turned on Basic authentication in WUD (`WUD_AUTH_BASIC_…`), type the user name and the password; if WUD is open, leave both empty. To type the password, see [Connections and secrets](../integrations.md#connections-and-secrets). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

NaviDock sends the user name and password as HTTP Basic, only to the connection's own address and never after a redirect to another one. A refused password is not retried: fix it and press **Test**. **Test** reads the container list, so it also tells you whether the password works.

## Key permissions

None to set. NaviDock only reads: it sends one GET request to `/api/containers` and nothing else; it never triggers an update.

## Options

### `wud.updates`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The What's Up Docker server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `wud.updates` | every 10 minutes |

## What guests see

Guests see nothing of this integration's cards. Container names and which of them run an old version describe what your server runs, so `wud.updates` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks WUD nothing for guests. Guests never see the connection's address, user name or password (see [Connections and secrets](../integrations.md#connections-and-secrets)).
