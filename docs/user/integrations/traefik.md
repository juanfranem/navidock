# Traefik

**Category:** [Network](../integrations.md#network)

How many routers, services and middlewares your Traefik v3 reverse proxy runs, and which routers and services are not working. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Traefik: overview

![The Traefik overview card: the number of routers, services and middlewares, and how many have warnings or errors](../../images/cards/traefik.overview.png)

`traefik.overview`: How many routers, services and middlewares Traefik runs (HTTP, TCP and UDP together), and how many warnings and errors there are in all of them. The stat is the number of routers. ([in the gallery](../cards.md#traefikoverview))

### Traefik: problems

![The Traefik problems card: the routers and services that are not working, errors first](../../images/cards/traefik.problems.png)

`traefik.problems`: The routers and services that are not working, errors first, then warnings, then by name. A router or service Traefik marks as disabled is an error and one it marks with a warning is a warning; a service whose servers are all down is an error and one with some down is a warning (the row says how many, for example `2/3 DOWN`). Each row shows the name (for example `whoami@docker`), its kind (HTTP router, TCP service, and so on) and the first error text Traefik gives, cut to 200 characters. Traefik puts router rules and server addresses in some of its error texts, so NaviDock keeps only the fixed words before them (for example `error while parsing rule`) and replaces any other address with `<url>`; other error texts can still name hosts. The stat is the number of problems; with none the card says all routers and services are working. Only the first 100 entries of each list are read, so a very large setup can have problems on later pages that the card does not show. ([in the gallery](../cards.md#traefikproblems))

Never shown, by either card: router rules, the addresses of your backend servers, middleware settings and entry point addresses. They are in Traefik's answers but NaviDock does not read them, and it removes them from error texts (it cuts a text after the word `rule` or `server URL` and replaces any other address with `<url>`). Error texts can still name a host, for example a domain Traefik could not use.

## Connect

Traefik's API has no sign-in of its own, so how you reach it matters. Pick one of these two setups and **never publish port 8080 (or any `api.insecure` port) to the internet**: it shows how your whole proxy is set up and needs no password.

**1. An open port on your LAN only.** Enable the API on the `traefik` entry point and keep that port inside your network (do not map it in your router, and do not put a router in front of it):

```yaml
# traefik.yml (static configuration)
api:
  insecure: true
entryPoints:
  traefik:
    address: ":8080"
```

Then use `http://<traefik host>:8080` as the address and leave the user name and password empty.

**2. A router to `api@internal` with `basicAuth` (recommended).** The API is served through Traefik itself and protected with a password:

```yaml
# dynamic configuration
http:
  routers:
    traefik-api:
      rule: Host(`traefik.example.com`)
      entryPoints: [websecure]
      service: api@internal
      middlewares: [traefik-auth]
      tls: {}
  middlewares:
    traefik-auth:
      basicAuth:
        users:
          # make the line with: htpasswd -nB navidock
          - "navidock:$2y$05$replace-with-your-own-hash"
```

Then use `https://traefik.example.com`, the user and that password (without the hash). If you set `api.basePath`, add it to the address.

Add a "Traefik API" in **Connections** with the address, and the user name and password if you use setup 2. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads `/api/overview`, so it also tells you whether the password works. NaviDock sends the password as HTTP Basic to this address only. After a refusal it sends nothing more until you fix the password and press **Test**.

**`forwardAuth` (Authelia, Authentik) is not supported**: a login page instead of the API is shown as "The answer was not valid". Give NaviDock the `basicAuth` router or the LAN port instead.

## Key permissions

Traefik's API is read-only, and NaviDock only sends GET requests to the `/api/overview` and the six router and service lists (never `/api/rawdata`, the support dump or the debug pages). The password of setup 2 is the one of the `basicAuth` user: it only opens that API, so make it a user of its own. It is kept only in the secrets file, never in the config or an export, and sent only to the connection's own address. To revoke it, remove the user from the middleware.

A password Traefik refuses shows "The service refused the credentials". A 404 means the API is not enabled or the address has the wrong base path.

## Options

### `traefik.overview`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Traefik API | required |

### `traefik.problems`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Traefik API | required |
| `limit` | The most routers and services to list, from 1 to 50 | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `traefik.overview` | every minute |
| `traefik.problems` | every minute |

## What guests see

Guests must sign in to see these cards (everyone while login is off): they show "Sign in to see this card" and nothing is requested from Traefik for a guest, because the cards hold the names of your routers and services. Guests never see the connection's address or password (see [Connections and secrets](../integrations.md#connections-and-secrets)).
