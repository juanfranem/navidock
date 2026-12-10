# Seerr (Jellyseerr, Overseerr)

**Category:** [Media](../integrations.md#media)

How many media requests wait for approval in Seerr, Jellyseerr or Overseerr, and which titles were requested last. The three apps share the same API, so one integration covers all of them. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Seerr: requests

![The Seerr requests card: the number of pending requests, with approved, processing, available and declined counts](../../images/cards/seerr.requests.png)

`seerr.requests`: How many requests wait for approval, and how many are approved, being processed, available or declined, with numbers written the way your language writes them. Each number links to the matching request list in Seerr. At its default size, one row tall, it shows just the number of pending requests; make it taller to see every count. The Glance style also shows the pending requests. ([in the gallery](../cards.md#seerrrequests))

### Seerr: recent requests

![The Seerr recent requests card: the titles requested last, with year, 4K mark and when each was requested](../../images/cards/seerr.recent.png)

`seerr.recent`: The titles requested last, newest first, each with its release year, a "4K" mark for 4K requests, when it was requested and a link to the title in Seerr. A declined request is marked with a warning. Choose whether to list the requests that wait for approval or all of them, and how many to show. ([in the gallery](../cards.md#seerrrecent))

NaviDock shows no posters. Seerr's artwork comes from TMDB, a remote address, and NaviDock does not load images from other sites, so the list is plain text.

## Connect

Add a "Seerr server" in **Connections** with the address you open Seerr, Jellyseerr or Overseerr at (a sub-path behind a reverse proxy works) and an API key. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the request counts, so it also tells you whether the key works.

## Key permissions

In Seerr, Jellyseerr or Overseerr, open **Settings → General** and copy the **API Key**. It is the key of the application and acts as an administrator, which is what lets NaviDock see the requests of every user, not only your own. NaviDock only reads, unless you tick **Allow actions** (see below). Generating a new key in the same place revokes the old one.

**Approve and decline.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), each request waiting for approval on the `seerr.recent` card gets **Approve** and **Decline** buttons. **Approve** acts at once; **Decline** asks you to confirm first. NaviDock sends one `POST /api/v1/request/{id}/approve` or `/decline` to Seerr and nothing else: no deleting, no change of quality or server. Requests that were already decided show no buttons, and the requests card never does. Because the API key is the application's, Seerr records the decision as made by its administrator account, not by your NaviDock user. A declined request can be asked for again in Seerr. With the checkbox off, or for a guest, nothing is sent to Seerr. See [Actions](../integrations.md#actions).

## Options

### `seerr.requests`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Seerr server | required |

### `seerr.recent`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Seerr server | required |
| `filter` | Which requests: waiting for approval, or all | waiting for approval |
| `limit` | How many requests to show, 1 to 10 | 5 |
| `showUsers` | Show the name of the user who asked, as set in Seerr, when you hover the title | off |

User names are opt-in: with `showUsers` off, the names are not even loaded into the card. Some users have no name in Seerr and only an e-mail address: NaviDock never shows addresses, so those requests show no name.

## Refresh

| Card | Refreshed |
|---|---|
| `seerr.requests` | every 5 minutes |
| `seerr.recent` | every 5 minutes |

Each refresh of the recent requests card asks your server for the list and then once for the title of each request, two at a time.

## What guests see

Guests must sign in to see these cards: what people in the house ask for is private, so Seerr cards are only shown to signed-in users (everyone while login is off). Guests never see the cards, their titles, names or links; they show "Sign in to see this card".
