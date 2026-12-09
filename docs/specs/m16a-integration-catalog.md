# M16a — Integration catalog page

## Goal
A reader finds an integration by kind of service: the integrations overview shows a tile per integration, grouped by category, with a picture of its card, its card types and what guests see, plus a filter box; the docs menu is grouped the same way. Inspired by Homarr's integration index, but showing our cards.

## Scope
- In: a `Category` on the integration manifest (ADR 0070), set on every built-in; the overview page `docs/user/integrations.md` rebuilt as category sections of tiles; a small filter script for the docs site; the docs menu (`zensical.toml`) grouped by category; docs tests.
- Out (explicitly deferred): logos (source and licence not chosen yet; noted in the roadmap); the shared page header (M16b); the Add-card picker (M16c); categories for plugins.

## Acceptance criteria
- [x] AC1: `integration.Manifest` has `Category`; `integration.Categories` lists the allowed values in order (`media`, `arr`, `downloads`, `network`, `server`, `monitoring`, `home`, `apps`, `info`); the registry rejects a manifest with any other non-empty value (table test).
- [x] AC2: every built-in integration sets a category from that list (test over `builtin.All()`), mapped as: media = jellyfin, plex, tautulli, seerr; arr = sonarr, radarr, lidarr, arr, prowlarr, bazarr; downloads = qbittorrent, transmission, sabnzbd; network = pihole, adguard, speedtest; server = unraid, proxmox, portainer, docker; monitoring = uptimekuma, glances; home = homeassistant, frigate; apps = immich, paperless, nextcloud; info = news, youtube, aemet, openmeteo, calendar.
- [x] AC3: a plugin manifest that declares `category` is reported as `unsupported_feature` at `manifest.category`, like `private`; the plugin reference lists it among the built-ins-only fields if such a list exists.
- [x] AC4: `docs/user/integrations.md` has, after its intro and before "Connections and secrets", one `## <Category title>` section per category in the order of `integration.Categories`, each holding a `<div class="grid cards" markdown>` list; every built-in integration has exactly one tile, in the section of its category, with: a link to `integrations/<id>.md`, a one-line description, the screenshot `../images/cards/<first card type>.png`, every card type of the integration in backticks, and a "Guests:" line. A docs test checks all of it (titles live in the test: Media, Media management (\*arr), Downloads, Network, Servers and containers, Monitoring, Smart home and cameras, Apps, "News, weather and calendars").
- [x] AC5: the old anchors and their short sections keep working (existing `TestIntegrationsOverview` stays green).
- [x] AC6: the docs menu under "Integrations" is "Overview" then one group per category with the same titles and order, each listing exactly the pages of its integrations; a docs test parses `zensical.toml` and checks it.
- [ ] AC7: `docs/assets/integrations-filter.js` (listed in `extra_javascript`) adds a search box above the first category on the overview page only; typing hides tiles whose text does not contain the query (case-insensitive) and hides category headings left empty; without JavaScript every tile shows. `md_in_html` is enabled; `extra.css` keeps the tile pictures small. Checked on the built site by the docs check (`npm run docs:check`) or the ui-verifier.
- [ ] AC8: `make docs` builds with `--strict`, markdown lint passes, and the roadmap notes logos as deferred.

## Design notes
- `Category` is a plain string type with constants; `Categories` is the ordered slice. Validation sits with the other manifest checks in the registry.
- Tile shape (Material/Zensical grid cards; on GitHub it degrades to a plain list):

```markdown
<div class="grid cards" markdown>

-   **[Pi-hole](integrations/pihole.md)**

    ---

    DNS queries and blocking, with a 24-hour chart.

    ![The Pi-hole summary card](../images/cards/pihole.summary.png)

    `pihole.summary` · `pihole.blocked` · `pihole.activity`

    Guests: see them

</div>
```

- The filter script is plain JS, no dependency: it runs on `DOMContentLoaded` (and on Zensical's `document$` if present), finds `.grid.cards` lists on the page, inserts one `<input type="search">` with a label, and toggles `hidden`.

## Security considerations
None new: docs only, no remote resources, the script reads only the page's own text.

## Risks / open questions
- If Zensical's grid cards differ from Material's, fall back to a plain list with the same content; the test checks content, not the wrapper class.
