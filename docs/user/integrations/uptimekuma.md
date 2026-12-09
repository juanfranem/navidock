# Uptime Kuma

**Category:** [Monitoring](../integrations.md#monitoring)

Which of your monitors are up or down, read from one of your Uptime Kuma status pages. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Uptime Kuma: monitors

![The Uptime Kuma monitors card: a summary row with the status page's title and one row per monitor, each with its state](../../images/cards/uptimekuma.monitors.png)

`uptimekuma.monitors`: One row per monitor of the status page, in the order of the page, each with its state: up, down, pending, in maintenance, or unknown when it has no heartbeat yet. The first row is the status page's title, marked down if any monitor is down and as a warning if any is pending. The compact style shows how many monitors are up out of all of them. Monitor addresses are not shown. ([in the gallery](../cards.md#uptimekumamonitors))

## Connect

Add an "Uptime Kuma status page" in **Connections** with the address you open Uptime Kuma at (a sub-path behind a reverse proxy works) and the **slug** of a status page: the part after `/status/` in its address, for example `homelab` for `http://192.168.1.10:3001/status/homelab`. No password or key is needed. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Create the status page in Uptime Kuma first (**Status Pages**) and put on it the monitors you want to see: NaviDock only shows the monitors on that page. A status page is public in Uptime Kuma anyway, which is why this connection has no key. The slug may only have letters, digits, `-` and `_` (up to 64); anything else is refused before a request is sent. **Test** reads the status page and says if the slug does not exist.

Uptime Kuma keeps the answers of a status page for a few minutes, so the card can show a change of state that late.

## Key permissions

None: NaviDock reads two public pages of Uptime Kuma, `/api/status-page/<slug>` and `/api/status-page/heartbeat/<slug>`, with GET requests and nothing else. It does not use Uptime Kuma's admin interface or its metrics.

## Options

### `uptimekuma.monitors`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Uptime Kuma status page | required |
| `show` | All monitors, or only those that are not up | all |

## Refresh

| Card | Refreshed |
|---|---|
| `uptimekuma.monitors` | every minute |

## What guests see

Guests see this card. It holds only what your status page already shows to anyone: the title and the names and states of its monitors. Guests never see the connection's address or slug, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
