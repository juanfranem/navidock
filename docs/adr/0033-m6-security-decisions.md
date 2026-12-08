# 0033 — M6 security decisions (Home Assistant & Frigate)

Asked in [#60](https://github.com/juanfranem/navidock/issues/60) (questions M6-Q1…Q8).

Status: **accepted** — the maintainer answered [#60](https://github.com/juanfranem/navidock/issues/60): `M6: A B A B A A B A`.

**Decisions:** Q1 = A (token stored like every secret, help recommends a dedicated non-admin HA user); Q2 = B (fixed action allow-list on the card's saved entities; locks, alarms, covers, climate, valves and `homeassistant.*` refused); Q3 = A (actions for signed-in users, or anyone while login is off; never guests); Q4 = B (port 5000 or an optional bearer token as a connection secret); Q5 = A (same-origin image route per saved card, no CSP change); Q6 = A (JPEG/PNG/WebP by magic bytes, ≤ 2 MiB, ≤ 2 fetches at once, short shared cache); Q7 = B (cameras and Frigate events need a signed-in user; HA states like any card); Q8 = A (live view = snapshot refreshed every 2 s while the dialog is open).

## Context
- **Home Assistant** long-lived access tokens are valid for 10 years and are **not scoped**: a token can do anything its HA user can, and HA has no per-entity permissions, so even a non-admin HA user's token can switch every light, open every lock or disarm an alarm through `POST /api/services/<domain>/<service>` ([REST API](https://contributors.home-assistant.io/core/internals/rest-api/), [auth API](https://developers.home-assistant.io/docs/auth_api/)). M6a only reads states; M6b would call services.
- **Frigate** exposes its API on port **8971** (authenticated: JWT from `POST /api/login`, sent as a cookie or `Authorization: Bearer`, default lifetime 24 h via `auth.session_length`, roles admin/viewer) and on port **5000** (unauthenticated, treated as admin, "should be limited") ([authentication](https://docs.frigate.video/configuration/authentication/), [API](https://docs.frigate.video/integrations/api/), OpenAPI `docs/static/frigate-api.yaml` in the Frigate repo). Images: `GET /api/{camera}/latest.{jpg|png|webp}?height=&quality=`, `GET /api/events/{id}/snapshot.jpg`, `GET /api/events/{id}/thumbnail.{ext}`; live: `GET /api/{camera}` (MJPEG, admin role) and go2rtc WebRTC/MSE streams.
- Today **no image from an integration reaches the browser** (ADR 0017, 0019 Q5 = A) and the CSP is `img-src 'self' data:` (plus `http: https:` only while "load icons from other sites" is on, ADR 0008/0011).
- Login is optional and off by default; with login off, anyone who reaches the port can edit everything. When login is on, guests may view the dashboard if the owner allows it (ADR 0013 Q1 = C). Access classes are *public* / *read* (guests if allowed) / *write* (signed-in users; everyone while login is off) (ADR 0012).
- Already decided and not reopened: secrets in `secrets.json` (0600), write-only, bound to (integration, origin), plain http with a warning, per-connection TLS skip (ADR 0019, 0023); outbound rules (ADR 0018).

## Questions

### Q1 — Home Assistant token storage (M6a confirmation)
ADR 0019 Q1 = A already covers "Home Assistant long-lived tokens". Confirm it applies as is, given an HA token is far more powerful than a weather key.
- **A. Same as every secret** (`secrets.json`, 0600, write-only, bound to the HA origin). The connection's help text recommends creating a dedicated HA user for NaviDock (non-admin) and says the token can do whatever that user can.
- **B. A, plus encryption at rest for all secrets** with `NAVIDOCK_SECRET_KEY` (ADR 0019 Q1 option B). A stolen data-dir backup is useless without the key; every install must set and keep the key; it is a store-wide change, not HA-specific.
- **C. HA token from env/Docker secret only** (`NAVIDOCK_HA_TOKEN_FILE`). Never written by NaviDock; cannot be set from the panel; one HA instance per env var.
- **Recommendation: A.** (M6a is built on A; B would be a later store-wide change, C would replace the secret field in the HA connection form.)

### Q2 — May the dashboard change things in Home Assistant? (M6b)
- **A. No.** HA cards are read-only; users open HA to switch things.
- **B. Yes, a fixed allow-list on the card's own entities only.** The server accepts `POST /api/cards/{cardId}/action` with `{entity, action}` and calls HA only if `entity` is one of the entities saved on that card and the action is allowed for its domain: `toggle`/`turn_on`/`turn_off` for `switch`, `light`, `input_boolean`, `fan`; `turn_on` for `scene` and `script`; `press` for `button`/`input_button`. No service data (no brightness, no arbitrary fields). **Locks, alarm panels, covers/garage doors, climate, valves, `homeassistant.*` and everything else are refused.** The browser never names an HA service.
- **C. B, plus an opt-in per card for "sensitive" domains** (`lock`, `cover` incl. garage doors, `alarm_control_panel`, `valve`) that the UI confirms with a second click; alarm codes are never stored or sent.
- **Recommendation: B** (C can be added later if asked for).

### Q3 — Who may trigger an action? (M6b, only if Q2 ≠ A)
- **A. Write class**: signed-in users when login is on; anyone who can reach NaviDock while login is off (the same people who can already edit the dashboard). Guests never.
- **B. Read class**: also guests when "Guests can view the dashboard" is on. Handy for a wall tablet without login, but anyone who can see the dashboard can switch lights.
- **C. A, and actions are disabled entirely while login is off.** No unauthenticated remote control on the LAN; but users who rely on reverse-proxy auth with NaviDock's login off (ADR 0013 Q5) lose toggles.
- In all options: CSRF protection as every other write, the card's cache entry is refreshed after a successful call, at most 1 action per second per card (429 otherwise), and actions are logged with the user name (never the token).
- **Recommendation: A.**

### Q4 — How does NaviDock authenticate to Frigate? (M6c)
- **A. Unauthenticated port 5000 only.** No secret; the connection form warns that port 5000 has full admin access and should only be reachable on a trusted network.
- **B. A, or an optional bearer token** (connection secret `Authorization: Bearer …`, host-injected and origin-bound like every secret) for port 8971 or a reverse proxy that checks a token. A Frigate login JWT expires after `auth.session_length` (default 24 h), so users must raise it or use a proxy token; the card shows `upstream_unauthorized` when it expires. Needs a small contract addition: a connection secret may be *optional*.
- **C. NaviDock stores a Frigate username + password and the host logs in** (`POST /api/login`), keeps the JWT in memory and renews it. Works with stock port 8971 and a viewer-role user; but stores a password (a second secret kind), and the login exchange is a new host-side mechanism outside ADR 0023's "inject one header".
- **Recommendation: B** (C later if users ask; recommend a viewer-role user's token).

### Q5 — How do camera images reach the browser? (M6d)
- **A. Proxied by NaviDock.** A new route `GET /api/cards/{cardId}/image?ref=<camera or event id>` fetches the image with the card's connection (secret injected, outbound rules), only for cameras/events that belong to that saved card, and serves it same-origin. No CSP change (`img-src 'self'`), Frigate never needs to be reachable from the browser, its URL and token stay on the server.
- **B. Browser loads straight from Frigate** (`<img src="http://frigate:5000/api/cam/latest.jpg">`). No load on NaviDock; but the CSP must allow each Frigate origin in `img-src`, it only works where the browser can reach Frigate (not when NaviDock is opened from outside), it needs the unauthenticated port or a Frigate cookie in the browser, and every viewer learns Frigate's address.
- **C. Embed Frigate's own UI in an iframe.** Richest; needs `frame-src` for the Frigate origin, Frigate login in the browser, and the same reachability problem as B.
- **Recommendation: A.**

### Q6 — Limits on proxied images (M6d, only if Q5 = A)
- **A. Strict:** only JPEG, PNG and WebP, checked by the first bytes (not by Frigate's `Content-Type`), served with that exact type, `X-Content-Type-Options: nosniff`, `Content-Disposition: inline`, `Cache-Control: no-store` and `Content-Security-Policy: default-src 'none'`; ≤ 2 MiB per image (snapshots requested downscaled with `height=` ≤ 720); ≤ 2 image fetches at once server-wide, same image cached in memory ≤ 5 s, so many viewers do not multiply upstream requests. SVG/HTML/anything else → `415`-style error, never passed through.
- **B. Pass-through:** whatever `image/*` type Frigate sends, ≤ 5 MiB, no cache. Simpler; trusts the upstream's content type (an `image/svg+xml` would be same-origin script-capable content if ever opened directly).
- **C. A, plus re-encoding** every image server-side (decode + encode JPEG with the standard library). Strongest sanitising; costs CPU and RAM on a Raspberry Pi (a 1080p decode is ~8 MB) and loses WebP (no stdlib encoder).
- **Recommendation: A.**

### Q7 — Can guests see Home Assistant states and cameras? (M6c, M6d; M6a under the current rule)
- **A. Same as every card:** if guests may view the dashboard, they see whatever the owner put on it, including HA states (e.g. "Front door: open", "Ana: away"), Frigate events and camera images.
- **B. Cameras and Frigate events need a signed-in user; HA states follow A.** The image route is *write* class (like secret routes, ADR 0018), and `/api/values` leaves out cards of integrations marked private (Frigate) for guests, which then show "Sign in to see this card". Simple to explain: "cameras are never shown to guests".
- **C. Per-card "signed-in users only" setting** for any card (schema bump), default off except Frigate cards, default on. Most flexible; one more setting on every card.
- **Recommendation: B.**

### Q8 — Live camera view (M6e)
- **A. "Live" = the snapshot refreshed every 2 s while a camera dialog is open,** through the Q5 proxy and Q6 limits (≤ 1 viewer refresh per 2 s per camera served from the 5 s cache). No video stream, no new transport, works through any reverse proxy.
- **B. MJPEG proxied through NaviDock** (`GET /api/{camera}`, admin role in Frigate). Smooth video, but long-lived connections and continuous bandwidth through NaviDock on a Pi, needs per-user and global stream caps, and needs an admin-level Frigate credential.
- **C. Browser connects straight to go2rtc** (WebRTC/MSE): best quality, but `connect-src`/`media-src` CSP holes per Frigate origin, Frigate/go2rtc reachable from every viewer's browser, and auth in the browser.
- **Recommendation: A** (B as a later opt-in if wanted).

## Which sub-milestones wait for which answers
- **M6a — HA entities (read-only):** none (built on ADR 0019; Q1 = A confirms it, Q7 = A/B leave it as is).
- **M6b — HA toggles & actions:** Q2, Q3.
- **M6c — Frigate connection & events:** Q4, Q7.
- **M6d — Camera snapshots:** Q5, Q6, Q7.
- **M6e — Live view:** Q8.

## Decisions
Answered in [#60](https://github.com/juanfranem/navidock/issues/60); see the status line at the top: Q1 = A, Q2 = B, Q3 = A, Q4 = B, Q5 = A, Q6 = A, Q7 = B, Q8 = A.
