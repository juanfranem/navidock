# Architecture decisions

Each architecture decision record (ADR) explains one non-trivial choice: the context, the options that were considered, what was decided and its consequences. When a later ADR changes a decision, it says so, and the earlier one points to it. For an overview, start with [Architecture and stack](../about/architecture.md).

| ADR | Decision |
|---|---|
| [0001](0001-embed-frontend-in-go-binary.md) | Embed the static frontend in the Go binary |
| [0002](0002-in-house-i18n.md) | In-house i18n instead of a library |
| [0003](0003-config-storage-json-file.md) | Store the dashboard config as one JSON file with atomic writes |
| [0004](0004-config-data-model-and-layout.md) | Config data model, versioning and layout model |
| [0005](0005-config-rest-api.md) | Whole-document config API with ETag concurrency |
| [0006](0006-drag-and-drop.md) | In-house Pointer Events drag & drop for edit mode |
| [0007](0007-m1-security-decisions.md) | M1 security decisions (maintainer answers) |
| [0008](0008-remote-icons-and-csp.md) | Remote icon images and Content-Security-Policy |
| [0009](0009-theme-model-and-tokens.md) | Theme data model, token validation and how tokens are applied |
| [0010](0010-card-variants-and-section-layout.md) | Card variants and list sections |
| [0011](0011-custom-css-and-theme-import.md) | Custom CSS and theme import from a URL (maintainer answers) |
| [0012](0012-auth-architecture.md) | Authentication architecture (M3) |
| [0013](0013-m3-security-decisions.md) | M3 security decisions |
| [0014](0014-integration-contract.md) | Integration contract |
| [0015](0015-integration-settings-schema.md) | Integration settings: field schema and generated forms |
| [0016](0016-integration-polling-and-cache.md) | Server-side fetching and caching of integration values |
| [0017](0017-integration-values-and-stat-variant.md) | Integration value contract, views and the stat (glance) variant |
| [0018](0018-integration-network-and-access.md) | How integrations reach the network, and access classes of the new routes |
| [0019](0019-m4-security-decisions.md) | M4 security decisions (integrations) |
| [0020](0020-oidc-login.md) | OIDC login (M3e) |
| [0021](0021-external-plugins-architecture.md) | External plugins: package, source, versions, storage and live catalog |
| [0022](0022-declarative-plugin-runtime.md) | Declarative plugin runtime (HTTP request + JSON mapping) |
| [0023](0023-integration-connections-and-secrets.md) | Integration connections and host-injected secrets |
| [0024](0024-media-views.md) | Media views: `progress`, `counts`, list item `level`, stat label fallback |
| [0025](0025-jellyfin-integration.md) | Jellyfin integration: authentication header, endpoints and user data |
| [0026](0026-live-cards-short-ttl.md) | Live cards: 30 s TTL floor and faster polling |
| [0027](0027-arr-integrations.md) | \*arr integrations: one integration per app on a shared helper |
| [0030](0030-home-assistant-access.md) | How NaviDock reads Home Assistant |
| [0031](0031-entities-view.md) | The `entities` view |
| [0032](0032-short-ttl-for-built-in-integrations.md) | Shorter TTLs for built-in LAN integrations and TTL-aware polling |
| [0033](0033-m6-security-decisions.md) | M6 security decisions (Home Assistant & Frigate) |
| [0040](0040-youtube-channel-feeds.md) | YouTube through public channel feeds, sharing the news feed parser |
| [0041](0041-unraid-graphql-api.md) | Unraid through its GraphQL API with an API-key connection |
| [0042](0042-status-view.md) | The `status` view (rows with a state, usage and temperature) |
| [0043](0043-card-actions.md) | Card actions (the host contract for changing things upstream) |
| [0045](0045-frigate-events.md) | Frigate events |
| [0047](0047-card-images.md) | Card images (camera snapshots and event thumbnails) |
| [0048](0048-live-camera-view.md) | Live camera view (snapshot refreshed every 2 s) |
| [0049](0049-guest-config-redaction.md) | What guests get from /api/config |
| [0050](0050-guest-value-links.md) | Guests get card values without links to the connection |
| [0051](0051-versioning.md) | Versioning: SemVer tags, one version string embedded at build time |
| [0052](0052-release-automation.md) | Release automation: in-house changelog tool, release PR, tag-triggered workflow |
| [0053](0053-ghcr-image-and-binaries.md) | Distribution: multi-arch image on GHCR and plain binaries |
| [0054](0054-documentation-layout-and-checks.md) | Documentation: Markdown in the repository, checked by tests |
| [0055](0055-documentation-site.md) | Documentation site on GitHub Pages |
| [0056](0056-documentation-media-and-checks.md) | Documentation media, diagrams and checks: Playwright recordings, Mermaid, markdownlint, site check, lychee |
| [0057](0057-theme-style-options.md) | Theme style options: corners, cards, buttons, density, font and background as fixed words, never CSS |
| [0058](0058-host-widget-cards.md) | Host widget cards: clock/date and note render in the browser, no integration, no network |
| [0059](0059-chart-and-gauge-views.md) | The `gauge` and `chart` views, and history kept by the host |
| [0060](0060-cards-with-several-connections.md) | Cards with several connections: `connection` fields that name another built-in integration, one outbound client per connection |
| [0061](0061-m11-m14-security-decisions.md) | M11–M14 security decisions: search engines, iCal addresses as secrets, artwork for signed-in users, Basic and session sign-in, Plex, Docker socket proxy |
| [0062](0062-basic-and-session-sign-in.md) | Host-side sign-in: HTTP Basic and login-then-session, sessions in memory, the credential gate, built-ins only |
| [0063](0063-secret-addresses.md) | Secret addresses: a connection whose secret is the whole URL (iCal), fetched by the host, never shown or exported |
| [0064](0064-posters-view-and-artwork.md) | The `posters` view and artwork from Jellyfin and the \*arr apps: card-relative targets, a longer artwork cache, no covers for guests |
| [0065](0065-private-card-types.md) | Private card types inside a public integration (`CardSpec.Private`, built-ins only) |
| [0066](0066-missing-permission-error.md) | Fetch errors that name a missing permission (`missing_permission`) |
| [0067](0067-remote-list-images.md) | Remote https images on list items of chosen built-in card types (`CardSpec.RemoteImages`) |
| [0068](0068-m13-view-additions.md) | Additive fields for the `entities` (target, activity, position) and `gauge` (`upSince`) views |
| [0069](0069-session-json-header-logout.md) | Session sign-in completed for Pi-hole v6: JSON login, session in a header, best-effort logout |
| [0070](0070-integration-categories.md) | Integration categories (`Manifest.Category`, built-ins only) for the docs overview and menu |
| [0071](0071-merged-downloads-card.md) | One downloads card over several download clients: no service "kind" in the contract, a shared `Read` per client, upload in the stat label, `titleKey` on `progress` items |
| [0072](0072-merged-dns-card.md) | One DNS card over Pi-hole and AdGuard Home: ADR 0071 applies; public card, `list` view with a warning row per failed server, one server per product |
| [0073](0073-action-permissions.md) | Action permissions (#157): "Allow actions" switch per connection (`allowActions`, schema v14), `ActOptIn` policy (signed-in, login on, switch on), `actions_disabled`, audit of the switch, one confirmation list; what M17b–e may add |
| [0074](0074-container-image-registries.md) | Container image releases: Docker Hub and GHCR at fixed origins, anonymous (GHCR pull token from a fixed realm), no connection, public card, TTL 6 h; registry accounts left open |
| [0075](0075-newest-image-version.md) | Which tag is an image's newest version: fixed rule (numeric core + suffix, pre-release words skipped, dotted before single numbers, plain before variants), no user filter |
| [0076](0076-nut-through-peanut.md) | NUT UPS data through PeaNUT's HTTP API (`peanut` integration), not the upsd TCP protocol |
| [0077](0077-truenas-json-rpc-websocket.md) | TrueNAS over JSON-RPC 2.0 on a WebSocket (`coder/websocket`), one short connection per fetch, credential kept by the host (accepted; Q1 A decided in #187) |
| [0078](0078-unifi-integration-api.md) | UniFi through the official Network Integration API with an `X-API-KEY` header (Network 9.0+), not the classic password login; "WAN" = the gateway's uplink |
| [0079](0079-technitium-dns-source.md) | Technitium DNS: Bearer API token, last-24-hours stats, third source of the merged `dns.summary` card |
| [0080](0080-rates-from-counters.md) | Traffic rates from cumulative byte counters with `Env.Record` (OPNsense), not the event stream |
| [0081](0081-session-constants-extra-expired-body.md) | Session sign-in extended for Synology DSM and OpenMediaVault: constant login members, a success match, an extra header, "expired" codes in a `200` body, a POST logout (accepted; Q3 A and Q4 A decided in #187) |
| [0082](0082-session-json-rpc-password-list.md) | Session sign-in for Deluge: a password-only JSON-RPC login (`login.array`) on top of the ADR 0081 success match and "expired" body code (accepted; decided in #180, answer A) |
| [0083](0083-session-authorization-header.md) | A built-in session secret may be sent as `Authorization` (opt-in `allowAuthorization`), for Beszel (accepted; A decided in #183) |
| [0084](0084-embed-frame-src.md) | Embedded pages: CSP `frame-src` built per visitor from the saved embed cards, fixed sandbox and no referrer (accepted; option A of #179) |
| [0085](0085-roadmap-layout.md) | Roadmap layout: only live work in `ROADMAP.md`, finished milestones in `roadmap/done.md`, unplanned ideas as `idea` issues (accepted) |
| [0086](0086-motion.md) | Motion: CSS first, Svelte transitions for what mounts and moves, durations as tokens that reduced motion sets to zero (proposed, M22a) |
| [0087](0087-service-logos.md) | Service logos: a vendored subset of Dashboard Icons (Apache-2.0), served as hashed same-origin files, with glyph and letter fallbacks (proposed, M22d) |
| [0088](0088-settings-page.md) | A `/settings` page that edits the same draft as edit mode, shown under the same check as **Edit**; no server change (proposed, M22e–M22f) |
| [0089](0089-style-refresh.md) | Style refresh: elevation and type tokens, the words `glass`, `aurora` and `dots`, built-in glyphs for section icons (proposed, M22b–M22c) |
| [0090](0090-card-pictures-in-the-app.md) | Card pictures in the app: the `docs/images/cards` pictures bundled into the lazy editor chunk for the add-card picker (proposed, M22h) |
| [0091](0091-background-picture.md) | Background picture: one sniffed upload in the data directory, served same-origin, announced by `X-NaviDock-Background` on `/api/config`; no schema change (proposed, M22n) |
