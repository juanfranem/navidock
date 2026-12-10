# Synology DSM

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The processor load, the memory in use and the volumes of your Synology NAS. Needs DSM 7. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Synology: system

![The Synology system card: round meters for the CPU at 22 % and the memory at 41 %](../../images/cards/synology.system.png)

`synology.system`: Round meters for the CPU in use and the memory in use; the compact style shows the CPU %. The CPU meter turns yellow from 80 % and the memory meter from 85 %; both turn red from 95 %. ([in the gallery](../cards.md#synologysystem))

### Synology: volumes

![The Synology volumes card: two volumes, each with its state and used space](../../images/cards/synology.volumes.png)

`synology.volumes`: Every volume (up to 50) with its state and used space; the compact style shows the volumes in a normal state out of the total. A degraded or attention volume shows as a warning and a crashed one as an error. ([in the gallery](../cards.md#synologyvolumes))

## Connect

Add a "Synology DiskStation" in **Connections** with the address you open DSM at (for example `https://nas.example.com:5001`), a user name and its password. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Use an `https://` address: NaviDock sends the password on each sign-in, and over plain `http://` anyone on the network could read it.

DSM has no read-only API keys, so NaviDock signs in with that user and password, like a browser does:

- It sends the password **only** to the connection's own address, never after a redirect to another one, and never to your browser, the logs or an error message.
- The session stays in NaviDock's memory only; NaviDock signs out when you change or remove the connection.
- It never retries a refused password by itself, and sends at most 4 wrong ones to your NAS (cards and **Test** together) in 2 hours, so a typo cannot make DSM's auto-block ban NaviDock. If the password is refused, fix it and press **Test**.
- **Accounts with two-step verification (2FA) are not supported.** Create a dedicated user for NaviDock without it and give it only the access below. A 2FA account shows "The service refused the credentials".
- NaviDock only reads. It never changes anything on the NAS.

## Key permissions

DSM only answers these two reads to users in the **administrators** group, so the user must be one. Make a dedicated user for NaviDock, with a long password, no 2FA and no access to the shared folders or applications. When the user lacks the right, the card says "The key is missing the permission administrators".

## Options

### `synology.system`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Synology DSM server | required |

### `synology.volumes`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Synology DSM server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `synology.system` | every 30 seconds |
| `synology.volumes` | every 5 minutes |

## What guests see

Guests see these cards like any other public card (see [Connections and secrets](../integrations.md#connections-and-secrets)): the load, the volume names, states and used space, never the connection's address, user name or password.
