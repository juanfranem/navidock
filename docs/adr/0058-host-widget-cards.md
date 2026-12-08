# 0058 — Host widget cards

Status: accepted (M11a)

## Context
Until 1.1 the only card that needs no service was `link`; every other card is an integration card whose value the server fetches (ADR 0014–0017). M11 adds cards with nothing to fetch: a clock, a note, a group of bookmarks, a search box.

Two ways to add them:
1. **A built-in "widgets" integration.** Forms come for free from the field schema, but the contract is "the server fetches a value, a view renders it": these cards have no value, the field schema has no list-of-objects field (bookmarks), and every viewer would poll `/api/values` for a clock.
2. **Host card types**, as `link`: validated by the config package, rendered by their own component in the browser.

## Decision
Widgets are **host card types** (`clock`, `note`, later `bookmarks`, `search`): no dot in the type name, options validated in `internal/config` with a `validate`/`canonical` pair each, one Svelte component and one form each, never part of `/api/integrations` or `/api/values`.

- Each milestone that adds a host card type bumps `config.CurrentVersion` (a new type changes what a valid document is; an older binary must answer `unsupported_version`, not `unknown_type`). The migration is a no-op.
- The config package exports the list of host card types so documentation checks (card gallery) cover them.
- Host card types are not available to plugins: a plugin card is always `<id>.<name>`.
- They accept only the default (`compact`) variant unless their spec says otherwise.

## Consequences
- No server work at run time, no polling, no cache entries for widgets.
- Each widget needs its own form and component (no generated form); acceptable for a handful of cards.
- A widget that later needs the server (Open-Meteo, iCal) is an integration, not a host card type.
