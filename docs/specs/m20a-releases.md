# M20a — Widgets: releases of GitHub repos

## Goal
See on the board the latest release (version and date) of up to 10 chosen GitHub repositories, to know when the self-hosted apps in the homelab have an update.

## Scope
- In: integration `github`, card `github.releases` (`list` view); fixed origin `https://api.github.com`; an optional personal access token kept as a connection secret (header `Authorization: Bearer`), which raises the 60 requests/hour anonymous limit; docs, gallery entry, i18n en + es.
- Out (deferred): container images (Docker Hub / GHCR). "Latest version" of an image is not an API field: tags are free-form and unordered and the registries differ (other origins, a token exchange for GHCR), so it needs a design decision beyond a small card. Follow-up line M20e in the roadmap. Also out: pre-releases (`/releases/latest` never returns them), release notes, GitHub Enterprise URLs.

## Acceptance criteria
- [x] AC1: card `github.releases` has a required `repos` list (1–10 items, `owner/repo`); every entry is checked (owner `^[A-Za-z0-9-]{1,39}$`, repo `^[A-Za-z0-9._-]{1,100}$`, never `.` or `..`) before anything is built; table tests.
- [x] AC2: one `GET https://api.github.com/repos/{owner}/{repo}/releases/latest` per repo with `Accept: application/vnd.github+json`, at most 3 at a time; the origin is fixed in code; the token, when saved, travels only in the `Authorization: Bearer` header (asserted through `integration.NewFetcher`); with no token saved no header is sent and the fetch still works.
- [x] AC3: the value is a `list`, one row per repo in the order typed: title `owner/repo`, `source` the tag (plain text, cut), `time` the publish date, `summary` the release name when it differs; `url` is always `https://github.com/{owner}/{repo}/releases/latest` built from the validated options, never from the response. Passes `CheckValueWith`.
- [x] AC4: a repo that fails (404 no release, rate limit, invalid body) while others succeed is a row with `level` `warning` and `source` `—`; if every repo fails the card fails with the first error mapped as usual; body capped at 1 MiB; control characters stripped.
- [x] AC5: `ConnectionTester` does one `GET /rate_limit` so "Test" validates the token; the manifest is valid (registry test), TTL 1 h, strings in `en` and `es` for every key (test).
- [x] AC6: docs: integration page, tile in the Information category, card gallery entry, picker lists and docs tests cover the card; fixtures handcrafted from the GitHub REST docs in `testdata/`.
- [x] AC7: Playwright: adding the card with canned `/api/values` shows the repo rows with their versions.

## Design notes
New package `internal/integration/github`, fixed upstream in the struct (`New()`, unexported `newWithBase` for tests, `Origin` derived from it). The connection has no fields, only the optional secret (like AEMET's key with no address); a card's connection field must be required, so anonymous users still save a connection and leave the token empty. Decision (maintainer): the integration is private (`Private: true`, guests must sign in). Reason: a token with access to private repositories would otherwise show their releases to guests, and NaviDock cannot restrict a token to public data. TTL 1 h and 10 repos max: at most 10 requests per hour per card, under the 60/h anonymous limit for one or two cards. Integration version 1.0.0.

## Security considerations
One fixed public origin; the only user text going upstream is owner/repo, validated by regex before it is put in the path (host outbound rules apply to redirects). The token is a connection secret per ADR 0019/0023 (injected by the host, never in URLs, never in `Card` or `Env`), the optional-secret pattern of ADR 0045. Release names, tags and dates are untrusted: plain text, cut, and links never come from the response. Nothing open.

## Risks / open questions
- A 403 with `x-ratelimit-remaining: 0` is mapped like any 403; the docs tell users to add a token.
