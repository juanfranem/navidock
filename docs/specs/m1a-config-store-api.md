# M1a — Config storage & API

## Goal
The server persists the dashboard config (boards → sections → link cards) in a JSON file in a data directory and exposes it through `GET`/`PUT /api/config` with validation and safe concurrent writes, so the UI milestones (M1b, M1c) have a stable contract.

## Scope
- In: data dir flag/env, `internal/config` package (types, strict decode, validation, card type registry with `link`), file store with atomic writes and `.bak`, `GET/HEAD/PUT /api/config` with ETag/If-Match, error format, CSRF protection, Docker `/data` volume, README/CLAUDE.md notes.
- Out (explicitly deferred): any UI (M1b/M1c), link status ping (M1d), migrations (first one arrives with the first schema change), auth (M3), secrets (M4).

## Acceptance criteria
- [x] AC1: Data dir comes from `-data`, else `NAVIDOCK_DATA_DIR`, else `./data`; it is created (`0700`) if missing. With no `config.json`, startup writes `{"version":1,"boards":[]}` (mode `0600`). An unwritable data dir makes `run` return non-zero with a log line naming the path.
- [x] AC2: An existing `config.json` that is invalid JSON, fails validation, or has an unsupported `version` makes startup fail with an error naming the file and the first problem; the file is left byte-for-byte unchanged.
- [x] AC3: Validation (table-driven tests, one row per rule in ADR 0004): ids pattern + uniqueness across the document, slug pattern + uniqueness, title lengths, `span` 1–4, `w`/`h` 1–4, limits on counts, unknown fields, unknown card `type`, `link` options (`label` required, `url` absolute http/https with host — `javascript:`, `data:`, relative and schemeless URLs rejected — `icon` URL-or-short-text, max lengths). Each failure reports `path` + `code`.
- [x] AC4: `GET /api/config` returns `200`, `application/json`, the stored document, and `ETag` = quoted first 16 hex chars of sha256 of the body; `HEAD` returns the same headers without body; other methods (besides `PUT`) → `405` with `Allow: GET, HEAD, PUT`.
- [x] AC5: `PUT /api/config` with matching `If-Match` and a valid body → `200` with the stored document and the new `ETag`; a subsequent `GET` and a fresh store loaded from disk both return it.
- [x] AC6: `PUT` error statuses: missing `If-Match` → `428`; stale → `412`; non-JSON content type → `415`; body > 1 MiB → `413`; malformed JSON → `422` `invalid_json`; invalid document → `422` with `details`. In every error case the file on disk is unchanged.
- [x] AC7: Atomic write: after a successful `PUT`, `config.json.bak` holds the previous bytes; no `.tmp` files remain; a write that fails midway (injected failing writer/rename in the test) leaves `config.json` and the in-memory state unchanged and returns `500`.
- [x] AC8: Concurrency: N goroutines doing `PUT` with the same starting ETag → exactly one `200`, the rest `412`; parallel `GET`s during writes never see a partial document (`go test -race`).
- [x] AC9: CSRF: a `PUT` with `Sec-Fetch-Site: cross-site` (or a mismatching `Origin` and no `Sec-Fetch-Site`) → `403`, file unchanged; same-origin and header-less (curl) requests pass.
- [x] AC10: Docker image declares `VOLUME /data`, sets `NAVIDOCK_DATA_DIR=/data`, and `/data` is owned by `nonroot` (empty dir copied with `--chown`, distroless has no shell); `make docker` + run with a named volume persists a `PUT` across container restarts (manual check, noted in the PR).

## Design notes
- ADRs: [0003 storage](../adr/0003-config-storage-json-file.md), [0004 data model](../adr/0004-config-data-model-and-layout.md), [0005 API](../adr/0005-config-rest-api.md).
- Package `internal/config`:
  - `type Document struct { Version int; Boards []Board }`, `Board{ID, Slug, Title string; Sections []Section}`, `Section{ID, Title string; Span int; Cards []Card}`, `Card{ID, Type string; W, H int; Options json.RawMessage}`; JSON tags camelCase as in ADR 0004.
  - `Decode(r io.Reader) (Document, error)` — strict (`DisallowUnknownFields`), also for `link` options.
  - `Validate(Document) []Problem` with `Problem{Path, Code string}`.
  - `var cardTypes = map[string]func(json.RawMessage, path string) []Problem{"link": validateLink}` — unexported; M4 decides how it opens up.
  - `Store` with `Load(dir) (*Store, error)`, `Get() (body []byte, etag string)`, `Replace(ifMatch string, doc Document) (body []byte, etag string, err error)`; sentinel errors `ErrStale`, plus a `writeFile` seam (func field) so tests can inject failures.
