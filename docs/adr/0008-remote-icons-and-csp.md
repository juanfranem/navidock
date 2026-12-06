# 0008 — Remote icon images and Content-Security-Policy

## Context
Since M1b a link card's icon can be an image URL. Browsers load those images for every viewer with no click, so an imported or shared config can make the dashboard contact a tracking server or ping a LAN device (`http://192.168.1.1/...`) on every page load. The server sends no Content-Security-Policy yet (planned for M2 with remote CSS). Raised by the M1b security review; decided by the maintainer in #13.

## Options
- **A.** Keep direct loading and add a CSP.
- **B.** Server-side icon cache (the server fetches each icon once) and a strict `img-src 'self' data:` CSP.
- **C.** A, plus a setting "Load icons from other sites" (default on); when off, only letter/emoji/text icons are shown and no remote image is requested.

## Decision
**C** (maintainer, #13).
- New milestone **M1e**: a document-level setting (schema change, backward compatible: a missing setting means "on") with a toggle in edit mode; when off, image icons render as the label's first letter without creating an `<img>`.
- The CSP moves forward from M2 into M1e: `default-src 'self'; script-src 'self' <hashes of the SvelteKit inline bootstrap>; style-src 'self' 'unsafe-inline'; img-src 'self' data: http: https:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'`. M2 tightens it further when remote CSS lands.
- A server-side icon cache (option B) stays possible later; it would make outbound requests to user URLs and follow ADR 0007's rules.

## Consequences
- By default nothing changes for users; privacy-minded users can switch remote icons off.
- The CSP needs the inline-script hash to be computed at build time (or SvelteKit's `kit.csp`), tested in e2e so a missing hash breaks CI rather than the app.
