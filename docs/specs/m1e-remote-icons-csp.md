# M1e — Remote icons setting & Content-Security-Policy

## Goal
Privacy-minded users can stop the dashboard from loading icon images from other sites, and every page is served with a Content-Security-Policy as a second line of defence against injected content ([ADR 0008](../adr/0008-remote-icons-and-csp.md), #13).

## Scope
- In: schema v3 with a document-level `settings.blockRemoteIcons` (default off = icons load, as today), a "Dashboard settings" dialog in edit mode, link icons honouring it, a CSP header on every response.
- Out (explicitly deferred): server-side icon cache (option B in ADR 0008), per-card overrides, remote CSS (M2 tightens the CSP).

## Acceptance criteria
- [ ] AC1: Schema v3 adds an optional top-level `settings` object with `blockRemoteIcons: bool`; a v2 (or v1) document is migrated on load and import and the old file is kept as `config.v<N>.bak`; unknown keys inside `settings` are rejected like elsewhere; empty settings are omitted from the canonical form.
- [ ] AC2: With `blockRemoteIcons: true`, a link card whose icon is an image URL renders the label's first letter and **no `<img>` element and no request** to the icon URL is made (Playwright counts requests); text/emoji icons are unaffected.
- [ ] AC3: Edit mode has a "Dashboard settings" button opening a dialog with a translated "Load icons from other sites" checkbox (checked = `blockRemoteIcons: false`); the change goes into the draft and is saved with Save, and the edit preview follows the draft.
- [ ] AC4: Every response carries `Content-Security-Policy: default-src 'self'; script-src 'self' 'sha256-…'; style-src 'self' 'unsafe-inline'; img-src 'self' data: http: https:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, where the `sha256-…` values are computed at startup from the inline `<script>` blocks of the embedded `index.html` (Go test with a fixture index.html).
- [ ] AC5: The whole e2e suite runs with the CSP enforced and records no `securitypolicyviolation` events (checked in a Playwright fixture that fails the test on any violation).

## Design notes
- Go: `config.Settings{BlockRemoteIcons bool}` on `Document` with `json:"settings,omitzero"`; migration 2 is a no-op like 1.
- CSP built once in `server.New` from `opts.Static` (`inlineScriptHashes(index.html)`); placeholder page (no build) gets the same policy without hashes.
- `style-src 'unsafe-inline'`: Svelte sets CSS custom properties through `style` attributes (`style:--span`), and `app.html` has `style="display: contents"`. Scripts stay strict.
- Web: `LinkFace` reads the active settings (draft while editing, else the saved document).

## Security considerations
- The CSP does not change what icons can load by default (maintainer decision C keeps `img-src http: https:`).
- `frame-ancestors 'none'` duplicates `X-Frame-Options: DENY` for modern browsers.

## Risks / open questions
- A future SvelteKit version could add more inline scripts; the hashes are computed from the actual build, and AC5 fails CI if anything is blocked.
