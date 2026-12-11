# Done milestones

One line per finished milestone, oldest first. The detail lives in each spec and in the [architecture decisions](../adr/README.md). What is next is in the [roadmap](../ROADMAP.md).

| # | Milestone | Spec |
|---|-----------|------|
| M0 | Scaffolding | [spec](../specs/m0-scaffolding.md) |
| M1a | Core dashboard: config storage & API | [spec](../specs/m1a-config-store-api.md) |
| M1b | Core dashboard: view, import & export | [spec](../specs/m1b-dashboard-view.md) |
| M1c | Core dashboard: edit mode & drag and drop | [spec](../specs/m1c-edit-mode.md) |
| M1d | Core dashboard: link status indicator 🔒 | [spec](../specs/m1d-link-status.md) |
| M1e | Remote icons setting & Content-Security-Policy | [spec](../specs/m1e-remote-icons-csp.md) |
| M2a | Theming: light/dark themes & theme editor | [spec](../specs/m2a-themes.md) |
| M2b | Theming: card variants & list sections | [spec](../specs/m2b-card-variants.md) |
| M2c | Theming: custom CSS 🔒 | [spec](../specs/m2c-custom-css.md) |
| M2d | Theming: themes from a URL 🔒 | [spec](../specs/m2d-remote-themes.md) |
| M2e | Theming: style options & ready-made themes | [spec](../specs/m2e-theme-styles.md) |
| M3a | Auth: access-control seam | [spec](../specs/m3a-access-control-seam.md) |
| M3b1 | Auth: login, sessions & first admin (server) 🔒 | [spec](../specs/m3b1-login-backend.md) |
| M3b2 | Auth: login page, user menu & login settings (UI) 🔒 | [spec](../specs/m3b2-login-ui.md) |
| M3c | Auth: manage users 🔒 | [spec](../specs/m3c-manage-users.md) |
| M3d | Auth: reverse-proxy header auth 🔒 | [spec](../specs/m3d-proxy-header-auth.md) |
| M3e1 | Auth: OIDC login (server) 🔒 | [spec](../specs/m3e-oidc-login.md) |
| M3e2 | Auth: OIDC login (UI) 🔒 | [spec](../specs/m3e2-oidc-login-ui.md) |
| M4a | Integrations: contract, field schema & catalog (server) | [spec](../specs/m4a-integration-contract.md) |
| M4b | Integrations: fetching, cache & values API (server) | [spec](../specs/m4b-integration-fetching.md) |
| M4c | Integrations: card forms, views & stat variant (UI) | [spec](../specs/m4c-integration-ui.md) |
| M4d1 | Integrations: connections, contract & config (server) | [spec](../specs/m4d1-connections-config.md) |
| M4d2 | Integrations: secrets store, API & injection (server) 🔒 | [spec](../specs/m4d2-secrets.md) |
| M4d3 | Integrations: Connections dialog (UI) 🔒 | [spec](../specs/m4d3-connections-ui.md) |
| M4e | Integrations: news (RSS/Atom) 🔒 | [spec](../specs/m4e-news.md) |
| M4f | Integrations: AEMET forecast 🔒 | [spec](../specs/m4f-aemet.md) |
| M5a | Media: Jellyfin connection & latest items | [spec](../specs/m5a-jellyfin-latest.md) |
| M5b | Media: Jellyfin now playing, `progress` view & live cards | [spec](../specs/m5b-jellyfin-now-playing.md) |
| M5c | Media: Jellyfin libraries & `counts` view | [spec](../specs/m5c-jellyfin-libraries.md) |
| M5d | Media: *arr base & Sonarr (queue, calendar, health) | [spec](../specs/m5d-arr-sonarr.md) |
| M5e | Media: Radarr & Lidarr | [spec](../specs/m5e-radarr-lidarr.md) |
| M5f | Media: Prowlarr & Bazarr | [spec](../specs/m5f-prowlarr-bazarr.md) |
| M6a | Home: Home Assistant entities (read-only) | [spec](../specs/m6a-home-assistant-entities.md) |
| M6b | Home: Home Assistant toggles & actions 🔒 | [spec](../specs/m6b-home-assistant-actions.md) |
| M6c | Home: Frigate connection & events 🔒 | [spec](../specs/m6c-frigate-events.md) |
| M6d | Home: camera snapshots 🔒 | [spec](../specs/m6d-camera-snapshots.md) |
| M6e | Home: live camera view 🔒 | [spec](../specs/m6e-live-camera.md) |
| M7a | YouTube: latest videos from channels (no key) | [spec](../specs/m7a-youtube-channels.md) |
| M7b | Unraid: connection, status view & array card 🔒 | [spec](../specs/m7b-unraid-array.md) |
| M7c | Unraid: Docker containers & VMs (read-only) 🔒 | [spec](../specs/m7c-unraid-docker-vms.md) |
| M7d | Unraid: start/stop containers & VMs 🔒🏛 | [spec](../specs/m7d-unraid-actions.md) |
| M7e | YouTube: thumbnails 🔒 | [spec](../specs/m7e-youtube-thumbnails.md) |
| M7f | YouTube: import subscriptions from Google Takeout | [spec](../specs/m7f-youtube-takeout-import.md) |
| M8a | Plugins: package format & versions (server) | [spec](../specs/m8a-plugin-package.md) |
| M8b | Plugins: live catalog & cards of missing plugins | [spec](../specs/m8b-plugin-catalog.md) |
| M8c | Plugins: runtime & loading installed plugins 🔒 | [spec](../specs/m8c-plugin-runtime.md) |
| M8d | Plugins: install, update, rollback & remove from GitHub 🔒 | [spec](../specs/m8d-plugin-install.md) |
| M8e | Plugins: Plugins dialog (UI) 🔒 | [spec](../specs/m8e-plugins-dialog.md) |
| M8f | Plugins: connections & secrets 🔒 | [spec](../specs/m8f-plugin-connections.md) |
| M9a | Release 1.0: user documentation | [spec](../specs/m9a-user-docs.md) |
| M9b | Release 1.0: screenshots | [spec](../specs/m9b-screenshots.md) |
| M9c | Release 1.0: plugin author guide | [spec](../specs/m9c-plugin-author-guide.md) |
| M9d | Release 1.0: versioning, release automation, GHCR image & binaries | [spec](../specs/m9d-release-automation.md) |
| M9e | Release 1.0: release checklist & 1.0.0 tag | [spec](../specs/m9e-release-1-0.md) |
| M10a | Docs: card gallery with a screenshot of every card | [spec](../specs/m10a-card-gallery.md) |
| M10b | Docs: card styles & views gallery for plugin authors | [spec](../specs/m10b-styles-views-gallery.md) |
| M10c | Docs: one page per integration | [spec](../specs/m10c-integration-pages.md) |
| M10d | Docs: example dashboards to import | [spec](../specs/m10d-example-dashboards.md) |
| M11a | Widgets: clock/date & note cards | [spec](../specs/m11a-clock-note.md) |
| M11b | Widgets: bookmarks group card | [spec](../specs/m11b-bookmarks.md) |
| M11c | Widgets: web search card 🔒 | [spec](../specs/m11c-web-search.md) |
| M11d | Widgets: Open-Meteo forecast (no key) | [spec](../specs/m11d-open-meteo.md) |
| M11e1 | Widgets: secret addresses (host mechanism for the calendar) 🔒 | [spec](../specs/m11e-ical-calendar.md) |
| M11e2 | Widgets: calendar from an iCal URL, single events 🔒 | [spec](../specs/m11e-ical-calendar.md) |
| M11e3 | Widgets: calendar, repeating events & time zones | [spec](../specs/m11e-ical-calendar.md) |
| M11e4 | Widgets: calendar, up to 5 calendars 🔒 | [spec](../specs/m11e-ical-calendar.md) |
| M12a | Artwork: `posters` view & Jellyfin artwork 🔒 | [spec](../specs/m12a-posters-jellyfin.md) |
| M12b | Artwork: \*arr posters, wanted counts & disk space 🔒 | [spec](../specs/m12b-arr-artwork.md) |
| M12c | Media: one "upcoming" card across the \*arr apps 🏛 | [spec](../specs/m12c-arr-upcoming.md) |
| M12d | Views: `chart` (sparkline) & `gauge` | [spec](../specs/m12d-chart-gauge-views.md) |
| M12e | Views: chart history kept by the host | [spec](../specs/m12e-chart-history.md) |
| M13a1 | Home Assistant: camera entities 🔒 | [spec](../specs/m13a1-ha-cameras.md) |
| M13a2 | Home Assistant: sensor history, climate & covers (read-only) | [spec](../specs/m13a2-ha-history-climate.md) |
| M13b1 | Unraid: system, load & shares 🔒 | [spec](../specs/m13b1-unraid-system-shares.md) |
| M13b2 | Unraid: UPS & notifications 🔒 | [spec](../specs/m13b2-unraid-ups-notifications.md) |
| M13c | AEMET: municipality search, hourly forecast & warnings | [spec](../specs/m13c-aemet-more.md) |
| M13d1 | News thumbnails 🔒 | [spec](../specs/m13d1-news-thumbnails.md) |
| M13d2 | YouTube @handles & Frigate stats | [spec](../specs/m13d2-youtube-handles-frigate-stats.md) |
| M14a1 | Downloads: host sign-in with a session & qBittorrent 🔒 | [spec](../specs/m14a-downloads.md) |
| M14a2 | Downloads: Basic sign-in, Transmission & SABnzbd 🔒 | [spec](../specs/m14a-downloads.md) |
| M14b1 | Network: Pi-hole v6 🔒 | [spec](../specs/m14b1-pihole.md) |
| M14b2 | Network: AdGuard Home 🔒 | [spec](../specs/m14b2-adguard-home.md) |
| M14c1 | Media: Seerr (Jellyseerr/Overseerr) | [spec](../specs/m14c1-seerr.md) |
| M14c2 | Media: Tautulli | [spec](../specs/m14c2-tautulli.md) |
| M14d | Media: Plex 🔒 | [spec](../specs/m14d-plex.md) |
| M14e1 | Server: Proxmox & Portainer 🔒 | [spec](../specs/m14e1-proxmox-portainer.md) |
| M14e2 | Server: Uptime Kuma & Glances 🔒 | [spec](../specs/m14e2-uptime-kuma-glances.md) |
| M14f | Server: Docker through a socket proxy 🔒 | [spec](../specs/m14f-docker-socket-proxy.md) |
| M14g1 | Apps: Immich & Paperless-ngx | [spec](../specs/m14g1-immich-paperless.md) |
| M14g2 | Apps: Nextcloud & Speedtest Tracker | [spec](../specs/m14g2-nextcloud-speedtest.md) |
| M15 | Tooling: a model per skill and agent, by kind of work | [spec](../specs/m15-model-per-skill.md) |
| M16a | Docs: integration catalog page (categories, card pictures, filter) | [spec](../specs/m16a-integration-catalog.md) |
| M16b | Docs: one header template for every integration page | [spec](../specs/m16b-integration-page-header.md) |
| M16c | Add-card picker grouped by category, with search (UI) | [spec](../specs/m16c-add-card-picker.md) |
| M17a | Actions: who may use them, per connection 🔒🏛 | [spec](../specs/m17a-action-permissions.md) |
| M17b | Actions: pause/resume downloads 🔒 | [spec](../specs/m17b-download-actions.md) |
| M17c | Actions: pause DNS blocking for a while 🔒 | [spec](../specs/m17c-dns-pause.md) |
| M17d | Actions: approve/decline Seerr requests 🔒 | [spec](../specs/m17d-seerr-actions.md) |
| M17e | Actions: start/stop/restart Docker & Portainer containers 🔒 | [spec](../specs/m17e-container-actions.md) |
| M18a | Cards across services: one downloads card 🏛 | [spec](../specs/m18a-downloads-card.md) |
| M18b | Cards across services: one DNS card (Pi-hole + AdGuard) | [spec](../specs/m18b-dns-card.md) |
| M18c | Cards across services: one calendar (iCal + \*arr + Home Assistant) | [spec](../specs/m18c-merged-calendar.md) |
| M18d | Cards across services: one "now playing" (Jellyfin + Plex + Emby) | [spec](../specs/m18d-merged-now-playing.md) |
| M19a1 | New integrations: Emby | [spec](../specs/m19a1-emby.md) |
| M19a2 | New integrations: Navidrome | [spec](../specs/m19a2-navidrome.md) |
| M19a3 | New integrations: Audiobookshelf | [spec](../specs/m19a3-audiobookshelf.md) |
| M19b | New integrations: NZBGet & Deluge 🔒 | [spec](../specs/m19b-nzbget-deluge.md) |
| M19c | New integrations: Jackett & Tdarr | [spec](../specs/m19c-jackett-tdarr.md) |
| M19d1 | New integrations: NUT (PeaNUT) and TrueNAS 🔒 | [spec](../specs/m19d1-truenas-nut.md) |
| M19d2 | New integrations: Synology DSM and OpenMediaVault 🔒 | [spec](../specs/m19d2-synology-openmediavault.md) |
| M19e1 | New integrations: Beszel, Gatus, Healthchecks | [spec](../specs/m19e1-beszel-gatus-healthchecks.md) |
| M19e2 | New integrations: Scrutiny, What's Up Docker | [spec](../specs/m19e2-scrutiny-wud.md) |
| M19f1 | New integrations: Technitium DNS (+ merged DNS card) | [spec](../specs/m19f1-technitium.md) |
| M19f2 | New integrations: UniFi Network (API key) | [spec](../specs/m19f2-unifi.md) |
| M19f3 | New integrations: OPNsense (pfSense on hold) 🔒 | [spec](../specs/m19f3-opnsense.md) |
| M19f4 | New integrations: Traefik 🔒 | [spec](../specs/m19f4-traefik.md) |
| M19g | New integrations: ntfy & Gotify notifications | [spec](../specs/m19g-ntfy-gotify.md) |
| M20a | Widgets: releases of GitHub repos | [spec](../specs/m20a-releases.md) |
| M20b | Widgets: air quality & UV (Open-Meteo) | [spec](../specs/m20b-air-quality.md) |
| M20c | Widgets: countdown & world clocks | [spec](../specs/m20c-countdown-world-clocks.md) |
| M20d | Widgets: embedded page (iframe) 🔒 | [spec](../specs/m20d-iframe.md) |
| M20e | Widgets: releases of container images | [spec](../specs/m20e-image-releases.md) |
| M21 | Roadmap: only live work here, done milestones archived, ideas as issues | [spec](../specs/m21-roadmap-layout.md) |
| M22a | Motion: card entrance, hover, numbers and bars, skeletons, dialogs, drag and drop | [spec](../specs/m22a-motion.md) |
| M22b | Style: elevation, type scale, gradient backgrounds, translucent cards | [spec](../specs/m22b-style.md) |
| M22c | Section icons: a picked icon next to the section title | [spec](../specs/m22c-section-icons.md) |
| M22d | Service logos, bundled: picker, connections and edit mode | [spec](../specs/m22d-service-logos.md) |
| M22e | Settings page: General, Appearance and CSS | [spec](../specs/m22e-settings-page.md) |
| M22f | Settings page: Users and login, Connections, Plugins | [spec](../specs/m22f-settings-users-connections-plugins.md) |
| M22n | Background picture upload in Settings → Appearance | [spec](../specs/m22n-background-upload.md) |
| M22g | Connections by service: grid with status and search | [spec](../specs/m22g-connections-by-service.md) |
| M22h | Add card in two steps: service, then its cards with a picture | [spec](../specs/m22h-add-card-two-steps.md) |
| M22i | Card polish: shared header, big numbers, cover backdrops, empty and error states | [spec](../specs/m22i-card-polish.md) |
| M22j | Card editor as a side panel with live preview and size grid | [spec](../specs/m22j-card-editor-panel.md) |
| M22k | Edit mode with real cards and duplicate | [spec](../specs/m22k-edit-mode-real-cards.md) |
| M22o | Resize by dragging a card or section corner, snapping to the set sizes | [spec](../specs/m22o-resize-by-dragging.md) |
| M22l | Toasts on save and on errors | [spec](../specs/m22l-toasts.md) |
| M22m | Quick search (Ctrl+K) | [spec](../specs/m22m-quick-search.md) |

## Not taken

Compared with Homarr and Heimdall on 2026-12-09, these were left out: Readarr (retired upstream), Pi-hole v5 (no longer maintained), stock prices, Minecraft status and a "custom API" widget. They are niche, and a [plugin](../plugins/README.md) covers them.
