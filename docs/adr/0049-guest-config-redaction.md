# 0049 — What guests get from /api/config

Status: accepted. Maintainer answer: issue #81 = A. Builds on [ADR 0012](0012-auth-architecture.md) (write class = signed-in user), [ADR 0023](0023-integration-connections-and-secrets.md) (connections) and [ADR 0045](0045-frigate-events.md) Decision 5 (private integrations).

## Context
With login on and the guest view enabled, `GET /api/config` is read class, so a guest got the whole document: every connection's options (the service URL, e.g. Frigate's `http://192.168.1.10:5000`, a port with full admin access) and `insecureTls`, and the options of every card (Frigate camera and object names). `/api/values` already hides the values of private cards from guests (ADR 0045); the document itself did not.

Options (#81): **A** leave connection URLs/options and private card options out for callers without write access; B hide all integration card options from guests; C make `/api/config` write class and give guests a separate layout-only view.

## Decision
A. For callers `canWrite` refuses (guests while login is on):
- every connection keeps `id`, `integration` and `name`; `options` becomes `{}` and `insecureTls` is left out;
- cards of an installed integration whose manifest is `Private` get `options: {}`;
- everything else (settings, boards, sections, titles, link cards, other cards' options) is unchanged.

The redacted document is valid JSON with the same shape, so the UI parses it as before; the guest view never uses connection options or private card options (titles come from the manifest, values from `/api/values`, the "Connections" button is shown only to users who can edit).

**ETag.** The redacted document gets its own ETag (`"guest-<hash of the redacted body>"`), never the stored one. A guest cannot `PUT` (write class, 401), and a page that signs in and edits with a stale guest copy gets 412 instead of saving the redacted document over the real one. `Cache-Control: no-store` stays on every response, so no shared cache keeps one caller's copy for another.

**Read-only in the UI.** The redacted response also carries `X-NaviDock-Redacted: 1`. The UI keeps such a copy read-only: it never opens the editor, overwrites after a conflict, imports or exports from it, and hides those buttons. A page whose session answer still names a user (the session expired while guest view is on) asks for the session again when a redacted copy arrives, once per copy, and then reloads the dashboard for the new session. Without this, a stale editor's "Overwrite" could save the redacted draft and wipe connection and card options that are not required (external plugins).

With login off everyone has write access and gets the full document, as with every other write-class feature.

## Consequences
- No UI change for signed-in users; guests see the same layout, titles and links.
- The redaction is computed per guest request (decode + encode of a document of at most `MaxDocumentBytes`); cheap enough for a guest view.
- Cards of private plugins that are not installed keep their options (the server cannot know they are private); no plugin is private today.
- Non-private card options stay visible to guests by design (A, not B).
