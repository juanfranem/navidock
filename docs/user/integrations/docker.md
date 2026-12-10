# Docker

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The Docker containers of a host with their state, for a setup without Portainer or Unraid. NaviDock reads them through a **Docker socket proxy** that you run: a small container that answers only the requests you allow. NaviDock never mounts the Docker socket and never talks to the Docker daemon itself. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Docker: containers

![The Docker containers card: containers of one host, most running, one unhealthy, one paused and one stopped](../../images/cards/docker.containers.png)

`docker.containers`: The Docker containers of the host behind the proxy, by name (up to 50), each with its state: running, paused, stopped, in trouble (restarting or unhealthy), or in error (dead). The stat is running/total, and an unhealthy container that is running counts as running. The rows have no links, because a socket proxy has no web page. ([in the gallery](../cards.md#dockercontainers))

## Connect

Run a socket proxy next to NaviDock, then add a "Docker socket proxy" in **Connections** with its address (for example `http://docker-proxy:2375`). There is no key to type. Only `http://` and `https://` addresses are accepted: NaviDock cannot be pointed at a socket file or a `unix://` address. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

This Compose file runs NaviDock and the [Tecnativa docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy) (the [LinuxServer one](https://docs.linuxserver.io/images/docker-socket-proxy/) takes the same variables):

```yaml
services:
  navidock:
    image: ghcr.io/juanfranem/navidock:1
    container_name: navidock
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - navidock-data:/data
    networks:
      - default
      - socket

  docker-proxy:
    image: tecnativa/docker-socket-proxy   # add a version tag from the project's releases, and keep it pinned
    restart: unless-stopped
    environment:
      CONTAINERS: 1   # lets the container list through
      POST: 0         # refuses everything but GET and HEAD
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    networks:
      - socket        # nothing is published to the host

networks:
  socket:
    internal: true    # only NaviDock and the proxy can reach each other

volumes:
  navidock-data:
```

The Docker socket is mounted into the proxy only, never into NaviDock. The proxy is on a network of its own and publishes no port, so nothing else on your network can reach it. With this file the address to type is `http://docker-proxy:2375`. Click **Test** in the connection form: it asks for one container.

!!! warning "Keep the proxy read-only"
    Never point NaviDock at the Docker daemon's own port (2375 or 2376 on the host) or at a shared proxy that allows `POST`: whoever can reach those can start, stop and create containers. NaviDock cannot tell a proxy from a daemon, so the safety is in what you run. Keep `POST: 0` and turn on `CONTAINERS` only, unless you want [actions](#start-stop-and-restart-containers) on a proxy that only NaviDock uses. The `:ro` on the socket does not make the socket read-only (Docker's API still works through it); `POST: 0` is what refuses changes. `CONTAINERS: 1` also lets through the other `GET` requests under `/containers`: inspecting a container (which shows its environment variables, often with passwords), reading its logs, and exporting or archiving its files. The proxy also leaves a few read-only endpoints on by default (events, ping and version). So keep the proxy on a network only NaviDock can reach, and pin the proxy image to a version tag from the project's releases instead of `latest`, so an update never changes what it allows without you choosing it.

## Key permissions

There is no key. NaviDock sends `GET /containers/json` and nothing else, unless you turn on actions (see [Start, stop and restart](#start-stop-and-restart-containers)): never images, volumes or networks. The proxy must allow containers: with Tecnativa's, set `CONTAINERS=1`. A proxy that refuses them shows "The key is missing the permission CONTAINERS" on the card and in the connection test. Other answers, such as 404 or a server error, show "The service answered with error 404" (or the number it sent), which usually means the address is not a socket proxy.

### Start, stop and restart containers

Off by default, and it needs three things: login turned on, **Allow actions** ticked on the connection (**Settings** → **Connections**), and the matching permissions on the socket proxy: keep `POST: 0` and add `ALLOW_START: 1`, `ALLOW_STOP: 1` and `ALLOW_RESTARTS: 1` (Tecnativa's narrow flags for `containers/<id>/start`, `stop` and `restart`; `ALLOW_RESTARTS` also allows `kill`). Signed-in users then get **Start** on stopped containers and **Stop** and **Restart** on running ones. Stop and restart ask for confirmation first; start does not. NaviDock sends one `POST /containers/<id>/start`, `stop` or `restart` for a container the card is showing, nothing else. Paused and dead containers offer nothing. A proxy without those permissions answers 403 and the card shows "The key is missing the permission ALLOW_START / ALLOW_STOP / ALLOW_RESTARTS (or POST)". See [Actions](../integrations.md#actions).

!!! danger "`POST: 1` is a lot of power"
    Prefer the three narrow flags above. `POST: 1` is only a fallback for proxies that lack them. With `POST` on, **anything that can reach the proxy can create, start, stop and change containers**, including a privileged container that gives root on the host: the proxy cannot limit what a `POST` does, and NaviDock only chooses what it sends. So use a proxy that **only NaviDock can reach** (the internal network in the Compose file above, no published port), never share it with other tools, and never reuse the read-only proxy that others use. If you do not need actions, keep `POST: 0`.

## Options

### `docker.containers`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Docker socket proxy | required |
| `show` | `all` containers or only the `running` ones | all |

## Refresh

| Card | Refreshed |
|---|---|
| `docker.containers` | every 30 seconds |

## What guests see

Guests see the container names with their states, like the Unraid Docker card and the Portainer containers card. The names of your containers are shown, so keep this card off a board guests can open if that is a problem. Guests never see the proxy's address (see [Connections and secrets](../integrations.md#connections-and-secrets)).
