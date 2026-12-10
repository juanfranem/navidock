# Technitium DNS fixtures

Handcrafted from the official API documentation
(https://github.com/TechnitiumSoftware/DnsServer/blob/master/APIDOCS.md): "API
Authentication", "API Response Format" and "Get Stats" (`/api/dashboard/stats/get`).
Fictional numbers; the top lists are empty on purpose (the integration must never read them).

- `stats-lastday.json`: type=LastDay with 24 hourly labels (UTC), datasets `Total` and `Blocked`.
- `stats-lasthour.json`: type=LastHour, what the connection test asks for.
- `stats-zero.json`: no queries at all.
- `stats-uneven.json`: `Blocked` has fewer entries than `Total`.
- `invalid-token.json`, `2fa-required.json`, `error.json`: the `status` values besides `ok`.
- `access-denied.json`: `error` for a user without the Dashboard: View permission (the text is a best guess of Technitium's "Access was denied" message).
