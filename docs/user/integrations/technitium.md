# Technitium DNS

**Category:** [Network](../integrations.md#network)

How many DNS queries a Technitium DNS Server answered and blocked in the last 24 hours, and the queries over time. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Technitium DNS: summary

![The Technitium DNS summary card: the share of blocked queries and the counts of queries, blocked, name not found, server failures, cached and clients](../../images/cards/technitium.summary.png)

`technitium.summary`: The number of DNS queries, how many were blocked, how many were answered "name not found", how many failed, how many came from the cache, and how many different clients asked, all for the last 24 hours. The compact style shows the share of blocked queries. Each number links to the web console. ([in the gallery](../cards.md#technitiumsummary))

### Technitium DNS: activity

![The Technitium DNS activity card: a chart of the queries and the blocked queries hour by hour](../../images/cards/technitium.activity.png)

`technitium.activity`: The queries and the blocked queries of the last 24 hours as a chart, one point per hour. ([in the gallery](../cards.md#technitiumactivity))

The numbers cover the last 24 hours in hourly steps, not "today since midnight" as Pi-hole's do, so they differ a little from the [DNS](dns.md) card's other rows.

## Connect

Add a "Technitium DNS server" in **Connections** with the address you open the web console at (usually port 5380; a sub-path behind a reverse proxy is kept) and an API token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the statistics of the last hour, so it also tells you whether the token works.

To create the token (Technitium 15.0 or later):

1. In the web console, **Administration**, **Users**: add a user (for example `navidock`) in a group that only has the **Dashboard: View** permission.
2. Sign in as that user, open **My Profile** (top right) and create an API token. It does not expire, and you can delete it there at any time.
3. Paste the token in the connection. Versions before 15.0 do not accept it in a header and are not supported.

NaviDock sends the token as `Authorization: Bearer ...`, only to the connection's own address and never after a redirect to another one. The token is kept only in the secrets file, like a key. With plain `http://` it crosses your network unencrypted: fine inside your home, use `https://` for anything else.

## Key permissions

NaviDock only reads the dashboard statistics (`GET /api/dashboard/stats/get`), so the user needs only **Dashboard: View**. If the user lacks it, the cards say the permission is missing. It never reads client names or domains, and it cannot pause blocking or change any setting.

## Options

### `technitium.summary`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Technitium DNS server | required |

### `technitium.activity`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Technitium DNS server | required |
| `series` | Which lines: queries and blocked, queries only, or blocked only | both |

## Refresh

| Card | Refreshed |
|---|---|
| `technitium.summary` | every minute |
| `technitium.activity` | every 5 minutes |

## What guests see

Guests see both cards. Guests never see the connection's address or token, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)). The cards hold only totals and a chart, no clients or domains.
