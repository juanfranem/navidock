# 0066 — Fetch errors that name a missing permission

Status: accepted (design for M13b1).

## Context
[ADR 0061](0061-m11-m14-security-decisions.md) Q7 = A: the new Unraid cards need wider read permissions on the API key, listed in the docs, and "a card whose permission is missing says which one". Today a refused request is one code, `upstream_unauthorized` ("The service refused the credentials"), the same for a wrong key and for a good key without the right permission. Error codes are a closed vocabulary the UI translates (ADR 0017); `ErrorInfo` carries only `code`, `status` and `at`.

The Unraid API answers a missing permission with a GraphQL error `{"message": "Forbidden resource", "path": ["shares"], "extensions": {"code": "FORBIDDEN"}}` and a bad key with `UNAUTHENTICATED`, so the integration can tell them apart and knows the root field that was refused. Each root field is guarded by one `RESOURCE:ACTION` permission in the Unraid API source (`@UsePermissions`). Proxmox tokens (M14e) refuse with a privilege name in the same way.

## Options
1. **Keep `upstream_unauthorized` and add the permission to each card's help text.** No contract change, but the card cannot say *which* permission failed when a card needs two, and the help text is not shown next to the error.
2. **A per-card-type manifest text looked up by convention** (`<type>.missingPermission`). Static, one per card type; another naming convention in manifests.
3. **A new error code `missing_permission` with an optional `permission` name** that the integration sets and the UI shows inside a translated sentence. *Chosen.*

## Decision
- `integration.CodeMissingPermission = "missing_permission"`. `integration.Error` gains `Permission string`; `ErrorInfo` gains `Permission string` (JSON `permission`, omitted when empty), copied by the fetcher only when the code is `missing_permission`.
- The host keeps the name only if it matches `^[A-Za-z][A-Za-z0-9_.:-]{0,63}$` (e.g. `SHARE:READ_ANY`, `Sys.Audit`); otherwise the error stays `missing_permission` without a name. The name is a fixed string chosen by built-in Go code from a constant table, never upstream text.
- The UI translates `integration.error.missing_permission`: "The key is missing the permission {permission}" / "A la clave le falta el permiso {permission}", or without a name "The key is missing a permission this card needs" / "A la clave le falta un permiso que necesita esta tarjeta". The name is shown as code (`<code>`), never as HTML.
- Errors are cached and backed off like `upstream_unauthorized` (ADR 0016). Guests see the same text: a permission name is not a secret (it is in the public docs).
- Plugins (ADR 0022) cannot produce this code; their runtime keeps its own error mapping.

## Consequences
- M13b1 maps `FORBIDDEN` with a known root field to this code for every Unraid card; `UNAUTHENTICATED` stays `upstream_unauthorized`.
- One more error key in `en`/`es`, one more field in the values response; Go/TS tests for the name check.
- No new outbound request, secret or route.
