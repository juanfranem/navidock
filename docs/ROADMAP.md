# Roadmap

What is being built now and what comes next. Finished milestones move to [done milestones](roadmap/done.md), one line each; ideas not yet planned are [issues labelled `idea`](https://github.com/juanfranem/navidock/issues?q=is%3Aissue+is%3Aopen+label%3Aidea). How this file is kept: [ADR 0085](adr/0085-roadmap-layout.md).

Status: `todo` · `doing` · `blocked (needs maintainer) #<issue>` (finished rows move to the archive).
Milestones run in order of dependencies; a blocked milestone does not stop independent ones.
🔒 = contains security/auth decisions → open a `needs-maintainer` issue for those parts.
🏛 = big or high-impact → the `architect` agent designs it (and may split it into `MNa`, `MNb`…) before implementation.

| # | Milestone | Depends on | Status |
|---|-----------|------------|--------|
| M22 | UI refresh: motion, style, logos, settings page, pickers by service 🏛 | – | todo |

## M22 — UI refresh 🏛
The dashboard and the edit mode work but look plain: flat cards, almost no motion, no service logos, ten buttons and modal dialogs for every setting, a ~70-option drop-down to pick a connection's service and a long list of card types. Keep the budget (initial JS < 150 kB gzip, no UI kit; Svelte's own `transition`/`animate` only) and honour `prefers-reduced-motion`. Parts, in this order (the architect splits them into sub-milestones):
1. **Motion and overall style:** staggered card entrance, hover lift, animated numbers and bars, skeletons while loading, dialog transitions, smooth drag and drop; elevation, a stronger type scale, section icons, optional background image or gradient with translucent cards.
2. **Service logos:** a bundled, licence-checked SVG set (logos were deferred in ADR 0070), only the logos in use are sent, nothing loads from another site.
3. **Admin:** a `/settings` page with a side menu (General, Appearance, Users and login, Connections, Plugins, CSS) instead of the toolbar of dialogs; connections as a grid of services by category with status and search, adding one starts by picking the service; **+ Add card** in two steps (service, then its cards with a picture from `docs/images/cards/`).
4. **Polish:** cards with a header (logo, status dot), big numbers with a sparkline, artwork backdrops, empty/error states with an icon; editing a card in a side panel with a live preview and a visual size picker; edit mode shows the real cards dimmed with edit/duplicate/delete on hover; short toasts on save and on errors.
5. **Optional:** a Ctrl+K quick search over links and boards.
