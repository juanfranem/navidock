# Paperless-ngx fixtures

Handcrafted from the official Paperless-ngx REST API documentation
(https://docs.paperless-ngx.com/api/: token authentication with
`Authorization: Token <token>`, the paged `/api/documents/` list with `count`
and `results`, ordering and paging parameters) and from the response of
`GET /api/statistics/` (`StatisticsView` in `src/documents/views.py` of
https://github.com/paperless-ngx/paperless-ngx: `documents_total`,
`documents_inbox`, `inbox_tag`, `tag_count`, `correspondent_count`,
`document_type_count`, ...). No real data; titles are made up.

- `statistics.json`, `statistics-no-inbox.json`: GET /api/statistics/.
- `documents.json`: GET /api/documents/ with a document without a title, one
  with id 0 and one with an unreadable date; `documents-empty.json`,
  `documents-no-results.json`.
- `login-page.html`: what a reverse proxy login page looks like.