- Canonical serialisation: `json.MarshalIndent(doc, "", "  ")` + `\n` (readable by humans; the ETag is over these bytes).
- `internal/server`: `Options` gains `Config *config.Store`; handler `config.go`; the whole `/api/` subtree is wrapped in `http.NewCrossOriginProtection().Handler`. Reuse `writeJSON`; add `writeError(w, status, code, details)`.
- `cmd/navidock`: new `-data` flag, `NAVIDOCK_DATA_DIR`; load the store before listening.
- Update `CLAUDE.md` Commands (dev: `go run ./cmd/navidock -data ./tmp-data`) and add `data/` to `.gitignore`.

## Test strategy
- `internal/config`: table-driven validation tests from small Go literals; store tests use `t.TempDir()` (inline literals proved clearer than golden files for a document this small). Unknown fields can only be reported by name (`details[0].path` = the field name), because `encoding/json` does not expose their location.
- `internal/server`: `httptest` against `server.New` with a temp-dir store; header-driven CSRF cases.
- `cmd/navidock`: extend `main_test.go` for the data-dir flag/env and the unwritable-dir failure (on Windows, skip the permission case if it cannot be simulated).
- No network.

## Security considerations
- No auth until M3: anyone who can reach the port can replace the dashboard. Mitigations here: CSRF protection, JSON-only writes, size limits, strict validation, http/https-only link URLs (prevents stored `javascript:` XSS). Whether an open write API is acceptable until M3 is **open security decision S2** (see M1 overview below); the recommended default is implemented by this spec and does not block it.
- File permissions `0600`/`0700`; no path from user input ever touches the filesystem (the file name is fixed).
- No outbound requests.

## Risks / open questions
- Unraid permission mismatch (share owned by `99:100`) → README note: run with `--user 99:100` or chown the folder.
- Reverse proxies that rewrite `Host` + very old browsers could hit `403` (ADR 0005).

---

## M1 overview: open security decisions (raise as `needs-maintainer`)

**S1 — Link status ping makes the server request user-configured URLs** (blocks M1d only). Options:
- (a) Server-side check: the browser asks `GET /api/status?cards=<ids>`; the server requests only URLs already saved in the config (never a URL from the request), `HEAD` (fallback `GET` on `405`), 5 s timeout, does not follow redirects (any response < 500 = up), discards the body, caches results 30 s, max 4 concurrent checks, returns only `up/down`, status code and latency. Sub-questions: verify TLS by default with a per-card "skip TLS verification" opt-in for self-signed homelab certs? Allow all destinations (private LAN ranges are the point) but block link-local / cloud metadata (`169.254.0.0/16`, `fd00:ec2::254`)?
- (b) Browser-side check: `fetch(url, {mode: "no-cors"})` from the user's browser. No server outbound traffic, but it only detects "network error vs some response", is blocked by mixed content when NaviDock is on HTTPS and the service on HTTP, and cannot see status codes.
- (c) No ping until auth (M3) exists.
- **Recommendation: (a)** with TLS verification on by default + per-card opt-out, and the metadata ranges blocked; until M3 the risk is that anyone on the LAN who can edit the config can make the server probe hosts it can reach — which they can mostly reach themselves.

**S2 — Unauthenticated write API until M3** (affects M1a/M1c, does not block them). Options: (a) ship it open with CSRF protection and document "put it behind your reverse proxy's auth if the network is shared" (what Heimdall/Dashy do by default); (b) also add `NAVIDOCK_READONLY=true` to disable `PUT` for people who edit only via import on a trusted machine; (c) do not ship edit/import until M3. **Recommendation: (a)**; (b) is a 20-line addition if the maintainer wants it.

**S3 — Icon images from arbitrary URLs** (low; affects M1b). The browser loads `icon` URLs directly (tracking/privacy, mixed-content warnings). Options: (a) allow http/https image URLs, rely on the global `Referrer-Policy: no-referrer`, and decide `img-src` in the M2 CSP; (b) only allow icons bundled or uploaded later. **Recommendation: (a).** Not proxying icons through the server is deliberate (no outbound requests).
