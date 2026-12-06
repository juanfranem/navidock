# M2d — Themes from a URL 🔒

> **Status: blocked on a maintainer decision (S3 below).** Do not implement until the `needs-maintainer` issue is answered; then fill in the acceptance criteria and record the answer in an ADR.

## Goal
Users can share themes and apply a theme published by someone else by giving its URL.

## Scope
- In (any option): a theme file format = the M2a `theme` object (`{"navidockTheme":1, "mode"?, "light"?, "dark"?}`), export of the current theme to a file, import from a file.
- Out: a theme gallery/marketplace, automatic theme updates.

## Open — needs maintainer

### S3. What "loading a theme from a URL" means
Facts: M2a themes are plain data (hex colours only, validated server-side), so importing a theme *file* cannot inject CSS. A remote *stylesheet* can do everything custom CSS can (see M2c S2), but controlled by a third party and changeable at any time. The browser cannot fetch other origins today (`connect-src 'self'`).

- **A. Files only, no URL.** Export/import theme JSON (download/upload or paste).
  - Pros: no outbound requests, no CSP change.
  - Cons: "from a URL" means "download it yourself first".
- **B. One-time server-side import from a URL (recommended).** On an explicit "Import from URL" action the server fetches the theme JSON once, with the M1d outbound rules (ADR 0007: http/https only, timeout, link-local/metadata blocked after DNS resolution) plus a 64 KiB body limit and no redirects to other schemes; it validates it with the same strict theme rules and returns it to the editor, which puts it in the draft. Nothing remote is loaded when viewing the dashboard.
  - Pros: no CSP change, third parties cannot change the dashboard later or see visitors, works with any host (no CORS needed).
  - Cons: a new outbound request path from the server (SSRF surface, mitigated by ADR 0007 rules); updates to the remote theme need a re-import.
- **C. Live remote stylesheet.** Store a CSS URL; the page links it on every load; the CSP adds that origin to `style-src-elem` (and probably `font-src`) per request.
  - Pros: themes update themselves, any CSS works.
  - Cons: a third party controls the look of the dashboard at any time (defacement, phishing-style overlays), learns the IP of every viewer on each load, dashboard breaks when the host is down, and the CSP must be built per request from config.
- **D. Browser fetches the theme JSON** (`connect-src` widened to that origin or `https:`).
  - Cons: needs CORS on the remote host and widens `connect-src` for all scripts; no advantage over B.

If M2c is approved, a sub-question is whether theme files may also carry custom CSS (`"css"` field). Recommendation: allow it only for **file import (A/B)**, shown to the user before applying, never for live URLs.

**Recommendation: A + B** (B reusing the M1d dialer and destination rules).

## Acceptance criteria
To be written after the decision. Expected shape for A + B: theme file round-trip (export → import gives the same theme); strict validation and size limit on import; `POST /api/theme/fetch` with `httptest` servers covering timeout, size limit, redirects, blocked destinations, invalid JSON; the editor shows the imported theme as a draft preview before Save.

## Security considerations
See S3. Outbound requests (option B) follow ADR 0007; no remote content is loaded when viewing the dashboard unless option C is chosen.
