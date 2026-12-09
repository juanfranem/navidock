# Unraid

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The array, the Docker containers, the virtual machines, the CPU and memory, the shares, the UPS and the notifications of your Unraid server. Needs Unraid 7.2 or later (or the Unraid Connect plugin). Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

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

### Unraid: system

![The Unraid system card: round meters for CPU and memory, with the time the server has been up under them](../../images/cards/unraid.system.png)

`unraid.system`: Round meters for the CPU in use and the memory in use (with the gigabytes in the middle), and under them how long the server has been up ("Up for 12 days"; hover for the boot time). The CPU meter turns yellow from 80 % and the memory meter from 85 %; both turn red from 95 %. Needs the `INFO:READ_ANY` permission. ([in the gallery](../cards.md#unraidsystem))

### Unraid: CPU and memory history

![The Unraid history card: two lines, CPU and memory in use, over the last hours](../../images/cards/unraid.load.png)

`unraid.load`: CPU and memory in use as two small lines, newest on the right; the compact style shows the CPU now. Unraid does not keep this history: **NaviDock keeps it in memory while a board with this card is open**, so the lines have gaps for the time nobody was looking and start empty after NaviDock restarts. At most 150 points are kept per line, about two and a half hours at one point a minute. Needs the `INFO:READ_ANY` permission. ([in the gallery](../cards.md#unraidload))

### Unraid: shares

![The Unraid shares card: five shares, each with its used space](../../images/cards/unraid.shares.png)

`unraid.shares`: Every share (sorted by name, up to 50) with its used space; the compact style shows the number of shares. Unraid does not tell disk shares (such as `disk1` or `cache`) from user shares, so both appear. Only signed-in users see this card (everyone while login is off). Needs the `SHARE:READ_ANY` permission. ([in the gallery](../cards.md#unraidshares))

### Unraid: UPS

![The Unraid UPS card: two round meters: the battery charge at 100 % and the load at 31 % with 186 W in the middle](../../images/cards/unraid.ups.png)

`unraid.ups`: Round meters for the battery charge and the load of your UPS (the load shows the power in watts in the middle when Unraid reports it), and the estimated runtime in minutes with the UPS status ("Online", "On Battery") as the stat. The battery meter turns yellow while the UPS runs on battery or from 50 % down, and red at 20 % or less, when the status says "Low Battery" or when Unraid says the battery needs replacing; the load meter turns yellow from 80 % and red from 95 %. Unraid's API reports one UPS: if it lists several, the first is shown. The card needs Unraid's built-in UPS service (apcupsd). A UPS that only the NUT plugin reads is not visible to Unraid's API, and neither is a server without a UPS: the card shows "Nothing to show yet". Needs the `CONFIG:READ_ANY` permission (see the note under [Key permissions](#key-permissions)). ([in the gallery](../cards.md#unraidups))

### Unraid: notifications

![The Unraid notifications card: four unread notifications, newest first, with an error, two warnings and a notice icon](../../images/cards/unraid.notifications.png)

`unraid.notifications`: The unread notifications of your Unraid server, newest first, each with its text and a level badge (information, warning or alert); the compact style shows how many are unread. Choose **All unread** or **Warnings and alerts only**, and how many to show (1 to 20, 10 by default). NaviDock only reads them: it never archives or marks a notification as read, so they stay unread in Unraid until you deal with them there. **Only signed-in users see this card** (everyone while login is off). Needs the `NOTIFICATIONS:READ_ANY` permission. ([in the gallery](../cards.md#unraidnotifications))

**Start and Stop.** While login is on, signed-in users get **Start** / **Stop** buttons on containers and VMs: only those two actions, nothing else (no restart, pause or removal). Stop asks first: docker gives a container 10 seconds before killing it, and **Unraid forces a VM off if it has not shut down after about 10 seconds**.

## Connect

Add an "Unraid server" in **Connections** with the address your browser ends at when you open Unraid (e.g. the `*.myunraid.net` one if `http://tower` redirects there) and an API key. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

Create a read-only key in the Unraid terminal with

```sh
unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"
```

(or in Settings → Management Access → API Keys). NaviDock only sends read queries (and, from the buttons above, start and stop) but does not check the rights of the key.

Each card needs one permission (the command above includes all of them except `SHARE:READ_ANY`, `CONFIG:READ_ANY` and `NOTIFICATIONS:READ_ANY`):

| Card | Permission |
|---|---|
| `unraid.array` | `ARRAY:READ_ANY` and `DISK:READ_ANY` |
| `unraid.docker` | `DOCKER:READ_ANY` |
| `unraid.vms` | `VMS:READ_ANY` |
| `unraid.system`, `unraid.load` | `INFO:READ_ANY` |
| `unraid.shares` | `SHARE:READ_ANY` (not in the command: add it to the list if you want this card) |
| `unraid.ups` | `CONFIG:READ_ANY` (not in the command: add it only if you want this card) |
| `unraid.notifications` | `NOTIFICATIONS:READ_ANY` (not in the command: add it to the list if you want this card) |

`CONFIG:READ_ANY` is a wide permission: besides the UPS it lets a key read other settings of the server. NaviDock asks for the UPS only, but a key with `CONFIG:READ_ANY` can read more if it leaks, so give it to the key only if you want the UPS card.

`INFO:READ_ANY` is also what every card uses to read the name of the server. When the key lacks a permission a card needs, the card says so: "The key is missing the permission `SHARE:READ_ANY`". A wrong key shows "The service refused the credentials" instead.

The **Start** and **Stop** buttons also need `DOCKER:UPDATE_ANY` and `VMS:UPDATE_ANY`: keep the key read-only if you do not want the buttons.

The system, history, shares, UPS and notifications cards need a current Unraid API: Unraid 7.2 or later, or update the Unraid Connect plugin on an older release. With an older API they show "The service sent an answer NaviDock cannot read".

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

### `unraid.system`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.load`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.shares`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.ups`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

### `unraid.notifications`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |
| `show` | `all` (every unread notification) or `warnings` (unread warnings and alerts only) | `all` |
| `limit` | How many notifications to show, 1 to 20 | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `unraid.array` | every minute |
| `unraid.docker` | every minute |
| `unraid.vms` | every minute |
| `unraid.system` | every 15 seconds while the board is open |
| `unraid.load` | every minute while the board is open (this is also the spacing of the points) |
| `unraid.shares` | every 5 minutes |
| `unraid.ups` | every 30 seconds while the board is open |
| `unraid.notifications` | every minute while the board is open |

## What guests see

Guests see the states, the meters (including the UPS) and the history lines, never the **Start** / **Stop** buttons (and neither does anyone while login is off). The shares and notifications cards are for signed-in users only: they show "Sign in to see this card" to guests, who never get the names of your shares or their sizes, nor the texts or the number of your notifications, and NaviDock does not ask Unraid for them on a guest's behalf. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
