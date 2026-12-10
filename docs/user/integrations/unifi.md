# UniFi Network

**Category:** [Network](../integrations.md#network)

The devices of your UniFi Network console with their state, how many clients are connected, the gateway's load and the traffic of its internet connection. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### UniFi: devices

![The UniFi devices card: the adopted devices, the ones that need attention first, each with its state](../../images/cards/unifi.devices.png)

`unifi.devices`: Every adopted device with its state: online, a warning while it updates, gets ready or waits for adoption, an error while it is offline, isolated or has lost its connection. The ones that need attention come first, then the rest by name; a device without a name shows its model. The stat is online/total. ([in the gallery](../cards.md#unifidevices))

### UniFi: clients

![The UniFi clients card: the number of connected clients, wired, wireless and over VPN](../../images/cards/unifi.clients.png)

`unifi.clients`: How many clients are connected, and how many of them are wired, wireless and on a VPN. Only numbers: names, MAC addresses and IP addresses of your clients are never read. The stat is the total. ([in the gallery](../cards.md#unificlients))

### UniFi: gateway

![The UniFi gateway card: two rings with the CPU and memory use of the gateway and how long it has been up](../../images/cards/unifi.gateway.png)

`unifi.gateway`: The CPU and memory use of the site's gateway as two rings (a warning from 80 % and an error from 95 %) and how long it has been up. It uses the first device that is a gateway; a site without one shows "Nothing to show yet". ([in the gallery](../cards.md#unifigateway))

### UniFi: WAN traffic

![The UniFi WAN card: a chart of the download and upload of the gateway's internet connection](../../images/cards/unifi.wan.png)

`unifi.wan`: The download and upload speed of the gateway's uplink in Mbit/s, as a chart; the stat is the current download. A gateway with two internet connections shows the one in use. **The chart starts empty** and grows with every refresh: NaviDock keeps the history in memory only, so a restart empties it. ([in the gallery](../cards.md#unifiwan))

## Connect

You need **UniFi Network 9.0 or newer**, which has the official Integration API. Older controllers and the classic login with a user name and password are not supported.

1. In UniFi Network open **Settings → Control Plane → Integrations** and choose **Create API Key**. Give it a name such as `navidock` and copy the key when it is shown.
2. Add a "UniFi Network console" in **Connections** with the address you open UniFi Network at (for example `https://unifi.lan`; a sub-path behind a reverse proxy is kept) and the key. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the application's version, so it also tells you whether the key works.
3. A console uses a self-signed certificate by default: allow that in the connection's form ("Skip TLS certificate verification"), knowing it then trusts any certificate.

On a self-hosted Network Application (not a UniFi OS console) the Integration API can sit on another port or path. Use the address that answers `/proxy/network/integration/v1/info` in your browser.

## Key permissions

**The key has the rights of the administrator who creates it, and UniFi offers no read-only key.** NaviDock only sends GET requests and never calls any of the API's actions (restart, power-cycle, authorize guests, and so on), but anyone who gets the key can use it for all of them. It is kept only in the secrets file, never in the config or an export, and sent only to the connection's own address. Create it as a separate administrator if you can, and delete the key in UniFi to revoke it. UniFi keys do not expire unless you set an expiry.

A key that UniFi refuses shows "The service refused the credentials". A key without access to the API shows "The key is missing the permission `Network-API`".

## Options

If no site matches, the card says the answer was not valid: check the site's name in UniFi (Settings → System → Site). The site name is matched in any case.

### `unifi.devices`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |
| `limit` | The most devices to list, from 1 to 50 | 20 |

### `unifi.clients`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

### `unifi.gateway`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

### `unifi.wan`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

## Refresh

| Card | Refreshed |
|---|---|
| `unifi.devices` | every minute |
| `unifi.clients` | every minute |
| `unifi.gateway` | every 30 seconds |
| `unifi.wan` | every 30 seconds |

## What guests see

Guests must sign in to see these cards (everyone while login is off): they show "Sign in to see this card" and nothing is requested from your console for a guest, because the cards hold the names of your devices. Guests never see the connection's address or key, and nothing is requested from your console for them (see [Connections and secrets](../integrations.md#connections-and-secrets)).
