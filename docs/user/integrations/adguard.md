# AdGuard Home

**Category:** [Network](../integrations.md#network)

How many DNS queries AdGuard Home answered and blocked, whether its protection is on, and the queries over time. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### AdGuard Home: summary

![The AdGuard Home summary card: the share of blocked queries and the counts of queries, blocked, safe browsing, parental control, safe search and the average time](../../images/cards/adguard.summary.png)

`adguard.summary`: The number of DNS queries, how many were blocked, how many were replaced by safe browsing, parental control and safe search, and the average time AdGuard Home took to answer in milliseconds. The compact style shows the share of blocked queries. ([in the gallery](../cards.md#adguardsummary))

### AdGuard Home: blocked

![The AdGuard Home blocked card: a ring showing the percentage of blocked queries](../../images/cards/adguard.blocked.png)

`adguard.blocked`: A ring with the share of blocked queries. It turns to a warning, labelled "Protection off", when protection is switched off or paused, and to an error, labelled "Not running", when AdGuard Home's DNS server is not running. ([in the gallery](../cards.md#adguardblocked))

### AdGuard Home: activity

![The AdGuard Home activity card: a chart of the queries and the blocked queries over time](../../images/cards/adguard.activity.png)

`adguard.activity`: The queries and the blocked queries over time as a chart. The time span and the step follow the statistics setting of AdGuard Home: one point per hour for up to 7 days of statistics, one per day for longer, and never more than the newest 150 points. ([in the gallery](../cards.md#adguardactivity))

## Connect

Add an "AdGuard Home server" in **Connections** with the address you open AdGuard Home at (a sub-path behind a reverse proxy is kept), and the user name and password of its web interface. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. If no users are set up in AdGuard Home, leave both empty. **Test** reads the server's status, so it also tells you whether the password works.

NaviDock sends the user name and password as HTTP Basic, only to the connection's own address and never after a redirect to another one. The password is kept only in the secrets file, like a key. With plain `http://` the password crosses your network unencrypted: fine inside your home, use `https://` for anything else.

**AdGuard Home blocks an address for a while after several wrong passwords.** NaviDock therefore does not retry a refused password: after AdGuard Home answers 401 the cards keep saying so and nothing more is sent, however long you wait. Old AdGuard Home versions (before about v0.107.64) answer a wrong password with 403 instead: there NaviDock cannot tell it was refused and sends it again on every refresh, so keep AdGuard Home up to date. To try again, fix the password and press **Test**; saving a new password also starts fresh. NaviDock also limits the refused passwords it sends to one server, cards and **Test** together, to 4 within 2 hours.

## Key permissions

NaviDock reads AdGuard Home's status and statistics, and only changes protection if you turn on actions. It never reads clients, domains or the query log. Use a normal user of the web interface.

**Pause protection.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), the `adguard.blocked` card gets **Pause 5 min**, **Pause 30 min**, **Pause until resumed** and **Resume blocking**. They need no confirmation and do nothing else: no change of filters, rules or settings. NaviDock sends one `POST /control/protection` with the duration. While protection is paused, ads, trackers and anything on your filter lists resolve for every device that uses this AdGuard Home, until the time ends or someone resumes it. The summary and activity cards and the merged [DNS](dns.md) card never show the buttons. With the checkbox off, or for a guest, nothing is sent to AdGuard Home. See [Actions](../integrations.md#actions).

## Options

### `adguard.summary`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |

### `adguard.blocked`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |

### `adguard.activity`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |
| `series` | Which lines: queries and blocked, queries only, or blocked only | both |

## Refresh

| Card | Refreshed |
|---|---|
| `adguard.summary` | every minute |
| `adguard.blocked` | every minute |
| `adguard.activity` | every 5 minutes |

The numbers cover the period set in AdGuard Home (Settings, General settings, Statistics retention), not a fixed one.

## What guests see

Guests see these cards. Guests never see the connection's address, user name or password, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)). The cards hold only totals and a chart, no clients, domains or names.
