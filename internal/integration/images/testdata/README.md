# Fixtures

Handcrafted from the official API docs; no real responses, no secrets.

- `dockerhub-tags-*.json`, `dockerhub-not-found.json`: Docker Hub API, list repository tags (`paginated_tags`, schema `tag`): <https://docs.docker.com/reference/api/hub/latest/>.
- `ghcr-token.json`: registry token authentication, anonymous pull token: <https://distribution.github.io/distribution/spec/auth/token/>.
- `ghcr-tags-page1.json`, `ghcr-tags-page2.json`: OCI distribution spec, listing tags (`{"name","tags"}`, lexical order): <https://github.com/opencontainers/distribution-spec/blob/main/spec.md#listing-tags>.
- `ghcr-unauthorized.json`: OCI error body (`errors[].code`) from the same spec.

The 1000-tag pages and the 429 answer are built in the tests.
