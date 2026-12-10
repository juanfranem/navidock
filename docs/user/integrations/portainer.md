# Portainer

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The Docker environments of your Portainer server and the containers of one of them, with their state. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Portainer: environments

![The Portainer environments card: three Docker environments, two up and one down](../../images/cards/portainer.environments.png)

`portainer.environments`: Every Docker environment (local Docker, agent and edge agent) with its state: up, down or unknown. Each row links to the environment in Portainer. Kubernetes and Azure environments are left out. The stat is up/total. ([in the gallery](../cards.md#portainerenvironments))

### Portainer: containers

![The Portainer containers card: Docker containers of one environment, most running, one unhealthy, one paused and one stopped](../../images/cards/portainer.containers.png)

`portainer.containers`: The Docker containers of one environment, by name (up to 50), each with its state: running, paused, stopped, in trouble (restarting or unhealthy), or in error (dead). Each row links to the container in Portainer. A container that is running but unhealthy counts as running in the stat (running/total). You choose the environment by its number. ([in the gallery](../cards.md#portainercontainers))

## Connect

Add a "Portainer server" in **Connections** with the address you open Portainer at (for example `https://portainer.lan:9443`; a sub-path is kept) and an access token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Create the token in Portainer under **My account → Access tokens → Add access token** and copy it when it is shown: Portainer shows it only once. Portainer uses a self-signed certificate by default: allow that in the connection's form ("Skip TLS certificate verification"), knowing it then trusts any certificate.

To find an environment's number, open it in Portainer and read the address bar: `…/#!/2/docker/dashboard` is environment 2. The environments card shows every environment you can see; the containers card needs one number.

## Key permissions

NaviDock only reads, unless you tick **Allow actions** on the connection (see below). The token acts with the rights of the user who created it, and Portainer Community Edition has no read-only role. Create the token for a user that has access only to the environments you want on the board (add the user to a team with access to just those), because a token with more rights could do more if it leaks. NaviDock sends `GET` requests: the environment list and the container list of an environment. The token does not expire unless you set an expiry; remove it in Portainer if it leaks.

### Start, stop and restart containers

Tick **Allow actions** on the connection (**Settings** → **Connections**) and turn login on: signed-in users then get **Start** on stopped containers and **Stop** and **Restart** on running ones, on the "Portainer: containers" card. Stop and restart ask for confirmation first; start does not. NaviDock sends one `POST` to Portainer's Docker proxy (`/api/endpoints/<environment>/docker/containers/<id>/start`, `stop` or `restart`) for a container the card is showing, nothing else: no create, remove or kill. Paused and dead containers offer nothing. With the checkbox off, or login off, no controls appear and the server refuses the request. See [Actions](../integrations.md#actions).

A wrong or removed token shows "The service refused the credentials". An environment number that does not exist shows "The service answered with error 404"; one that your user cannot see may show that or "The service refused the credentials" (Portainer answers 403).

## Options

### `portainer.environments`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Portainer server | required |

### `portainer.containers`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Portainer server | required |
| `environment` | The number of the environment (1 or more) | required |
| `show` | `all` containers or only the `running` ones | all |

## Refresh

| Card | Refreshed |
|---|---|
| `portainer.environments` | every minute |
| `portainer.containers` | every minute |

## What guests see

Guests see the environment and container names with their states, like the Unraid Docker card. The names of your containers are shown, so keep these cards off a board guests can open if that is a problem. Guests never see the connection's address or token, and the links into Portainer are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
