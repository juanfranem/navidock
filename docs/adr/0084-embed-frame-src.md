# 0084 — Embedded pages: `frame-src` from the saved embed cards

Status: accepted (design for [M20d](../specs/m20d-iframe.md)). Extends [ADR 0008](0008-remote-icons-and-csp.md) and [ADR 0011](0011-custom-css-and-theme-import.md). Security answer relied on: issue #179, option A.

## Context
The Content-Security-Policy has no `frame-src`, so frames fall back to `default-src 'self'` and no other site can be framed. The embedded-page card needs to frame user-chosen sites without letting any page be framed.

## Decision
- The policy gets `frame-src <origins>`: exactly the distinct, lower-cased `scheme://host[:port]` of the `embed` cards in the stored config, or `frame-src 'none'` when there are none. Validation guarantees the origin has only letters, digits, `.`, `-`, `:` and brackets, so it cannot inject a directive.
- It is computed per response from the stored config (origins are cached when the config is saved). `script-src`, `img-src` and the rest are unchanged, as are `X-Frame-Options: DENY` and `frame-ancestors 'none'` (they protect NaviDock being framed, not what it frames). IPv6 hosts are refused: a CSP host-source cannot express a bracketed address, so the frame would silently never load.
- The origins depend on the visitor: write access sees all, a reader (guest) sees those of cards with `public: true`, a visitor refused read access sees none. The static page is served before login, so without this a private address would leak to anyone through the header.
- The iframe always has `sandbox="allow-scripts allow-same-origin allow-forms allow-popups"`, `referrerpolicy="no-referrer"` and no `allow` attribute (so camera, microphone and the like stay off).

## Consequences
- The header changes when the config does; the cost is a few string joins.
- Only the HTML document carries the visitor-specific `frame-src`; it is sent with `Cache-Control: private, no-cache` and `Vary: Cookie` (plus the proxy auth header when one is configured). Every other response (assets, API) gets `frame-src 'none'`, so a shared cache or CDN holding `/_app/immutable/*.js` never keeps an editor's private origins.
