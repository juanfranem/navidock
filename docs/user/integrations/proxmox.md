# Proxmox VE

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The nodes, virtual machines and containers of your Proxmox VE server, with their state and memory in use. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Proxmox: nodes

![The Proxmox nodes card: three nodes, two online with their memory in use and one offline](../../images/cards/proxmox.nodes.png)

`proxmox.nodes`: Every node of your server or cluster with its state (online, offline or unknown) and the memory it is using. The stat is online/total. Only signed-in users see this card (everyone while login is off). ([in the gallery](../cards.md#proxmoxnodes))

### Proxmox: virtual machines and containers

![The Proxmox guests card: virtual machines and containers, the running ones first with their memory in use](../../images/cards/proxmox.guests.png)

`proxmox.guests`: Every virtual machine (QEMU) and container (LXC) with its state and, while it runs, the memory it is using. Running ones come first, then the rest by name; templates are left out. You can show only virtual machines or only containers, only one node, or only the running ones. The stat is running/total after the kind and node you chose. ([in the gallery](../cards.md#proxmoxguests))

## Connect

Add a "Proxmox VE server" in **Connections** with the address you open the Proxmox web interface at (for example `https://pve.lan:8006`; one node of a cluster is enough) and an API token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

The token is the whole text `user@realm!tokenid=secret-uuid`, for example `root@pam!navidock=0f1e2d3c-…`. Create it in Proxmox under **Datacenter → Permissions → API Tokens → Add** and copy the secret when it is shown: Proxmox shows it only once. A fresh Proxmox server uses a self-signed certificate: allow that in the connection's form ("Skip TLS certificate verification"), knowing it then trusts any certificate.

## Key permissions

NaviDock only reads. Give the user (or the token itself, when you keep **Privilege Separation** on, which is the default) the built-in **PVEAuditor** role on the path `/` under **Datacenter → Permissions → Add**: it can look but not change anything. A token with Privilege Separation has no rights of its own, so give the role to the token, not only to its user.

Proxmox does not refuse a token that lacks a right: it leaves out what the token may not see. NaviDock turns that into a message:

| Card | Privilege | Without it |
|---|---|---|
| `proxmox.nodes` | `Sys.Audit` | "The key is missing the permission `Sys.Audit`" |
| `proxmox.guests` | `VM.Audit` | a token without it sees no guests, so the card is empty; a refusal says "The key is missing the permission `VM.Audit`" |

The nodes card also shows the `Sys.Audit` message when no node reports its memory, which can happen for a moment right after a node boots, not only when the privilege is missing. A wrong token shows "The service refused the credentials". The token does not expire unless you set an expiry when you create it; delete it in Proxmox if it leaks.

## Options

### `proxmox.nodes`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Proxmox VE server | required |

### `proxmox.guests`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Proxmox VE server | required |
| `show` | `all` or only the `running` ones | all |
| `kind` | `all`, only virtual machines (`qemu`) or only containers (`lxc`) | all |
| `node` | Only the guests of the node with exactly this name (for example `pve1`) | empty (every node) |

## Refresh

| Card | Refreshed |
|---|---|
| `proxmox.nodes` | every minute |
| `proxmox.guests` | every minute |

## What guests see

Guests see the guest names, their states and memory in use on the guests card, like the Unraid Docker and VM cards, so keep that card off a board guests can open if the names of your machines are a problem. The nodes card is for signed-in users only: it shows "Sign in to see this card" to guests, who never get the host names of your nodes. Guests never see the connection's address or token, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
