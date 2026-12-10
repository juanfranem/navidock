# HTTP API

NaviDock's web interface talks to the server through a JSON API under `/api/`. Only the health check is a public contract; the rest is the interface's own API, listed here for contributors and for people debugging a reverse proxy.

## Health check
`GET /api/health` needs no sign-in and answers `200` with the server's status and version:

```json
{ "status": "ok", "version": "1.0.0" }
```

Use it for monitors such as Uptime Kuma. Its `status` and `version` fields are covered by the version promise ([ADR 0051](../adr/0051-versioning.md)), like the command-line flags and the `config.json` format. The Docker image checks itself with `navidock -healthcheck` instead ([Healthcheck](../user/install.md#healthcheck)).

## Everything else is private
The other routes can change in any release, together with the interface that calls them. Do not build tools on them without pinning a NaviDock version.

Who may call a route depends on [login](../user/login.md):

| Class | Login off | Login on |
|---|---|---|
| Public | anyone | anyone |
| Read | anyone | signed-in users, and guests when the guest view is on |
| Write | anyone | signed-in users only |
| Plugins | users named by your reverse proxy only | signed-in users only |

Guests get a reduced answer from the read routes: no connection settings, no data of private cards, no controls.

Two kinds of write route are stricter than their class while login is off: the routes that manage users and single sign-on links answer `409` `login_disabled`, and a control that needs a named person (starting or stopping an Unraid container or virtual machine) answers `403` `login_required`. Integrations with an **Allow actions** switch (per connection, off by default) answer `403` `actions_disabled` while it is off, after the login checks and before anything is sent to the service.

| Route | Class | Does |
|---|---|---|
| `GET /api/health` | public | status and version |
| `GET /api/auth/session` | public | whether login is on, who is signed in, whether single sign-on is offered |
| `POST /api/auth/login`, `POST /api/auth/logout` | public | start and end a session |
| `GET /api/auth/oidc/login`, `GET /api/auth/oidc/callback` | public | single sign-on redirects |
| `POST`, `DELETE /api/auth/oidc/link` | write | link or unlink your own single sign-on account |
| `GET`, `PUT /api/auth/settings` | write | login on or off, guest view, first user |
| `/api/auth/users…` | write | list, add and delete users, reset passwords, remove links |
| `GET /api/config` | read | the dashboard document; the response header `X-NaviDock-Redacted: 1` marks the guest copy, and `X-NaviDock-Background: <16 hex>` is the version of the uploaded background picture, present only when there is one |
| `PUT /api/config` | write | save the dashboard document (needs `If-Match`) |
| `GET /api/custom.css` | read | the saved custom CSS |
| `GET`, `HEAD /api/background` | read | the uploaded background picture (404 when there is none) |
| `PUT`, `DELETE /api/background` | write | upload (raw body, PNG, JPEG or WebP, up to 5 MB and 8K; the file's own bytes decide the type) or remove the picture |
| `GET /api/integrations` | read | the catalogue of card types |
| `GET /api/status?cards=…` | read | online state of link cards |
| `GET /api/values?cards=…` | read | values of integration cards |
| `POST /api/theme/import` | write | fetch and check a theme file; stores nothing |
| `POST /api/cards/{id}/action` | write | a control of a card (switch, start, stop) |
| `GET /api/cards/{id}/image` | write | a camera or event image |
| `/api/connections/{id}/secret`, `/api/connections/{id}/test` | write | save or delete a key (never returned), test a connection |
| `/api/plugins…` | plugins | list, preview, install, update, roll back and remove plugins |

Every request passes the same checks first: the security headers are set, the `Host` must be an allowed name ([Host names](../user/login.md#host-names)), and a request to `/api/` that changes something (anything but `GET`, `HEAD` and `OPTIONS`) is refused when another website caused it. Errors are JSON: `{"error": "<code>"}`, with a `details` list for a document that failed validation.

The flows behind these routes are drawn in [How it works](how-it-works.md); the reasoning is in [ADR 0005](../adr/0005-config-rest-api.md) (config), [ADR 0012](../adr/0012-auth-architecture.md) (login) and [ADR 0016](../adr/0016-integration-polling-and-cache.md) (values).
