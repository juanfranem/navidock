# M20e — Widgets: releases of container images

## Goal
See on the board the newest version tag (and, for Docker Hub, its date) of up to 10 chosen public container images on Docker Hub or GHCR, to know when the images the homelab runs have an update.

## Scope
- In: built-in integration `images` (category `info`, no connection, not private), card `images.releases` (`list` view); Docker Hub (`hub.docker.com` API) and GHCR (`ghcr.io`, OCI tags list with an anonymous pull token), both fixed origins ([ADR 0074](../adr/0074-container-image-registries.md)); the "newest version tag" rule ([ADR 0075](../adr/0075-newest-image-version.md)); docs, gallery entry, picker lists, i18n en + es.
- Out (deferred): private images and registry accounts (open security question Q1 below); other registries (Quay, `lscr.io` names, GitLab, self-hosted, any user-chosen host); a per-image tag filter or regex; comparing with the version a container runs (that is What's Up Docker, M19e2); release notes; digests.

## Acceptance criteria
- [x] AC1: options: `images` is a required list of 1–10 entries; each entry parses to a registry and a path per ADR 0074 Decision 2 (`nginx` → Docker Hub `library/nginx`; `linuxserver/jellyfin` and `docker.io/linuxserver/jellyfin` → Docker Hub; `ghcr.io/home-assistant/home-assistant` and `ghcr.io/a/b/c` → GHCR); refused with `invalid_format` at `….images[i]`: other hosts (`quay.io/x/y`, `lscr.io/x/y`, `localhost:5000/x`), uppercase, `:tag`, `@sha256:…`, `..`, empty components, three Docker Hub components, more than 255 bytes. Table tests.
- [x] AC2: `newest` implements ADR 0075 exactly; table tests cover at least: plain semver, `v` prefix, `1.27.3` over `1.27.3-alpine`, linuxserver tags (`4.0.11.2680-ls263` over `-ls99` and over `4.0.10.…`), `10.10.3ubu2404-ls45`, pre-releases skipped (`-rc1`, `-beta.2`, `3.14.0a3`, `nightly`), `latest`/`sha-…`/`pr-…` ignored, `20241201` losing to `1.2.3`, single-number-only images, the Docker Hub push-time tie-break, input order not changing the result, no version tag → not found.
- [x] AC3: Docker Hub: one `GET {hub}/v2/namespaces/{ns}/repositories/{name}/tags?page_size=100` per image (path components escaped), no `Authorization` header; the row's time is `tag_last_pushed`, else `last_updated`; asserted with `httptest`.
- [x] AC4: GHCR: `GET {ghcr}/token?scope=repository:{path}:pull&service=ghcr.io`, then `GET {ghcr}/v2/{path}/tags/list?n=1000` with `Authorization: Bearer {token}`, then the next page with `last=` while a page has 1000 tags, at most 10 pages (cap test: an 11th is never requested and the tags read are used). A `WWW-Authenticate` realm or `Link` URL pointing to another server is never requested; the token is never sent to the Docker Hub server, never in a URL, never in the value; rows have no time.
- [x] AC5: the value is a `list`, one row per entry in the order typed: title the entry as typed, `source` the chosen tag (plain text, cut), `time` per AC3/AC4; `url` built from the validated entry only (`https://hub.docker.com/_/{name}`, `https://hub.docker.com/r/{ns}/{name}`, `https://ghcr.io/{path}`), never from a response. Passes `CheckValueWith`.
- [x] AC6: an entry that fails (404, 429, invalid body, token refused, no version tag) while others succeed is a row with `level` `warning` and `source` `—`; when every entry fails the card fails with the first error mapped as usual (429 → `upstream_rate_limited`); each body capped at 1 MiB; control characters stripped; at most 3 images fetched at a time.
- [x] AC7: manifest valid (registry test): no connection, not private, TTL 6 h, card size like `github.releases`; strings in `en` and `es` for every key (test), help text says which names are accepted and that only public images work.
- [ ] AC8: docs: integration page (accepted names, the "newest tag" rule in plain words with examples, limits), tile in the Information category, card gallery entry, picker lists; docs tests cover the card.
- [ ] AC9: Playwright: adding the card with canned `/api/values` shows one row per image with its tag.

## Design notes
- New package `internal/integration/images`: `images.go` (manifest, options, entry parser), `newest.go` (ADR 0075, pure), `dockerhub.go`, `ghcr.go`. `New()` uses the real origins; unexported `newWithBases(hub, ghcr string)` for tests (as `github.newWithBase`). Fetches use `env.HTTP` (ADR 0018 rules) and `integration.StatusError` mapping as in `github`.
- Integration version 1.0.0. TTL 6 h: at most 10 Docker Hub requests, or 10 × (1 token + up to 10 pages) GHCR requests, per card every 6 h.
- Entry title is the entry as typed (so `nginx` stays `nginx`, not `library/nginx`).
- GHCR pagination builds the next URL itself from the fixed origin, the validated path and the last tag of the page (query-escaped); it never follows the `Link` header.
- Fixtures (handcrafted from the official docs, in `internal/integration/images/testdata/`, with a `README.md` naming the source of each):
  - `dockerhub-tags-nginx.json` (Hub `paginated_tags`: `count`, `next`, `results[]` with `name`, `last_updated`, `tag_last_pushed`, `digest`; mix of `latest`, `mainline`, `1.27.3`, `1.27.3-alpine`, `1.26.2`, `1.28.0-rc1`), `dockerhub-tags-linuxserver.json` (`-lsNNN` tags), `dockerhub-not-found.json` (404 body), a 429 response with `X-RateLimit-*` and `Retry-After` headers built in the test.
  - `ghcr-token.json` (`{"token":"…"}`), `ghcr-tags-page1.json` / `ghcr-tags-page2.json` (`{"name","tags":[…]}`, lexical order, `commit-…`/`pr-…` before `v…` tags), `ghcr-unauthorized.json` (OCI error body `{"errors":[{"code":"UNAUTHORIZED",…}]}`); the 1000-tag and cap pages are generated in the test.
  - Two `httptest` servers (one per registry) so tests can assert which server saw which header.
- UI: no new view or component; the card uses the existing `list` view. Initial JS unchanged (manifest-driven form).

## Security considerations
- Only two fixed public origins; no user-chosen host, no connection, no stored secret. The only user text sent upstream is the image path, validated by the reference grammar before use and path-escaped.
- GHCR's anonymous pull token is issued by `ghcr.io` for public data, obtained from a realm fixed in code (never from `WWW-Authenticate`), kept in a local variable for one fetch, sent only to `ghcr.io`, never logged, cached or placed in the value. Cross-host redirects drop it (ADR 0018). This is not a user secret, so ADR 0019/0023 storage rules are not involved.
- Tags and dates are untrusted: plain text, cut, control characters stripped; links come only from the validated entry.
- Not private: the card only shows public registry data (ADR 0074 Decision 6).

## Open security questions
**Q1 — Registry accounts for private images and higher limits.** Docker Hub tag listing is not pull-limited and GHCR public images need no account, so public images need nothing. Private images would need credentials, in a shape the host does not have: GHCR exchanges user + personal access token (Basic) for a bearer token at `/token`; Docker Hub exchanges a username + PAT for a JWT.
- A. **No accounts** (public images only), as built in this milestone. Nothing to store; the card stays public. *Recommended*: covers the use case (update watch for public homelab images) with no new secret machinery; revisit only if users ask.
- B. **Optional per-registry connection** with a host-held token exchange (a new `SecretSpec`/`SessionSpec` shape: Basic to a fixed token URL, bearer back), integration private when a connection is used. New secret shape and sign-in code in the host (ADR 0062 class).
- C. **Reuse the `github` connection's token for GHCR.** No new form for users, but a secret bound to one integration would be sent by another, which ADR 0023 forbids, and a fine-grained GitHub token cannot read packages anyway.

This milestone implements A, which needs no decision to proceed; B or C would be a later milestone after the maintainer answers.

## Risks / open questions
- Docker Hub's tags endpoint documents no order; we rely on its default (most recently updated first) for the 100 tags we read. If that changes, the card shows the best version among those 100.
- GHCR images with more than 10 000 tags (many commit or PR tags) may hide `v…` tags past the cap; the docs say so. Digit-led versions sort before letters, so plain versions are read first.
- GHCR publishes no rate limits; 6 h TTL keeps requests low.
- An image whose variants are newer than its plain tags shows the variant (ADR 0075 Consequences).
