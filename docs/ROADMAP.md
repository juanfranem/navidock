# Roadmap

What is being built now and what comes next. Finished milestones move to [done milestones](roadmap/done.md), one line each; ideas not yet planned are [issues labelled `idea`](https://github.com/juanfranem/navidock/issues?q=is%3Aissue+is%3Aopen+label%3Aidea). How this file is kept: [ADR 0085](adr/0085-roadmap-layout.md).

Status: `todo` · `doing` · `blocked (needs maintainer) #<issue>` (finished rows move to the archive).
Milestones run in order of dependencies; a blocked milestone does not stop independent ones.
🔒 = contains security/auth decisions → open a `needs-maintainer` issue for those parts.
🏛 = big or high-impact → the `architect` agent designs it (and may split it into `MNa`, `MNb`…) before implementation.

| # | Milestone | Depends on | Status |
|---|-----------|------------|--------|
| M22b | [Style](specs/m22b-style.md): elevation, type scale, gradient backgrounds, translucent cards | M22a | doing |
| M22c | [Section icons](specs/m22c-section-icons.md) | M22b | todo |
| M22d | [Service logos](specs/m22d-service-logos.md), bundled | M22c | todo |
| M22e | [Settings page](specs/m22e-settings-page.md): General, Appearance, CSS | M22d | todo |
| M22f | [Settings page](specs/m22f-settings-users-connections-plugins.md): Users and login, Connections, Plugins | M22e | todo |
| M22g | [Connections by service](specs/m22g-connections-by-service.md): grid with status and search | M22f | todo |
| M22h | [Add card in two steps](specs/m22h-add-card-two-steps.md): service, then its cards with a picture | M22d | todo |
| M22i | [Card polish](specs/m22i-card-polish.md): header, big numbers, backdrops, empty and error states | M22d | todo |
| M22j | [Card editor](specs/m22j-card-editor-panel.md) as a side panel with preview and size picker | M22h, M22i | todo |
| M22k | [Edit mode with real cards](specs/m22k-edit-mode-real-cards.md), duplicate | M22j | todo |
| M22l | [Toasts](specs/m22l-toasts.md) on save and on errors | M22f, M22k | todo |
| M22m | [Quick search](specs/m22m-quick-search.md) (Ctrl+K), optional | M22l | todo |
| M22n | Background picture upload in Settings → Appearance ([#206](https://github.com/juanfranem/navidock/issues/206): upload, same origin) 🔒 | M22e | todo |

## M22 — UI refresh 🏛
The dashboard and the edit mode work but look plain. M22 adds motion, a richer style, service logos, a settings page, pickers by service and card polish, within the budget (initial JS < 150 kB gzip, no UI kit, no new dependency) and honouring `prefers-reduced-motion`. Nothing loads from another site.

The sub-milestones run in id order, the order of parts the maintainer approved; "Depends on" names what each one really needs. M22m is optional. M22n was added after [#206](https://github.com/juanfranem/navidock/issues/206) and runs right after M22f, before M22g. Decisions: [motion](adr/0086-motion.md), [service logos](adr/0087-service-logos.md), [settings page](adr/0088-settings-page.md), [style and section icons](adr/0089-style-refresh.md), [card pictures in the app](adr/0090-card-pictures-in-the-app.md).
