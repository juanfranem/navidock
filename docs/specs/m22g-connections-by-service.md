# M22g — Connections by service

## Goal
The Connections section is a searchable grid of services grouped by category, each tile showing its logo and whether it is connected. Adding a connection starts by clicking the service, not by scrolling a drop-down of about 70 names.

## Scope
- In: the service grid with categories, search and status; "your connections" on top; the service's connections and **Add** inside the tile's detail; `ConnectionForm` opened for a fixed service (no service drop-down for a new connection); `en` + `es`.
- Out (explicitly deferred): testing every connection in the background to show live reachability (status comes from what the page already knows); bulk actions; changing a connection's service after it was created (not possible today either).

## Acceptance criteria
- [ ] AC1: `serviceGroups(manifests, connections, query, label)` returns the services that can have a connection grouped in the order of `GROUP_ORDER`, plugins under "other", each with its connections; empty groups are left out.
- [ ] AC2: with a query it keeps the services whose name or id, or one of whose connections' names, contains it (case-insensitive, trimmed); no match gives no groups.
- [ ] AC3: the section starts with the connected services, then every service by category; a tile shows logo, name, the number of connections and a status: connected, needs attention (a key is missing, unreadable or pending removal), or not connected. The status is text or has a text alternative, not colour alone.
- [ ] AC4: clicking a service without connections opens the connection form for that service; the form has no service drop-down and names the service in its title.
- [ ] AC5: clicking a connected service lists its connections (name, address, key state, Edit) and **Add another**; the limit of connections still disables adding.
- [ ] AC6: typing in the labelled search box filters tiles; a "No service matches" status appears when nothing does; clearing it restores the grid.
- [ ] AC7: adding, editing and deleting a connection still change the draft and are stored on Save exactly as before (the existing connections e2e scenarios pass through the new screen).
- [ ] AC8: the grid is usable with the keyboard (tiles are buttons in reading order, focus returns to the tile when the form closes) and at mobile width (one or two columns).

## Design notes
- Routing and saving: [ADR 0088](../adr/0088-settings-page.md). Logos and fallbacks: [ADR 0087](../adr/0087-service-logos.md). Categories: [ADR 0070](../adr/0070-integration-categories.md).
- `web/src/lib/integrations/serviceGroups.ts` (pure, next to `pickerGroups.ts`, sharing `GROUP_ORDER`); status from the existing `keyState`/`keyWarning` of `connections.ts`.
- `ConnectionsPanel.svelte` becomes the grid; `ServiceTile.svelte`; `ConnectionForm.svelte` takes `integration` as a prop for new connections and drops its `<select>`.

## Tests
- Vitest: `serviceGroups.spec.ts` (AC1, AC2), status mapping table (AC3).
- Playwright: `connections.e2e.ts` reworked for AC3–AC8 with the mocked catalog.
- ui-verifier: the grid with none, some and many connections; search; a service detail; desktop, tablet and mobile width; light and dark; focus order.

## Screenshots
Regenerate `connections.png`; update the "Connections" part of `docs/user/` and the integration pages' "add a connection" steps if their wording names the drop-down.

## Security considerations
Presentation only: the same draft edits and the same secret requests as before; no new endpoint, input or stored value. No open decision.

## Risks / open questions
- "Status" is the key state, not reachability. A live check per connection would be new outbound requests and is left out.
