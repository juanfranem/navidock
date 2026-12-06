# M2c — Custom CSS 🔒

> **Status: blocked on a maintainer decision (S2 below).** Do not implement until the `needs-maintainer` issue is answered; then fill in the acceptance criteria and record the answer in an ADR.

## Goal
Advanced users can paste their own CSS in the control panel to restyle the dashboard beyond the colour tokens of M2a.

## Scope
- In (any option): a CSS text stored in the config (size-limited), an editor field in edit mode, a way to recover from CSS that breaks the UI.
- Out: remote stylesheets and theme files (M2d 🔒), a CSS sanitiser/parser.

## Open — needs maintainer

### S2. How custom CSS reaches the page, and what the CSP allows
Facts: the CSP is `style-src 'self' 'unsafe-inline'; style-src-elem 'self'; img-src 'self' data: http: https:; font-src 'self'` (M1e). CSS cannot run JavaScript in current browsers, but it can deface the UI (hide or overlay buttons, fake a login form look), and load images from any `http(s)` URL through `url()` (allowed by `img-src`), which can also leak which elements exist via attribute selectors. Until M3 every LAN user who can open the UI can already change links; custom CSS has the same trust level as the rest of the config.

- **A. Same-origin stylesheet served by NaviDock (recommended).** CSS stored as `settings.customCss` (max 64 KiB), served at `GET /api/custom.css` with `Content-Type: text/css`, `nosniff`, ETag; the SPA adds `<link rel="stylesheet" href="/api/custom.css?v=<etag>">`. **No CSP change**: `'self'` covers it, `@import` of remote sheets stays blocked by `style-src-elem 'self'`, remote fonts by `font-src 'self'`. Add a safe mode (`?safe` in the URL skips custom CSS) so a broken stylesheet cannot lock the user out of edit mode.
  - Pros: no new CSP exceptions, cacheable, simple.
  - Cons: remote images in CSS are still allowed (same as icons today).
- **B. Inline injection** via a `<style nonce>` (per-request nonce templated into `index.html`) or constructable stylesheets (`document.adoptedStyleSheets`, which browsers do not check against the CSP).
  - Pros: no extra request.
  - Cons: nonce needs per-request HTML rewriting of the embedded SPA; constructable sheets silently sidestep the CSP, so the CSP no longer describes what styles run. No real advantage over A.
- **C. No free-form CSS.** Only the M2a tokens (possibly more token types: radius, font size).
  - Pros: zero new risk.
  - Cons: drops a roadmap feature many dashboard users expect.

Sub-question **S2.1 — tighten `img-src` per request?** With A, the CSP could be built per request from the config: when `blockRemoteIcons` is on, send `img-src 'self' data:` so neither icons nor custom CSS can load remote images. Recommendation: **yes, include it in M2c** (small: the policy string is chosen per request from the current settings; the inline-script hashes stay computed once). It has no use before custom CSS exists, because M2a/M2b tokens and enums cannot reference URLs, so it stays out of M2a/M2b.

Sub-question **S2.2 — content checks.** Options: (a) none beyond size, rely on the CSP; (b) reject `@import` and `url(` with an absolute URL server-side; (c) a real CSS parser (new dependency). Recommendation: **(a)**; the CSP already blocks remote `@import` and fonts, and S2.1 covers images. Text-based checks are easy to bypass and give a false sense of safety.

**Recommendation: A + S2.1 + S2.2(a).**

## Acceptance criteria
To be written after the decision. Expected shape for option A: schema bump with `settings.customCss`; size limit error; `/api/custom.css` headers and ETag; `<link>` added/removed live in edit preview; `?safe` skips it; CSP unchanged (or per-request `img-src` for S2.1) with Go tests per setting; e2e with no CSP violation.

## Design notes
Stable styling hooks for users: `data-type`, `data-variant` on cards and `data-layout` on sections (M2b), and the CSS variables of M2a. Svelte's scoped classes carry a hash and higher specificity; documented, not a contract.

## Security considerations
See S2. Whatever is chosen, custom CSS never becomes JavaScript, and the CSP stays the single place that says what the page may load.
