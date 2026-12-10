# Configuration

NaviDock has two kinds of settings:

- **Host settings**, given as command-line flags or `NAVIDOCK_*` environment variables: where it listens and stores its data, how it trusts your reverse proxy, single sign-on. They are read at start-up and are deliberately not editable from the web panel. This page lists all of them.
- **Dashboard settings**, changed in the web UI and stored in the data directory: boards, cards, connections, theme, login on/off, users, plugins. See [Settings in the web UI](#settings-in-the-web-ui).

Most flags have a matching variable (see the tables); when both are given, the flag wins. In Docker, pass variables with `-e NAME=value` (or `environment:` in Compose) and flags after the image name (`docker run … ghcr.io/juanfranem/navidock:1 -no-plugins`).

## Server

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-addr` | `NAVIDOCK_ADDR` | `:8080` | Address and port to listen on, e.g. `:9000` or `127.0.0.1:8080`. In Docker change the variable, not the flag: the healthcheck reads it too. |
| `-healthcheck` | — | — | Ask the server on `-addr` whether it is healthy and exit (0 healthy, 1 not). Used by the Docker image's healthcheck. |
| `-version` | — | — | Print the version (`1.2.3` for a release, `dev-<commit>` otherwise) and exit, without opening the data directory. |

## Data directory

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-data` | `NAVIDOCK_DATA_DIR` | `./data` (`/data` in the Docker image) | Directory holding everything NaviDock keeps. It must be writable; NaviDock refuses to start otherwise. |

NaviDock keeps its configuration in one file, `config.json`, inside the data directory. Each save keeps the previous version as `config.json.bak` (one level of undo, not a backup). The other files are listed in [Backup](troubleshooting.md#backup).

## Login and sessions

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-secure-cookies` | `NAVIDOCK_SECURE_COOKIES` | off | Set to `true` behind an HTTPS reverse proxy so the session cookie is only sent over HTTPS. Direct HTTPS connections get it automatically. |
| `-reset-auth` | — | — | Turn login off, keep the users, sign everyone out, and exit. Run it while NaviDock is stopped (see [Locked out](troubleshooting.md#locked-out)). |

Login itself is turned on in the web UI; see [Login](login.md).

## Proxy authentication

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-trusted-proxies` | `NAVIDOCK_TRUSTED_PROXIES` | none | Comma-separated IPs or CIDRs of your reverse proxies. Their `X-Forwarded-For` / `X-Forwarded-Proto` (and the auth header below) are believed; nobody else's. `0.0.0.0/0` and `::/0` are refused. |
| `-auth-header` | `NAVIDOCK_AUTH_HEADER` | none | Header in which the proxy passes the signed-in user, e.g. `Remote-User`. Needs `-trusted-proxies`. |

Read [Sign-in through your reverse proxy](login.md#sign-in-through-your-reverse-proxy) before setting these: the header gives full access, so it must only be believed from your proxy.

## Single sign-on (OIDC)

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-oidc-issuer` | `NAVIDOCK_OIDC_ISSUER` | none | The provider's issuer URL (https; http only on localhost). |
| `-oidc-client-id` | `NAVIDOCK_OIDC_CLIENT_ID` | none | The client id registered at the provider. |
| `-oidc-client-secret-file` | `NAVIDOCK_OIDC_CLIENT_SECRET_FILE` | none | File holding the client secret (read once at start-up; a trailing newline is ignored). |
| — | `NAVIDOCK_OIDC_CLIENT_SECRET` | none | The client secret itself, if you cannot use a file. A secret file wins over it. |
| `-oidc-redirect-url` | `NAVIDOCK_OIDC_REDIRECT_URL` | none | `https://<your NaviDock host>/api/auth/oidc/callback`, registered exactly at the provider. |
| `-oidc-name` | `NAVIDOCK_OIDC_NAME` | `SSO` | Provider name on the sign-in button ("Sign in with …"). |

Set all four of issuer, client id, secret and redirect URL, or none. Details and provider notes: [Single sign-on (OIDC)](login.md#single-sign-on-oidc).

## Host names

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-allowed-hosts` | `NAVIDOCK_ALLOWED_HOSTS` | none | Comma-separated host names NaviDock answers to, besides `localhost` and IP addresses, e.g. `navidock.home.lan,dash.example.com`. |

See [Host names](login.md#host-names).

## Plugins

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-no-plugins` | `NAVIDOCK_NO_PLUGINS` | off | Set to `1` to start without loading installed plugins, to recover from a bad one. Nothing in `plugins/` changes. |
| `-check-plugin` | — | — | `navidock -check-plugin navidock-plugin.json` checks a plugin package as an install on this version would, prints `ok <id> <version>` or one `<path>: <code>` line per problem, and exits (0 valid, 1 not). It is for plugin authors: it reads only that file, opens no data directory and contacts no server. |

See [Plugins](plugins.md) and the [plugin author guide](../plugins/README.md).

## Settings in the web UI
These are not environment variables. General options, the theme and custom CSS are on the **Settings** page (the **Settings** link in the header, next to **Edit**); everything else is in the edit toolbar after **Edit**. Both are saved with **Save**:

| Setting | Where |
|---|---|
| Boards, sections and cards | **Edit** → **Add board**, **Add section**, **Add card**, or the settings button of each (see [Dashboards](dashboards.md)) |
| Load icons from other sites | **Settings** → **General** (see [Icons and privacy](dashboards.md#icons-and-privacy)) |
| Colour scheme and colours, themes from a web address | **Settings** → **Appearance** |
| Custom CSS | **Settings** → **CSS** |
| Services cards connect to, and their keys | **Settings** → **Connections** (see [Connections and secrets](integrations.md#connections-and-secrets)) |
| Login on/off, guest view, users | **Settings** → **Users and login** (see [Login](login.md)) |
| Plugins | **Settings** → **Plugins** (see [Plugins](plugins.md)) |
| Your password, single sign-on link | the menu with your name |
| Export and import the whole dashboard | **Settings** → **General**, **Export config** / **Import config** (see [Import and export](dashboards.md#import-and-export)) |

![The Settings page, General section: the icons setting and Export config / Import config](../images/settings.png)
