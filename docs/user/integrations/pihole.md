# Pi-hole

**Category:** [Network](../integrations.md#network)

How your [Pi-hole](https://pi-hole.net/) is doing: today's DNS queries and how many were blocked, whether blocking is on, and the last 24 hours as a chart. Pi-hole version 6 or later; version 5 is not supported. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Pi-hole: summary

![The Pi-hole summary card: today's queries, blocked, cached and forwarded counts, with the share blocked](../../images/cards/pihole.summary.png)

`pihole.summary`: Today's DNS queries, how many were blocked, cached and forwarded, the unique domains, the active clients and the size of the blocklist. What Pi-hole does not report is left out. The Glance style shows the share of queries blocked. ([in the gallery](../cards.md#piholesummary))

### Pi-hole: blocked

![The Pi-hole blocked card: a ring showing the share of today's queries that were blocked](../../images/cards/pihole.blocked.png)

`pihole.blocked`: A ring with the share of today's queries that were blocked. When blocking is switched off in Pi-hole the ring says "Blocking off" in the warning colour, and "Blocking failed" in the error colour when Pi-hole could not apply it. ([in the gallery](../cards.md#piholeblocked))

### Pi-hole: activity

![The Pi-hole activity card: two lines, queries and blocked, over the last 24 hours](../../images/cards/pihole.activity.png)

`pihole.activity`: The last 24 hours of queries and blocked queries as small lines, oldest to newest, in the 10-minute steps Pi-hole keeps. Pi-hole keeps the history, so it is complete even if NaviDock was off. ([in the gallery](../cards.md#piholeactivity))

## Connect

Add a "Pi-hole server" in **Connections** with the address you open Pi-hole at, **without** `/admin` (for example `http://192.168.1.2` or `http://pi.hole`), and its password. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. Test makes a real sign-in.

- **No password on Pi-hole:** leave the password empty.
- **Password:** you can type the web interface password. Better, create an **app password** for NaviDock: in Pi-hole open **Settings** → **Web interface / API** → **Configure app password**. It signs in like the password but you can revoke it without changing your own.
- **Two-factor authentication:** if it is on, the web password does not work for NaviDock; use an app password.
- **Self-signed certificate:** the connection can skip certificate checks for Pi-hole's own certificate (see [Connections and secrets](../integrations.md#connections-and-secrets)).

NaviDock signs in like a browser does and keeps the session only in memory, never on disk. It is sent only to the connection's own address. Pi-hole allows only a few sessions at once, so NaviDock reuses one session for all the cards of a connection and signs it out when you change the password, the address or remove the connection, and after an hour without use.

**Wrong passwords can lock you out.** Pi-hole refuses logins for a while after too many wrong ones, and your own sign-in to its web interface is affected too. A refused password is not retried: the card keeps saying so and NaviDock does not try it again by itself, however long you wait. To try again, fix the password and press **Test**. NaviDock also sends at most 4 refused sign-ins to one server, cards and **Test** together, within 2 hours.

## Key permissions

NaviDock reads the summary, the blocking state and the history, and only changes blocking if you turn on actions. An app password has the same reach as the web password, so keep it as safe as one.

**Pause blocking.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), the `pihole.blocked` card gets **Pause 5 min**, **Pause 30 min**, **Pause until resumed** and **Resume blocking**. They need no confirmation and do nothing else: no change of lists, settings or domains. NaviDock sends one `POST /api/dns/blocking` to Pi-hole v6 with the duration. While blocking is paused, ads, trackers and anything on your blocklists resolve for every device that uses this Pi-hole, until the time ends or someone resumes it. The summary and activity cards and the merged [DNS](dns.md) card never show the buttons. With the checkbox off, or for a guest, nothing is sent to Pi-hole. See [Actions](../integrations.md#actions).

## Options

### `pihole.summary`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |

### `pihole.blocked`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |

### `pihole.activity`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |
| `series` | Queries and blocked, only queries or only blocked | both |

## Refresh

| Card | Refreshed |
|---|---|
| `pihole.summary` | every minute |
| `pihole.blocked` | every minute |
| `pihole.activity` | every 5 minutes |

## What guests see

Guests see all three cards. They show only totals: no domain names and no client names. Guests never see the connection's address or password (see [Connections and secrets](../integrations.md#connections-and-secrets)).
