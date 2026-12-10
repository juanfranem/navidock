# Traefik fixtures

Handcrafted from the Traefik API reference
(https://doc.traefik.io/traefik/reference/install-configuration/api-dashboard/)
and the answer shapes of `pkg/api` (overview, router and service info types).
Fictional names; hosts are RFC 5737 addresses or `example.com`.

- `overview.json`: GET /api/overview with http, tcp and udp sections (udp has no
  middlewares), plus `features` and `providers`, which are never read.
- `overview-http-only.json`: only the http routers and services.
- `http-routers.json`: GET /api/http/routers: enabled, disabled (the error of
  `alpha@file` is over 200 characters), warning. The rules look secret on
  purpose: they must never reach a value.
- `http-services.json`: GET /api/http/services: healthy, partly DOWN, all DOWN,
  and one without `serverStatus`. Server URLs must never reach a value.
- `tcp-routers.json`: one enabled, one disabled router.
- `udp-services.json`: one service with status `warning`.
- `login-page.html`: what a forwardAuth login page answers.
