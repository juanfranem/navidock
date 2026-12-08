# How it works

The main flows inside NaviDock, one diagram each. [Architecture and stack](architecture.md) shows the parts; this page shows how they talk to each other. Each section names the decision record (ADR) with the reasoning.

- [Integration card values](#integration-card-values) · [Status checks](#status-checks) · [Saving the dashboard](#saving-the-dashboard) · [Signing in](#signing-in) · [Single sign-on](#single-sign-on) · [Installing a plugin](#installing-a-plugin) · [Releases](#releases)

## Integration card values
The browser never talks to your services. It asks NaviDock for the values of the cards on the open board, and NaviDock answers from its cache or asks the service itself, with the key it keeps ([ADR 0016](../adr/0016-integration-polling-and-cache.md), [ADR 0018](../adr/0018-integration-network-and-access.md)).

```mermaid
sequenceDiagram
    participant B as Browser
    participant S as NaviDock
    participant C as Value cache
    participant U as Your service
    B->>S: GET /api/values?cards=…
    S->>C: value of each card
    alt a fresh value is cached
        C-->>S: cached value
    else the value is old
        C-->>S: old value, at once
        C->>U: refresh in the background
        U-->>C: JSON answer
    else there is no value yet
        C->>U: request with the connection's key
        U-->>C: JSON answer
        C-->>S: new value
    end
    S-->>B: value, age and error of each card
```

- The page asks again every 10 to 60 seconds (the shortest refresh time among the board's cards), and only while its tab is visible.
- Each card type says how long its value stays fresh: from 10 seconds for built-in cards and from 5 minutes for plugin cards, up to 24 hours.
- At most one request per card runs at a time and four in total, each with a 20-second deadline and a 64 KiB limit on the value.
- While an old value is being refreshed, the old value is shown. When a refresh fails, the last good value stays with a warning, and NaviDock waits at least 5 minutes before trying that card again.
- Requests to other hosts go through one guarded client: link-local and cloud-metadata addresses are always refused, redirects are limited, and the key is sent only to the connection's own address.

## Status checks
The dot on a link card works the same way, with a simpler request ([Status checks](../user/dashboards.md#status-checks)).

```mermaid
sequenceDiagram
    participant B as Browser
    participant S as NaviDock
    participant L as Linked service
    B->>S: GET /api/status?cards=…
    alt checked less than 30 s ago
        S-->>B: last result
    else
        S->>L: HEAD the card's URL (5 s timeout)
        L-->>S: status code
        S-->>B: up or down, status code, response time
    end
```

The page asks every 60 seconds while its tab is visible. A service that answers `405` or `501` to `HEAD` is asked again with `GET`. A network error or a status of 500 or more counts as down; anything else counts as up.

## Saving the dashboard
The whole dashboard is one JSON document. Saving replaces it, never patches it ([ADR 0003](../adr/0003-config-storage-json-file.md), [ADR 0005](../adr/0005-config-rest-api.md)).

```mermaid
flowchart TD
    save["PUT /api/config<br/>with the version the editor loaded (If-Match)"] --> read{"Readable JSON with<br/>only known fields?"}
    read -- no --> unreadable["422"]
    read -- yes --> same{"Still the<br/>saved version?"}
    same -- "no: someone else saved" --> stale["412: the editor reloads and asks"]
    same -- yes --> valid{"Document valid?"}
    valid -- no --> problems["422 with the list of problems"]
    valid -- yes --> bak["Copy the current file to config.json.bak"]
    bak --> write["Write a temporary file, flush it,<br/>rename it over config.json"]
    write --> prune["Forget the keys of connections<br/>that no longer exist"]
    prune --> ok["Answer with the new version"]
```

- Validation is strict: unknown fields are refused, and so is a document with more than 50 boards, 50 sections per board, 200 cards per section or 50 connections.
- A request without `If-Match` is answered `428`, and a document over 1 MiB `413`.
- A file written by an older NaviDock is upgraded at start-up, after a copy is kept as `config.v<N>.bak`. A file that cannot be read is never overwritten: NaviDock stops with a message instead.
- Import is the same `PUT` with a file you choose; export downloads the document the editor already has.

## Signing in
Login is optional and off at first ([Login](../user/login.md), [ADR 0012](../adr/0012-auth-architecture.md)).

```mermaid
sequenceDiagram
    participant B as Browser
    participant S as NaviDock
    participant D as Data directory
    B->>S: POST /api/auth/login (user name, password)
    S->>S: failed-attempt limits for this address and user
    S->>D: read the user's Argon2id hash (auth.json)
    alt wrong password
        S-->>B: 401
    else right password
        S->>D: store the hash of a new random token (sessions.json)
        S-->>B: 204 and the session cookie (HttpOnly, SameSite=Lax)
    end
    B->>S: later requests carry the cookie
    S->>D: look the token's hash up
```

- A session ends after 7 days without use and after 30 days in any case.
- `sessions.json` holds only hashes of the tokens, so the file alone does not sign anyone in.
- An unknown user costs the same time as a wrong password, so the answer does not reveal which names exist.

## Single sign-on
With an OpenID Connect provider configured, a user who has linked their account can sign in through it ([Single sign-on](../user/login.md#single-sign-on-oidc), [ADR 0020](../adr/0020-oidc-login.md)). NaviDock uses the authorization code flow with PKCE, a `state` value and a `nonce`, and asks only for the `openid` scope.

```mermaid
sequenceDiagram
    participant B as Browser
    participant S as NaviDock
    participant P as OIDC provider
    B->>S: GET /api/auth/oidc/login
    S->>S: remember state, nonce and PKCE verifier (memory, 10 minutes)
    S-->>B: redirect to the provider, short-lived flow cookie
    B->>P: sign in at the provider
    P-->>B: redirect to /api/auth/oidc/callback with a code
    B->>S: GET /api/auth/oidc/callback (code, state)
    S->>S: state matches the cookie and is used once
    S->>P: exchange the code (client secret, PKCE verifier)
    P-->>S: ID token
    S->>S: verify signature, issuer, audience, expiry and nonce
    alt the provider account is linked to a user
        S-->>B: session cookie, redirect to the dashboard
    else not linked
        S-->>B: redirect to the sign-in page with a message
    end
```

NaviDock keeps only the provider's issuer and subject for each linked user in `auth.json`. It stores no provider tokens and makes no later calls to the provider for that session.

## Installing a plugin
A plugin is a JSON package attached to a GitHub release. It is data that NaviDock checks, never code that runs ([Plugins](../user/plugins.md), [ADR 0021](../adr/0021-external-plugins-architecture.md), [ADR 0022](../adr/0022-declarative-plugin-runtime.md)).

```mermaid
sequenceDiagram
    participant A as Signed-in user
    participant S as NaviDock
    participant G as GitHub
    A->>S: Review (repository address)
    S->>G: list the releases
    S->>G: download navidock-plugin.json of the newest compatible stable release
    S->>S: check the package (format, limits, hosts, templates)
    S-->>A: preview: hosts, what each card sends, SHA-256
    A->>S: Install (version and SHA-256 of the preview)
    S->>G: download the same release again
    S->>S: SHA-256 equals the previewed one, check again
    S->>S: store the package and record it in plugins/state.json
    S-->>A: the new card types are available, no restart
```

- If the release changed between the preview and the install, the SHA-256 differs and nothing is installed.
- An update follows the same steps and keeps the previous version for a rollback, which needs no download.
- At start-up every installed package is hashed and checked again; one that fails is left out and its cards say so.
- When a plugin card is drawn, NaviDock builds one `GET` request from the package's templates, sends it only to the hosts the package declared, and maps the JSON answer onto one of its own card views.

## Releases
A release is a tag on `main`; everything after the tag is automatic ([Contributing](https://github.com/juanfranem/navidock/blob/main/CONTRIBUTING.md#releasing), [ADR 0052](../adr/0052-release-automation.md)).

```mermaid
flowchart LR
    tag["Tag vX.Y.Z<br/>pushed to main"] --> ci["CI again<br/>tests, lint, e2e, image build"]
    tag --> prepare["Prepare<br/>check the tag, release notes, image tags"]
    ci --> binaries["Six binaries<br/>and SHA256SUMS"]
    prepare --> binaries
    ci --> image["Docker image<br/>amd64, arm64, arm/v7 on GHCR"]
    prepare --> image
    binaries --> publish["GitHub Release"]
    image --> publish
    publish --> docs["Documentation site<br/>only when the release is the latest"]
```

The documentation site is published from the release's tag, so it always describes the version people download ([ADR 0055](../adr/0055-documentation-site.md)).
