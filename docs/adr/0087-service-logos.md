# 0087 — Service logos: a vendored subset of Dashboard Icons, served as hashed files

Status: proposed (M22d). Closes the point left open by [0070](0070-integration-categories.md) ("no logo files are added until their source and licence are chosen").

## Context
Pickers, the connections screen and card headers need the logo of each service (Jellyfin, Sonarr, Pi-hole…). The rules: the set must be open and its licence checked, nothing may load from another site, only the logos a page shows may be sent, and the initial JavaScript must stay under 150 kB gzip.

## Options
### The set
| Set | Licence | Notes |
|---|---|---|
| [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons) (Homarr Labs) | Apache-2.0 | Colour SVGs made for homelab dashboards; the set Homarr itself uses. Checked on 2026-12-10 against its `svg/` folder: it has a file for 49 of NaviDock's service integrations (48 usable, 134 kB together; one too large, see the guards). |
| [selfh.st icons](https://github.com/selfhst/icons) | CC BY 4.0 | Similar coverage. Attribution is a licence condition for every copy, and SVG is not available for every icon. |
| [Simple Icons](https://github.com/simple-icons/simple-icons) | CC0-1.0 for the collection, "individual licenses where available" | One colour, and many homelab services are missing (Bazarr, Prowlarr, Tdarr, Frigate…). |

### How the files reach the browser
1. **Inline SVG in components** (or imported as strings). Every logo ends up in JavaScript: about 134 kB before compression for the full set, most of it in the initial chunk, and third-party SVG markup would be parsed as part of the page.
2. **Files under `web/static/logos/`**, addressed by name. No JavaScript, but no content hash, so no long-lived caching, and the interface needs a separate list of which ids have a file.
3. **Imported as URLs through Vite**, emitted as hashed files under `/_app/immutable/assets/` and shown with `<img>`.

## Decision
**Dashboard Icons, vendored, option 3.**

- **Vendored subset, not a dependency.** Only the SVGs of services NaviDock integrates with are copied into `web/src/lib/logos/svg/<integration id>.svg` (renamed from the upstream name, content unchanged). Next to them: `LICENSE` (the Apache-2.0 text) and `SOURCE.md` with the upstream commit and a table "our file ← upstream file". No npm package and no download at build time.
- **Licence duties (Apache-2.0 §4).** The licence text travels with every copy: it is in the repository next to the files and is served by the binary at `/licenses/dashboard-icons.txt` (a file in `web/static/licenses/`). `docs/about/licenses.md` gets a "Service logos" entry: the set, its copyright line ("Copyright (c) 2024 Bjorn Lammers, Meier Lukas, Thomas Camlong and Homarr Labs"), the licence, the pinned commit, and that the files are unmodified. Upstream ships no `NOTICE` file; if one appears at the pinned commit it is copied too.
- **Trademarks.** A logo stays the trademark of its owner whatever the licence of the drawing. The logos are used only to identify the service a card or connection talks to; the existing "Trademarks and services" paragraph of `licenses.md` says so and is extended to name the logos.
- **Serving.** `web/src/lib/logos/index.ts` builds the table once with `import.meta.glob('./svg/*.svg', { query: '?no-inline', import: 'default', eager: true })` and exports `logoUrl(integrationId): string | undefined`. `?no-inline` matters: Vite inlines assets under 4 KiB as data URLs by default, which would put most logos inside the JavaScript. The table (id → hashed URL) costs about 1 kB gzip; the logos themselves are separate files fetched only when an `<img>` that shows them is on screen.
- **Rendering.** One component, `ServiceLogo.svelte`: `<img src={logoUrl(id)} alt="" loading="lazy" decoding="async">` with fixed width and height. An SVG shown through `<img>` cannot run scripts or load anything else. The logo is decorative (the service name is always next to it), hence the empty `alt`.
- **No logo.** An integration without a file (a plugin, AEMET, Open-Meteo, Speedtest Tracker, WUD, the merged cards such as "Downloads") shows its category glyph ([0089](0089-style-refresh.md)), or the first letter of its name when it has no category. Nothing is ever fetched from another site, and plugins cannot bring a logo in this milestone.
- **Caching.** The server answers paths under `/_app/immutable/` with `Cache-Control: public, max-age=31536000, immutable`. Those files are content-hashed and already public (they are served before sign-in today), so this changes no access rule; it makes each logo, and the app's own chunks, a one-time download.
- **Guards (a Vitest file over the folder).** Every file name is a registered integration id (checked against the catalog fixture); no file is over 48 kB and the folder is under 250 kB; no file contains `<script`, an `on…=` attribute, `<foreignObject`, or a reference to another origin; `SOURCE.md` lists exactly the files present. Upstream's `whats-up-docker.svg` (96 kB) is over the limit, so WUD uses the fallback.

## Consequences
- The binary grows by roughly 150 kB (logos plus the licence text); initial JavaScript by about 1 kB gzip (M22d reports the measured numbers).
- A new built-in integration adds its logo in the same PR when upstream has one; the guard test fails if the file is not listed in `SOURCE.md`.
- Updating the set is a deliberate change: new commit in `SOURCE.md`, new files, the diff reviewed like code.
- The page's Content-Security-Policy is unchanged: `img-src 'self'` already covers the files.

## Sources
- Dashboard Icons: [repository](https://github.com/homarr-labs/dashboard-icons), [LICENSE](https://github.com/homarr-labs/dashboard-icons/blob/main/LICENSE) (Apache License 2.0), README: "All product names, trademarks, and registered trademarks are the property of their respective owners. Icons are used for identification purposes only and do not imply endorsement."
- [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0), section 4 (redistribution).
- selfh.st icons [LICENSE](https://github.com/selfhst/icons/blob/main/LICENSE) (CC BY 4.0); Simple Icons [disclaimer](https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md).
- Vite: [static assets](https://vite.dev/guide/assets) (`?no-inline`), [`build.assetsInlineLimit`](https://vite.dev/config/build-options#build-assetsinlinelimit), [glob import](https://vite.dev/guide/features#glob-import).
