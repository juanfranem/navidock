# NUT (PeaNUT)

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The battery charge, load and runtime of a UPS served by [Network UPS Tools](https://networkupstools.org/) (NUT). NaviDock does not talk to NUT itself: it reads the HTTP interface of [PeaNUT](https://github.com/Brandawg93/PeaNUT), a small web front end for NUT that you run next to it (one container). PeaNUT is required. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### NUT (PeaNUT): UPS

![The NUT UPS card: two round meters: the battery charge at 100 % and the load at 25 % with 150 W in the middle](../../images/cards/peanut.ups.png)

`peanut.ups`: Two round meters, the battery charge and the load (with the power in watts when the UPS reports it), and the runtime left in minutes with the UPS status in words (for example "Online, Charging"). The battery meter turns orange when the UPS runs on battery or is at half charge, and red at 20 % or less, when the battery is low or when it needs replacing. A meter whose value the UPS does not report is left out. ([in the gallery](../cards.md#peanutups))

## Connect

Add a "PeaNUT server" in **Connections** with the address of PeaNUT's web interface, for example `http://192.168.1.10:8080` (NaviDock adds `/api/v1` itself; a sub-path behind a reverse proxy is kept). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Leave the user name and password empty unless you turned on authentication in PeaNUT. When you did, type that user name and password: NaviDock sends them as HTTP Basic, only to the connection's own address and never after a redirect to another one. A refused password is not retried: fix it and press **Test**.

## Key permissions

NaviDock only reads: it sends `GET` requests to PeaNUT's device list and device pages. It never sends commands to the UPS.

## Options

### `peanut.ups`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The PeaNUT server | required |
| `ups` | The name of the UPS in NUT (the part before `@` in `ups@host`); starts with a letter or digit, then letters, digits, `.`, `_`, `-` | the first UPS PeaNUT lists |

If the card says "Nothing to show yet", PeaNUT lists no UPS or does not know the name you typed (PeaNUT answers the same way to some of its own errors): check the UPS name.

## Refresh

| Card | Refreshed |
|---|---|
| `peanut.ups` | every 30 seconds |

## What guests see

Guests see this card like any other public card (see [Connections and secrets](../integrations.md#connections-and-secrets)): the charge, load and runtime, no names or addresses.
