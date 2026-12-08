# Unraid

The array, the Docker containers and the virtual machines of your Unraid server. Needs Unraid 7.2 or later (or the Unraid Connect plugin). Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Unraid: array

![The Unraid array card: the array's used space, then each disk with its state, used space and temperature](../../images/cards/unraid.array.png)

`unraid.array`: The array's state and used space, then every parity, data and cache disk with its state, used space and temperature (sizes and states in your language); the compact style shows the array's used %. ([in the gallery](../cards.md#unraidarray))

### Unraid: Docker containers

![The Unraid Docker card: a list of containers, each with its state; most are running, one paused and one stopped](../../images/cards/unraid.docker.png)

`unraid.docker`: Every container with its state (sorted by name), and a link to each container's web UI when its template has one (`[IP]`/`[PORT:n]` placeholders are filled with the address of the Unraid connection; anything that is not a plain http(s) link is left out); the compact style shows running/total. With Docker turned off the card shows the service as stopped. ([in the gallery](../cards.md#unraiddocker))

### Unraid: virtual machines

![The Unraid virtual machines card: three virtual machines, two running and one stopped](../../images/cards/unraid.vms.png)

`unraid.vms`: Every VM with its state (sorted by name); the compact style shows running/total. With VMs turned off the card shows the service as stopped. ([in the gallery](../cards.md#unraidvms))

**Start and Stop.** While login is on, signed-in users get **Start** / **Stop** buttons on containers and VMs: only those two actions, nothing else (no restart, pause or removal). Stop asks first: docker gives a container 10 seconds before killing it, and **Unraid forces a VM off if it has not shut down after about 10 seconds**.

## Connect

Add an "Unraid server" in **Connections** with the address your browser ends at when you open Unraid (e.g. the `*.myunraid.net` one if `http://tower` redirects there) and an API key. To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

Create a read-only key in the Unraid terminal with

```sh
unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"
```

(or in Settings → Management Access → API Keys). NaviDock only sends read queries (and, from the buttons below, start and stop) but does not check the key's rights.

The **Start** and **Stop** buttons also need `DOCKER:UPDATE_ANY` and `VMS:UPDATE_ANY`: keep the key read-only if you do not want the buttons.

## Options

### `unraid.array`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.docker`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.vms`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `unraid.array` | every minute |
| `unraid.docker` | every minute |
| `unraid.vms` | every minute |

## What guests see

Guests see the states only, never the **Start** / **Stop** buttons (and neither does anyone while login is off). Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
