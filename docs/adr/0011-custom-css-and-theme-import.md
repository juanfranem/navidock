# 0011 — Custom CSS and theme import from a URL (maintainer answers)

## Context
The M2 design left two security questions to the maintainer: how custom CSS reaches the page (M2c, issue #20) and what "themes from a URL" means (M2d, issue #21). Options are in the M2c and M2d specs.

## Decisions
- **#20 — Custom CSS: A + S2.1 yes + S2.2(a).**
  - The CSS is stored in the config as `settings.customCss` (at most 64 KiB) and served by NaviDock itself at `GET /api/custom.css` (`text/css`, `nosniff`, ETag), linked from the page with `<link rel="stylesheet">`. No inline `<style>`, no constructable stylesheets, `style-src-elem 'self'` unchanged, so remote `@import` and remote fonts stay blocked.
  - A safe mode (`?safe` in the page URL) skips the custom CSS, so broken CSS cannot lock anyone out of edit mode.
  - S2.1: the CSP is chosen per request: when `blockRemoteIcons` is on, `img-src` is `'self' data:` (no `http:`/`https:`), so neither icons nor custom CSS can load remote images. The inline-script hashes stay computed once.
  - S2.2(a): no content checks beyond the size limit; the CSP is the enforcement.
- **#21 — Themes from a URL: B only.**
  - On an explicit "Import from URL" action in the theme dialog, the server fetches a theme JSON once, with the ADR 0007 outbound rules (http/https only, timeout, link-local and metadata addresses blocked after DNS resolution), a 64 KiB body limit and redirects re-checked by the same rules. It validates the result with the strict M2a theme rules and returns it; the editor shows it as a draft preview, applied only on Save. Nothing remote is loaded while viewing the dashboard; the CSP does not change.
  - Added during the M2d security review (#25), confirmed by the maintainer in #26 (option a): the whole fetch, redirects and body included, has one deadline; once an import has connected to a public address, later connections to loopback, private, CGNAT or unspecified addresses (also through NAT64) are refused, so a site on the internet cannot redirect the fetch into the home network. Pasting a local address directly still works; so does a public-looking name whose DNS points at a local address over plain http (option a+, which would restrict local addresses to IP literals and obviously local names, was offered and not chosen). The different error codes reveal whether an address answers, which `/api/status` already does; accepted.
  - Option A (theme file export/import) was not chosen, so it is not built.
  - The sub-question "may imported themes carry custom CSS" was not answered: imported themes are colours and mode only (the stricter reading). Adding CSS to imports needs a new decision.

## Consequences
- M2c and M2d are unblocked. M2c bumps the schema to v6; M2d adds no schema change.
- M2d is a new outbound request path from the server (SSRF surface); it reuses the M1d dialer and destination checks rather than adding a second set of rules.
