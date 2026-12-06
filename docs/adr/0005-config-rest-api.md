# 0005 — Whole-document config API with ETag concurrency

## Context
The UI needs to read the dashboard, save edits, and import/export the full config. Until M3 there is no authentication, so the write path must at least resist cross-site request forgery from other pages open in the user's browser. Two tabs (or two people) may edit at once.

## Options
1. **Whole document**: `GET /api/config` and `PUT /api/config`, optimistic concurrency with `ETag` / `If-Match`. Edit mode works on a local draft and saves it in one request; import is the same `PUT`; export is the `GET` body.
2. **Granular REST resources** (`/api/boards/{id}/sections/{id}/cards/{id}`, plus reorder endpoints): smaller requests, but ~15 endpoints, partial-failure states during multi-step edits (drag a card across sections = two writes), and import still needs a whole-document endpoint.
3. **JSON Patch (RFC 6902) on the document**: one endpoint, small diffs, but patch application and validation code for no real benefit at this document size.

## Decision
Option 1.
- `GET /api/config` → `200`, body = document, header `ETag: "<first 16 hex chars of sha256(body)>"`. `HEAD` allowed.
- `PUT /api/config` → requires `Content-Type: application/json` (`415` otherwise), body ≤ 1 MiB (`413`), `If-Match` (`428` if missing, `412` if it does not match the current ETag). Valid → atomically stored (ADR 0003), `200` with the stored document and new `ETag`. Invalid → `422`.
- Other methods → `405` with `Allow`.
- Error body (all API errors): `{"error":"<code>","details":[{"path":"boards[0].sections[1].cards[2].options.url","code":"invalid_url"}]}`. `details` only on `422`. Codes are stable identifiers the UI translates: `required`, `too_long`, `out_of_range`, `invalid_format`, `invalid_url`, `duplicate`, `too_many`, `unknown_field`, `unknown_type`, `unsupported_version`, `invalid_json`.
- CSRF: wrap the API with the standard library's `http.CrossOriginProtection` (Go ≥ 1.25; rejects non-safe cross-origin browser requests using `Sec-Fetch-Site`, falling back to `Origin` vs `Host`, [docs](https://pkg.go.dev/net/http#CrossOriginProtection)). Together with the mandatory JSON content type (which a plain HTML form cannot send) this blocks drive-by writes from other sites.
- No CORS headers are sent; the API is same-origin only.
- Export needs no endpoint: the UI downloads the `GET` body as `navidock-config-<date>.json`.

## Consequences
- Two endpoints cover M1 entirely; the API client and its tests stay tiny.
- Last-writer-loses is impossible by accident: a stale tab gets `412` and the UI offers reload or overwrite.
- Every save rewrites the whole file (KBs); fine for the expected size.
- M3 (auth) wraps these handlers; M4 secrets live outside this document so `GET /api/config` never returns them.
- Old browsers behind a reverse proxy that rewrites `Host` and do not send `Sec-Fetch-Site` may get `403` on save; if reported, add a trusted-origins setting (`AddTrustedOrigin`) then, not now.
