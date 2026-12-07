# 0019 — M4 security decisions (integrations)

Status: accepted. The maintainer answered in [#35](https://github.com/juanfranem/navidock/issues/35) on 2026-12-07 with `1A 2A 3B 4A(a) 5A 6A`, the recommended options (see Decisions).

## Context
- Integrations need credentials: AEMET OpenData requires an API key on every request (header `api_key` or query parameter), and since October 2026 new keys expire after 3 months ([AEMET OpenData notices](https://opendata.aemet.es/centrodedescargas/feeds.rss), [API docs](https://opendata.aemet.es/dist/index.html)). M5–M7 add Jellyfin/\*arr API keys, Home Assistant long-lived tokens and Unraid keys, which grant much more power than a weather key.
- Integrations fetch user-given URLs (RSS/Atom feeds now, LAN services in M5–M7) and, unlike link status checks (ADR 0007), they **read and display the response**, so a fetch to an internal address can reveal content that parses as a feed.
- Login is optional and off by default (ADR 0012/0013); with login off, anyone who reaches the port can edit the config. Guests may be allowed to view (ADR 0013 Q1 = C).
- Prior art: Home Assistant stores integration credentials in plain JSON under `.storage/` ([config entries](https://developers.home-assistant.io/docs/config_entries_index/)); Homarr encrypts them in its database with a required `SECRET_ENCRYPTION_KEY` env var, and losing the key means re-entering every secret ([env vars](https://homarr.dev/docs/advanced/environment-variables/)); Glance reads secrets only from env vars or Docker secrets (`${VAR}`, `${secret:name}`) referenced in its YAML ([config](https://github.com/glanceapp/glance/blob/main/docs/configuration.md)).

Already fixed elsewhere and not reopened: secrets never live in `config.json` or its export (ADR 0003, 0005); outbound rules live in `internal/outbound` (ADR 0007/0011); secret routes are *write* class for every method (ADR 0018).

## Q1 — Where are integration secrets stored?
- **A. `secrets.json` in the data dir, mode `0600`, plain JSON**, written with the shared atomic writer, never exported, never logged. Same protection as `auth.json`/`sessions.json`. Anyone who can read the data dir (or a backup of it) reads the keys. Zero setup.
- **B. A, encrypted at rest with AES-256-GCM (standard library), key from `NAVIDOCK_SECRET_KEY` / `NAVIDOCK_SECRET_KEY_FILE`** (Homarr model). A leaked data-dir backup alone is useless; but every install must set and keep the key (losing it = re-enter all secrets), and without it secrets cannot be saved. A key file stored in the same data dir would give no real protection, so it is not offered.
- **C. Env vars / Docker secrets only** (`NAVIDOCK_SECRET_<NAME>` or `…_FILE`); the panel only picks a secret by name. NaviDock never writes a secret, but keys cannot be set or rotated from the web panel (against "everything configurable from the panel") and need a container restart — painful with AEMET keys expiring every 3 months.
- **Recommendation: A.**

## Q2 — Can a secret be read back through the API/UI?
- **A. Write-only.** `PUT` sets, `DELETE` clears, `GET` returns only `{"set":true,"updatedAt":"…"}`; the form shows "Saved · Replace · Remove". Secrets never appear in `/api/config`, `/api/values`, error messages or logs (errors carry codes only).
- **B. Revealable to signed-in users** ("show" button). Convenient for copying a key, but a stolen session or any future XSS exposes every key.
- **C. A, and secrets can only be set while login is on.** Forces login before credentials are stored; but people using reverse-proxy auth with login off (ADR 0013 Q5) could not use AEMET at all.
- **Recommendation: A.**

## Q3 — Which addresses may integrations reach at user-given URLs (feeds now; LAN services in M5–M7)?
- **A. Link-status rules (ADR 0007):** LAN, loopback and CGNAT allowed; link-local and cloud-metadata addresses (also via NAT64) refused after DNS resolution; up to 3 redirects, each re-checked.
- **B. A + "no local after public" (#26) on every integration fetch:** once a fetch has connected to a public address, redirects to loopback/private/CGNAT addresses are refused, so a feed on the internet cannot bounce NaviDock into the home network. A feed typed with a LAN address (FreshRSS, a local RSS bridge) still works. Same rule the theme import already uses.
- **C. Public addresses only for feeds** (loopback, private, CGNAT refused). Strongest stance for news, but self-hosted feeds stop working and M5–M7 (which are LAN services by nature) would need a different rule anyway.
- In all options only URLs saved in the config are fetched by `/api/values`, and adding or editing a card needs *write* access. With login off, anyone on the network can already add a card pointing at a LAN URL and read what comes back if it parses as a feed (with B, only by typing that LAN address directly).
- **Recommendation: B.**

## Q4 — Is a secret bound to where it was entered for? (needed when M4d adds connections with a user URL; AEMET's host is fixed)
- **A. Bound to the origin.** A secret is stored with the scheme+host+port of its connection's URL at the time it was entered; if the URL's origin later changes (edited, or replaced by a config import), the secret is not sent and the card shows `missing_secret` until it is entered again. A shared or tampered config file cannot redirect a token to another server.
- **B. Not bound.** The secret follows the connection wherever its URL points. Simpler; changing a server's address keeps working without re-entering the key, but anyone who can edit or import the config can send the token elsewhere.
- Sub-question 4.1: may a secret be sent over plain `http` (common on a LAN)? **(a)** yes, with a warning in the form; **(b)** only to `https` URLs and to `http` loopback/private addresses; **(c)** `https` only.
- **Recommendation: A, with 4.1 (a).**

## Q5 — What remote content from feeds may the browser show?
- **A. Plain text only.** Titles and summaries reduced to text by the server (ADR 0017), item links `http`/`https` only, opened with `rel="noopener noreferrer"`. No images. Nothing remote is loaded by the browser.
- **B. A + thumbnails** (`media:thumbnail`, `enclosure` images) loaded by the browser directly, only while "load icons from other sites" is on (the CSP already allows `img-src http: https:` then, ADR 0011). Prettier, but each view tells image hosts the viewer's IP and that the feed was read.
- **C. Sanitised HTML of item content** (needs an HTML sanitiser dependency such as `bluemonday` and rendering with `{@html}`). Rich content, new XSS surface to maintain.
- **Recommendation: A** for M4 (B can be added later as an opt-in).

## Q6 — Skip TLS verification for integrations (self-signed homelab certificates)?
- **A. Per-connection opt-in** (M4d+, mostly for M5–M7 LAN services), same wording and warning as the link-status opt-in (ADR 0007); not offered for feeds or fixed upstreams like AEMET.
- **B. A, and also per news card** (self-hosted feeds with self-signed certificates).
- **C. Never** — users fix certificates or use plain http.
- **Recommendation: A.**

## Which sub-milestones wait for which answers
- **M4d — Connections & secrets:** Q1, Q2, Q4, Q6.
- **M4e — News (RSS/Atom):** Q3, Q5.
- **M4f — AEMET forecast:** Q1, Q2 (through M4d). AEMET's host is fixed, so Q3 does not apply.

## Decisions
Maintainer's answer in #35: `1A 2A 3B 4A(a) 5A 6A`.
- **Q1 = A**: secrets in `<data>/secrets.json`, mode 0600, plain JSON (like `auth.json`); never in `config.json` or its export.
- **Q2 = A**: write-only; the API and panel only say a secret is saved (Saved · Replace · Remove), never return it.
- **Q3 = B**: the link-status rules (LAN allowed; link-local and cloud metadata refused), plus "no local after public": a request that started at a public address may not be redirected into the LAN.
- **Q4 = A, 4.1(a)**: a secret is bound to the origin it was entered for; when the URL's host changes (edit or config import) it is not sent until re-entered. Plain http is allowed with a warning.
- **Q5 = A**: feed content is shown as plain text only, no images.
- **Q6 = A**: skipping TLS verification is a per-connection opt-in (LAN services); never for feeds or AEMET.
