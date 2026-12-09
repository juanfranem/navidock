# GitHub fixtures

Handcrafted from the GitHub REST API documentation,
https://docs.github.com/rest/releases/releases#get-the-latest-release (a release has `tag_name`, `name`,
`published_at`, `html_url`, `prerelease`, `draft`; a repo with no release answers HTTP 404 with
`{"message":"Not Found",...}`) and https://docs.github.com/rest/rate-limit/rate-limit. Values are invented.

- `release-latest.json`: the docs' example; `html_url` points to another host to prove it is never used.
- `release-named.json`: a name with a control character and markup, a date in 2026.
- `not-found.json`: the 404 body of a repo with no release.
- `rate-limit.json`: the answer of `GET /rate_limit`.
