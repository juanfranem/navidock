# Architecture and stack

NaviDock is one program: a Go web server with the dashboard's web interface built into it. It needs no database, no other container and no internet connection to run. This page explains how the parts fit together; each decision has its reasoning in an [architecture decision record](../adr/README.md) (ADR).

## Stack

| Part | Built with | Why |
|---|---|---|
| Server | [Go](https://go.dev/), almost only its standard library | one static binary for every platform, little memory, no runtime to install |
| Web interface | [SvelteKit](https://svelte.dev/docs/kit) with [Svelte 5](https://svelte.dev/) and TypeScript, built as static files (`adapter-static`) | small JavaScript bundles, no server-side rendering needed |
| Packaging | the built interface is embedded in the binary with `go:embed` ([ADR 0001](../adr/0001-embed-frontend-in-go-binary.md)) | one file to run; the interface always matches the server |
| Storage | JSON files in the data directory, written atomically ([ADR 0003](../adr/0003-config-storage-json-file.md)) | nothing to set up or migrate by hand; easy to back up |
| Translations | a small in-house i18n module, English and Spanish ([ADR 0002](../adr/0002-in-house-i18n.md)) | no library for a handful of strings per screen |
| Docker image | a [distroless](https://github.com/GoogleContainerTools/distroless) static base, non-root user, multi-arch | about 5 MB compressed, nothing in it but NaviDock |
| Tests | Go tests, [Vitest](https://vitest.dev/) and [Playwright](https://playwright.dev/) | integrations are tested against recorded answers only, never real services |
| This site | [Zensical](https://zensical.org/) on GitHub Pages ([ADR 0055](../adr/0055-documentation-site.md)) | the same Markdown files are readable on GitHub |

Go dependencies, kept to a minimum: `golang.org/x/crypto` (Argon2id password hashes), `github.com/coreos/go-oidc` and `golang.org/x/oauth2` (single sign-on). The web interface has no runtime dependency beyond Svelte and SvelteKit themselves. See [Licences](licenses.md).

Measured for 1.0: about 6 MB of memory when idle, 64 kB of JavaScript (gzip) on first load, a 4.5–4.9 MB compressed image. The budgets are below 50 MB and below 150 kB ([Requirements](../user/install.md#requirements)).

## How a page is served

```mermaid
flowchart LR
    browser["Browser"]
    subgraph navidock["NaviDock: one Go process"]
        ui["Web interface<br/>static files inside the binary"]
        api["JSON API<br/>config, status, values, login"]
        fetch["Fetcher and cache"]
        out["Guarded outbound clients<br/>timeouts, size limits, address checks"]
    end
    data[("Data directory<br/>config.json, auth.json, sessions.json,<br/>secrets.json, plugins/")]
    services["Your services<br/>Jellyfin, Sonarr, Home Assistant,<br/>Unraid, feeds, AEMET…"]
    browser -- "GET /" --> ui
    browser -- "/api/…" --> api
    api --> fetch --> out --> services
    api <--> data
```

The browser never talks to your services directly.

1. The browser loads the interface: static files from inside the binary, under a strict Content-Security-Policy (only NaviDock's own scripts run).
2. The interface reads the dashboard with `GET /api/config` and draws boards, sections and cards.
3. For status dots and integration cards it asks the server (`/api/status`, `/api/values`). **The server** contacts your services, with the keys it keeps; the browser never gets a key and never talks to your services itself.
4. Edits are saved with `PUT /api/config`. The server validates the whole document, writes it atomically and keeps the previous version as `config.json.bak`.

[How it works](how-it-works.md) follows these steps, sign-in, single sign-on, plugin installs and releases in diagrams. The routes are listed in [HTTP API](api.md).

## How it is deployed

```mermaid
flowchart LR
    user["Browser"]
    proxy["Reverse proxy, optional<br/>HTTPS, sign-in"]
    nd["NaviDock<br/>container or binary, port 8080"]
    vol[("/data volume")]
    lan["Services on your network"]
    net["Internet, only when used<br/>feeds, AEMET, YouTube,<br/>GitHub for plugin installs"]
    user -- HTTPS --> proxy -- HTTP --> nd
    user -. "HTTP, home network" .-> nd
    nd --- vol
    nd --> lan
    nd --> net
```

NaviDock listens on plain HTTP: put a reverse proxy in front for HTTPS, and turn [login](../user/login.md) on before exposing it beyond your home network. Everything it keeps is in the data directory (`/data` in the image), so that is the only thing to back up ([Install](../user/install.md), [Backup](../user/troubleshooting.md#backup)).

## Server packages
The Go code lives in `internal/`, one package per concern:

| Package | Does |
|---|---|
| `server` | HTTP routes, the embedded interface, security headers and CSP, login endpoints, theme import |
| `config` | the dashboard document: schema, strict validation, versioned migrations ([ADR 0004](../adr/0004-config-data-model-and-layout.md)) |
| `auth` | optional login: users, Argon2id hashes, sessions, proxy sign-in, OIDC ([ADR 0012](../adr/0012-auth-architecture.md)) |
| `secrets` | connection keys and tokens, kept apart from the config so an export never contains them ([ADR 0023](../adr/0023-integration-connections-and-secrets.md)) |
| `integration` | the contract every card type implements, the registry, the fetcher and its cache ([ADR 0014](../adr/0014-integration-contract.md)); one sub-package per built-in service |
| `plugin` | parsing, checking and running declarative plugin packages ([ADR 0021](../adr/0021-external-plugins-architecture.md), [ADR 0022](../adr/0022-declarative-plugin-runtime.md)) |
| `outbound` | the only HTTP clients that contact other hosts, with timeouts, size limits and address checks ([ADR 0018](../adr/0018-integration-network-and-access.md)) |
| `status` | the online/offline checks of link cards |
| `atomicfile` | safe writes to the data directory |
| `release`, `semver` | versions, changelog and image tags for releases |

## Integrations and plugins
A card type, built-in or from a plugin, declares its options and how long its data stays fresh. When a browser asks for a card's value, the server returns the cached one or fetches it: at most one fetch per card at a time, a few at once in total, each with a deadline and a size limit. A failed refresh keeps showing the last good value with a warning ([ADR 0016](../adr/0016-integration-polling-and-cache.md)).

Built-in integrations are Go code in `internal/integration/<service>`. Plugins are **data, not code**: a JSON package says which address to ask and how to map the JSON answer onto one of NaviDock's own card views. NaviDock runs no plugin code, in the server or the browser. See [Writing a plugin](../plugins/README.md).

## Security model
- Login is optional and off at first; when on, every API call checks the session, and guests get a read-only view with sensitive parts removed.
- Keys live only in `secrets.json`; the interface and exports never contain them.
- Every request to another host goes through `outbound`: link-local and cloud-metadata addresses are always refused, and theme imports, plugin installs and integration requests cannot be redirected from the internet into your network.
- The page has a strict Content-Security-Policy; custom CSS and theme files can restyle, never run scripts ([Themes](../user/themes.md)).

Vulnerabilities are reported privately: see the [security policy](https://github.com/juanfranem/navidock/blob/main/SECURITY.md).

## Building from source
See [Building from source](../user/install.md#building-from-source) and [Contributing](https://github.com/juanfranem/navidock/blob/main/CONTRIBUTING.md) for the `make` targets, tests and release process.
