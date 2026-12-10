# M20d — Widgets: embedded page (iframe)

## Goal
A board can show another web page (a Grafana panel, an Uptime Kuma status page, a camera page) inside a card, with the page sandboxed and the Content-Security-Policy opened only for the pages the admin saved.

## Scope
- In: a new host card type `embed` (`title`, `url`, `public`); config validation, schema bump v16 (migration is a no-op); `frame-src` of the Content-Security-Policy built from the saved embed cards; guest handling; forms; `en` + `es`; docs and gallery image; ADR 0084.
- Out (explicitly deferred): auto-refresh of the frame, a custom `sandbox` or `allow` list, `srcdoc`, pages the maintainer's `X-Frame-Options` of the target forbids (the browser shows its own refusal), proxying the page through NaviDock.

## Acceptance criteria
Security answer relied on: issue #179, option A.
- [x] AC1: schema version +1 (v16, no-op migration; `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows); `embed` validates: `url` required, at most 2048 bytes, `http` or `https` with a host, no user info, host of letters, digits, `.` and `-` only, so IPv6 addresses are refused (a CSP host-source cannot express them; no `;`, spaces or non-ASCII, so a URL can never add to the CSP); `title` at most 60 runes; `public` is a boolean; unknown fields are refused (shared cases `host-cases.json`, run by Go and Vitest).
- [x] AC2: every response carries `frame-src` with exactly the distinct origins (`scheme://host[:port]`, lower case) of the saved embed cards, or `frame-src 'none'` when there are none; the policy follows the saved config (no restart) and every other directive, `X-Frame-Options: DENY` and `frame-ancestors 'none'` are unchanged (Go).
- [x] AC3: the policy depends on who asks: signed-in users (write access) get the origins of all embed cards, guests get only those of cards with `public: true`, and a visitor who may not read gets `frame-src 'none'` (Go, with a fake gate).
- [x] AC4: the guest config keeps the options of an embed card with `public: true` and empties those of any other embed card (so a private card shows "Sign in to see this card" and its address never reaches a guest) (Go).
- [x] AC5: the card renders an `<iframe>` with `sandbox="allow-scripts allow-same-origin allow-forms allow-popups"`, `referrerpolicy="no-referrer"`, `loading="lazy"`, no `allow` attribute, and a title; the sandbox string and the scheme guard (only http/https is ever put in `src`) live in one module covered by Vitest; a Playwright test checks the attributes on the rendered frame, served from a local fixture page.
- [x] AC6: `embed` is in the "add card" picker; it can be added and edited in edit mode (address, title, "visible to guests" off by default), the form refuses a bad address with a translated message, and no `/api/values` request is made (Playwright).
- [x] AC7: every new string is in `en` and `es`; `docs/user/cards.md`, `dashboards.md` and `docs/images/cards/embed.png` cover the card, the option keys and the security notes (docs test reads the option keys from the code).

## Design notes
- Option names: `url` (the page), `title` (optional caption, also the iframe's accessible title), `public` (guests see it; default false). Size is the card's `w` and `h`.
- Origins are computed when the config is stored (`Store`), so a response costs one slice walk. `securityHeaders` asks for the policy per request, with the request, to apply AC3.
- The policy builder is the existing `contentSecurityPolicies`, extended with a `frame-src` argument; the page hash and image variants stay as they are. See [ADR 0084](../adr/0084-embed-frame-src.md).
- The page's policy is fixed when it loads, so saving a card for a new origin reloads the page once (`framesAdded` in `embed.ts`) instead of showing a blocked frame.
- The sandbox keeps `allow-same-origin` and `allow-forms` because most dashboards need them to log in; this is why the frame origin must be explicit and admin-only (option A of #179).

## Security considerations
Decided in #179 = A: `frame-src` lists only origins saved by an admin in embed cards, http/https only; fixed sandbox and `no-referrer`; private unless `public`. An embedded page runs its own scripts (sandboxed, but with same-origin of its own site) and can show misleading content: the docs say to embed only pages you trust. Nothing is fetched by the server and no secret is involved. Nothing open.

## Risks / open questions
- A site that sends `X-Frame-Options` or `frame-ancestors` against us will not display; the browser shows a blank or error frame. The docs say so.
- With sign-in off, anyone who can reach NaviDock is an admin, so the policy lists every origin (same as today's write access).
