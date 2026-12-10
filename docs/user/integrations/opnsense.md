# OPNsense

**Category:** [Network](../integrations.md#network)

The state of your OPNsense firewall's gateways, with their delay and packet loss, and the download and upload of one network interface over time. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### OPNsense: gateways

![The OPNsense gateways card: each gateway with its delay and packet loss, the ones that need attention first](../../images/cards/opnsense.gateways.png)

`opnsense.gateways`: Every gateway with its state, delay and packet loss as OPNsense reports them. A gateway that is down (or forced down) is an error, one with high delay or packet loss a warning, and one OPNsense has not judged yet shows as information. The ones that need attention come first, then the rest by name; up to 20 are shown. The stat is online/total. A firewall with no gateways shows an empty card. Addresses of the gateways are never read. ([in the gallery](../cards.md#opnsensegateways))

### OPNsense: traffic

![The OPNsense traffic card: a chart of the download and upload of the WAN interface](../../images/cards/opnsense.traffic.png)

`opnsense.traffic`: The download and upload speed of one interface in Mbit/s, as a chart; the stat is the current download. OPNsense only gives byte counters, so NaviDock works the speed out from two refreshes: **the chart starts empty**, the first speed appears one refresh (30 seconds) after the card is added, and a restart of NaviDock empties the history. A restart of the firewall (its counters start again from zero) leaves a gap in the chart. ([in the gallery](../cards.md#opnsensetraffic))

## Connect

1. In OPNsense open **System → Access → Users** and add a user just for NaviDock (for example `navidock`) with a password you will not use. Under **Effective Privileges** give it only the pages the cards read: **System: Gateways** and **Diagnostics: Traffic**. Nothing else is needed.
2. Edit that user and, in **API keys**, press the **+** button. OPNsense downloads a text file with two long values: `key=` (the API key) and `secret=` (the API secret). **OPNsense shows the secret only once**: if you lose the file, create a new key.
3. Add an "OPNsense firewall" in **Connections** with the address you open OPNsense at (for example `https://opnsense.lan`; the API is on the same address and port), the **key** and the **secret**. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the gateway status, so it also tells you whether the key, the secret and the privileges work.
4. OPNsense uses a self-signed certificate by default: allow that in the connection's form ("Skip TLS certificate verification"), knowing it then trusts any certificate.

**pfSense.** pfSense is not supported by NaviDock. It has no API of its own that NaviDock can rely on: the community REST API package is in maintenance mode and ends with the PHP it needs, and Netgate's new API signs in with a password session that NaviDock does not support yet. It will be revisited when Netgate publishes a documented API, ideally with API keys.

## Key permissions

NaviDock sends the key and the secret as HTTP Basic, and only to the connection's own address. The key is an ordinary connection field (it grants nothing without the secret); the secret is kept only in the secrets file, never in the config or an export. NaviDock only sends GET requests and changes nothing on the firewall. Because the user has only the two page privileges, anyone who obtains the key and secret can read gateway status and interface counters and nothing more. Delete the key in OPNsense to revoke it.

A key OPNsense refuses shows "The service refused the credentials"; after that nothing more is sent until you fix the secret and press **Test**. A user without the privilege shows "The key is missing the permission `System: Gateways`" (or `Diagnostics: Traffic`).

## Options

**The interface key.** The traffic card asks for the **lowercase identifier** of the interface, not its description: the one shown in **Interfaces → Overview** (for example `wan`, `lan`, `opt1`). The default is `wan`. OPNsense lists only enabled, physical interfaces: a VLAN or a PPPoE connection may appear under its own identifier, so try the one shown in the overview. An identifier that is not in the answer shows "The service's answer was not valid".

### `opnsense.gateways`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OPNsense firewall | required |

### `opnsense.traffic`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OPNsense firewall | required |
| `interface` | The interface's lowercase identifier, up to 32 letters, digits or `_` | `wan` |

## Refresh

| Card | Refreshed |
|---|---|
| `opnsense.gateways` | every 30 seconds |
| `opnsense.traffic` | every 30 seconds |

## What guests see

Guests must sign in to see these cards (everyone while login is off): they show "Sign in to see this card" and nothing is requested from your firewall for a guest, because the cards hold the names of your gateways. Guests never see the connection's address, key or secret (see [Connections and secrets](../integrations.md#connections-and-secrets)).
