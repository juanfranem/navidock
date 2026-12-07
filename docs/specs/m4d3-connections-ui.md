# M4d3 — Integrations: Connections dialog (UI)

Design: [M4d design](m4d-connections.md), [ADR 0023](../adr/0023-integration-connections-and-secrets.md) Decision 5. Answers used: ADR 0019 Q2 = A, Q4.1(a), Q6 = A. Depends on M4d2.

## Goal
In edit mode the user opens "Connections", adds a connection (integration, name, its options, optional TLS opt-out), types its key once, tests it, and picks that connection in any card of the integration. Saved keys show only as "Saved · Replace · Remove".

## Scope
- In: API client for the secret and test routes; editor support for `connections` in the draft and **pending secret changes** sent after the document saves; lazy-loaded `ConnectionsDialog` (list + form); `connection` field control in `SchemaForm` (select of the integration's connections + "Manage connections"); warnings (plain http with a key; TLS checks off); `missing_secret`, `unknown_connection` and new API codes translated (`en`, `es`).
- Out: plugin connections (M8f); per-integration help pages (M9 docs).

## Acceptance criteria
- [x] AC1 (Vitest): `getSecretStatus`, `putSecret`, `deleteSecret`, `testConnection` parse the M4d2 responses (incl. 404/422/401 errors), send the value only in `PUT`/`test` bodies and never log it.
- [x] AC2 (Vitest): `Editor` keeps pending secret changes (`set` / `remove` per connection id) outside the draft; `save()` sends `PUT /api/config` first, then each pending change; a failed secret request leaves the document saved, reports the connection id and keeps that change pending; pending changes of a connection deleted from the draft are dropped; `dirty` is true while changes are pending. Pending values are never written to the draft, `structuredClone` snapshots or `localStorage`.
- [x] AC3 (Playwright, intercepted `/api/integrations`, `/api/config`, secret routes): the edit-mode toolbar has "Connections" only when the catalog has an integration with a connection; the dialog lists connections with name, integration label, address (origin) and secret state (Saved / Not set / Saved for another address — enter it again); "Add" picks an integration (when more than one), then shows name, the spec's fields (`SchemaForm`), the TLS opt-out only when allowed, and the secret field only when the spec declares one.
- [x] AC4 (Playwright): the secret field is a password input with `autocomplete="off"`; when set it shows "Saved · Replace · Remove"; Replace reveals an empty input; Remove marks it for removal; Save in the editor sends the config then `PUT`/`DELETE …/secret` (asserted request order and bodies); the input is empty after saving and the value is not in the `PUT /api/config` body.
- [x] AC5 (Playwright): "Test" (only when `testable`) posts the draft connection and the typed secret (or none), shows a spinner, then "Connection works" or the translated error code (`upstream_unauthorized` reads "The service rejected the key (wrong or expired)").
- [x] AC6 (Playwright): warnings: a connection URL starting with `http:` while a key is set or typed shows "The key will be sent unencrypted"; the TLS opt-out uses the link-status wording and warning.
- [x] AC7 (Playwright): in a card dialog, a `connection` field lists only connections of the card's integration, preselects the only one when there is exactly one, offers "Manage connections" (opens the dialog and returns), and shows `unknown_connection` from a 422 save. Deleting a connection used by cards is disabled with "Used by N cards".
- [x] AC8 (Playwright): a card answering `missing_secret` in `/api/values` shows "Key missing — set it in Connections" (with a button opening the dialog in edit mode).
- [ ] AC9: every new string in `en` and `es` (parity test); `npm run lint`, `npm run check`, Vitest and Playwright pass; the dialog is lazy-loaded and initial JS stays < 150 kB gzip (reported in the PR); `ui-verifier` checks the dialog and card states on desktop and mobile, light and dark.

## Design notes
- `web/src/lib/api/connections.ts`; `web/src/lib/integrations/ConnectionsDialog.svelte` (imported with `import()` from `EditBoard`, like other on-demand dialogs), `SecretField.svelte`, `ConnectionField.svelte` used by `SchemaForm` for `type: "connection"`.
- `Editor.pendingSecrets: Map<string, { kind: 'set'; value: string } | { kind: 'remove' }>` (plain `Map`, not `$state` of the value; a `$state` counter drives `dirty`).
- Secret status is fetched per connection when the dialog opens (few connections; no list route).
- New connection ids use the existing id generator for cards.

## Security considerations
- Q2 = A: the value lives only in the input and the pending map until sent; never rendered back, never in the draft or exports; Vitest checks the draft and Playwright checks the config body.
- Q4.1(a): http warning; Q4 = A binding is explained by the "Saved for another address" state.
- Q6 = A: TLS opt-out only where the spec allows it, with the existing warning.
- All texts rendered as text; no new remote resources.

## Test strategy
- Vitest for the API client and `Editor` pending secrets (fake `fetch`).
- Playwright with `page.route` intercepts (the real server has no connection-using integration until M4f); one test against the real server with no integration checks that "Connections" is hidden.

## Risks / open questions
- If the browser tab closes between the document save and the secret requests, the connection is saved without a key; the dialog then shows "Not set", which is the honest state.
