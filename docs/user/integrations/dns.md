# DNS (Pi-hole, AdGuard Home, Technitium)

**Category:** [Network](../integrations.md#network)

One card with the DNS numbers of your Pi-hole, your AdGuard Home and your Technitium DNS together. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### DNS (Pi-hole, AdGuard Home, Technitium)

![The DNS card: the share blocked of a Pi-hole, an AdGuard Home and a Technitium DNS server added up, with a total row and one row per server](../../images/cards/dns.summary.png)

`dns.summary`: The DNS queries and blocked queries of the servers you choose, added up (Pi-hole's and AdGuard Home's cover today, Technitium's the last 24 hours). The number is the share blocked of the total. The list has a "Total" row (when more than one server answers) and one row per server, each as `queries · blocked · share blocked`, for example `18342 · 4021 · 21.9 %`. Each server row links to that server's own web interface. ([in the gallery](../cards.md#dnssummary))

If a server does not answer (it is down, or the password was rejected or is missing), the card still shows the other one and puts one row at the top for it: "Pi-hole did not answer", "Pi-hole: check the password" or "Technitium DNS: check the API token", and it is tried again at the next refresh. Only when every server you chose fails does the card show an error.

## Connect

No connection needed of its own: the card uses the connections you saved for [Pi-hole](pihole.md), [AdGuard Home](adguard.md) and [Technitium DNS](technitium.md). Its form has one choice per product, each listing the connections of that product (**Manage connections** opens the dialog); leave one on **Not used** to skip it, and choose at least one. To read two servers of the same product, add a second card. Removing a connection that a DNS card uses is refused until you change the card.

Pi-hole and AdGuard Home refuse sign-ins for a while after several wrong passwords. The DNS card signs in the way the single cards do and shares the session of the same connection, so it does not add sign-ins or use up the attempts NaviDock allows for that server.

## Key permissions

NaviDock only sends read requests and does not check what the credentials allow. Each server is asked with its own address and its own password: a credential is only ever sent to the address it was saved for, and never to the other server.

## Options

### `dns.summary`

| Option | Meaning | Default |
|---|---|---|
| `pihole` | The Pi-hole server to read, or "Not used" | not used |
| `adguard` | The AdGuard Home server to read, or "Not used" | not used |
| `technitium` | The Technitium DNS server to read, or "Not used" | not used |

At least one of `pihole`, `adguard` and `technitium` must be chosen.

## Refresh

| Card | Refreshed |
|---|---|
| `dns.summary` | every minute |

## What guests see

Guests see this card, like the Pi-hole, AdGuard Home and Technitium DNS cards it is made of: it only shows counts, no domain or client names (see [Connections and secrets](../integrations.md#connections-and-secrets)).
