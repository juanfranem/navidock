# 0063 — Secret addresses

Status: accepted (architecture). Stays inside the maintainer's answers of [ADR 0061](0061-m11-m14-security-decisions.md) (Q2 = B: an iCal address is kept as a secret, a new "secret address" kind of connection secret, write-only, never in exports, news-feed outbound rules; Q3 = B: calendar events for signed-in users only) and [ADR 0019](0019-m4-security-decisions.md) (Q1 = A, Q2 = A, Q3 = B, Q4 = A with 4.1(a), Q5 = A, Q6 = A). Extends [ADR 0023](0023-integration-connections-and-secrets.md) (connections, host-side secrets) and [ADR 0014](0014-integration-contract.md) (contract). First user: the `calendar` integration ([M11e spec](../specs/m11e-ical-calendar.md)).

## Context
A private calendar is shared as one address that is its own password: Google's "secret address in iCal format" carries the token in the path (`…/calendar/ical/<account>/private-<token>/basic.ics`, [Google help](https://support.google.com/calendar/answer/37648)), iCloud and Nextcloud public links carry it in the path too, and some services put it in the query. Anyone who has the address reads the calendar.

Today a connection has a non-secret `url` option (or a fixed origin), and a separate secret the host adds as a header or a query parameter to requests that go to that URL's origin (ADR 0023 Decisions 2 and 3). An iCal address does not fit: there is no part of it that is safe to keep in `config.json` (the path is the secret) and nothing to inject (the request *is* the secret). Integration code today builds its request URLs itself and gets the `*http.Response` back, whose `Request.URL` is the address that was fetched; Go's client errors (`*url.Error`) print the URL; and Go's client sets a `Referer` with the previous URL on redirects ([net/http Client](https://pkg.go.dev/net/http#Client)).

Prior art: Home Assistant's [Remote calendar](https://www.home-assistant.io/integrations/remote_calendar/) keeps the ICS URL in its config entry (plain JSON); Homepage's [calendar widget](https://gethomepage.dev/widgets/services/calendar/) keeps it in its YAML. Both would put it in an export; Q2 = B says NaviDock does not.

## Decision 1 — A third kind of secret placement: `in: "address"`
Options:
1. **`SecretSpec.In = "address"`: the connection's secret is the whole URL.** The connection then has neither `urlField` nor `origin`; its `fields` hold only non-secret settings (the calendar connection has none: its name is enough). *Chosen.*
2. **Split the address**: origin in the config, path and query as the secret. The host name would be in exports, the user would have to cut the address in two (or the form would, and then show half of it), and "origin changed" would need the user to type a secret again for an address they never typed apart.
3. **A secret option per card** (the card's own field is the secret). Secrets hang off connections everywhere else (store, routes, pending changes in the editor, pruning); a second owner would double all of it.

Rules (`integration.Check`): a connection spec declares exactly one of `urlField`, `origin` or a secret with `in: "address"`. With `in: "address"`: `name`, `prefix` and `suffix` are empty, `optional` and `insecureTls` are refused (ADR 0019 Q6 = A: never for feeds), and the integration must be built in (Decision 7).

## Decision 2 — What is accepted and what is stored
`PUT /api/connections/{id}/secret` keeps its shape (`{"value": …}`). For an address secret the server checks and normalises the value before storing it:
- an absolute URL, at most **2048 bytes**, no control characters or spaces;
- scheme `https`, `http`, `webcal` or `webcals`. **`webcal://` and `webcals://` are stored as `https://`**: `webcal` is only a hint for the operating system to open a calendar app, and Decision 4 never goes from https down to http, so reading it as http would be the weaker choice. `http://` typed as such is allowed (a Radicale or Baïkal on the LAN) with the plain-http warning of ADR 0019 4.1(a);
- a host that `integration.Origin` accepts (ASCII, no `%`, punycode for international names), as for every connection URL;
- **no user name or password** in it (`user:pass@host`): Go would turn it into an `Authorization: Basic` header, which is the sign-in of ADR 0061 Q9, designed with its first user (M14), not here;
- a fragment (`#…`) is dropped.

Problems are answered as today (`422 invalid_secret`, path `value`, codes `required`, `too_long`, `invalid_url`, `invalid_format`); the answer never repeats the value.

`secrets.json` keeps its format (file version 1): the entry's `value` is the normalised address, `origin` is the address's own origin, and the recorded placement is `in: "address"` (placements are recorded since ADR 0023 #75). Nothing about the address is written to `config.json`, so exports, the guest view of the config (ADR 0049) and `/api/values` cannot carry it.

## Decision 3 — Binding without a separate URL
ADR 0019 Q4 = A stops a shared or tampered config from sending a saved secret to another server. Here the config has no say in where the request goes: the address is the destination, and it travels with the secret, not with the document. What a config (edited or imported) can still change is the connection's **integration**, so the binding is:

> an address secret is used only while the stored connection is of the integration (and source) it was saved for, **and** that integration's secret spec says `in: "address"`, **and** the entry was saved as an address.

- A token saved as a header or query secret is never read as an address, and an address is never sent as a header or a query parameter, whatever the config or a later version of the integration says. `integration.Secret` gains `In` (the placement recorded at save); an entry without one is never an address.
- The secrets store is unchanged and does not hand out the placement of one entry, so the binding is checked where the server reads the store: `internal/savedsecret` wraps it and sets `Secret.In` from the placements the store records for the entry's integration and source (`address` only when all are addresses, `ambiguous` when kinds are mixed, which is used as neither). One non-address entry (or one with no recorded placement) saved for an address integration therefore makes all its addresses unusable until it is removed: the binding fails closed.
- `GET …/secret` answers `{"set", "matches", "updatedAt"}` as today; `matches` is false when the rule above fails, and the panel then says the address must be entered again. There is no "saved for another address" case.
- `Connection.Origin` is `""` for such a connection; no code may use it as a destination. `ResolveConnection` allows the empty origin only for address specs.
- An imported config brings the connection (id, name) and no address: its cards show `missing_secret` until the address is typed, as keys do today.

## Decision 4 — The host does the fetch; integration code never holds the address
Options:
1. **A host function that returns only the body.** `Env.ReadAddress(ctx, connID, AddressRequest{Accept, MaxBytes}) ([]byte, error)`. *Chosen.*
2. **Give the integration the address** (in `Connection` or `Env`) and trust reviewed code. One careless `fmt.Errorf("%s: %w", url, err)` or a returned `resp.Request.URL` puts a calendar's password in a value or a log; ADR 0061 says the mechanism stays host-side.
3. **A placeholder URL** the integration requests and a transport swaps for the real one. The integration still gets the `*http.Response` (final URL after redirects, `Location` headers) and Go's errors with the real URL in them.

How `ReadAddress` works:
- `connID` must be a connection of the card being fetched (`Card.Connection`, or one of `Card.Connections` once the cards with several connections of ADR 0060 exist, Decision 6) whose integration declares an address secret; anything else is `not_configured`. No usable secret is `missing_secret` **before any client is built**, for that connection alone.
- One `GET` with the host's `User-Agent` and the given `Accept` (a media-type list, printable ASCII, at most 200 bytes; no other header can be set). Each call gets **its own client** from the existing `clientFor` with no connection and no secret: link-local and metadata addresses refused, LAN allowed, "no local address after a public one" kept per address (ADR 0019 Q3 = B), certificates always checked, no cookies.
- **Redirects** (calendar hosts do redirect, e.g. to a regional server): at most 3, `http`/`https` only, to any host. Added for address fetches: **once a hop used https, a later hop over http is refused** (`blocked_address`), and **`Referer` is removed on every hop**, same host or not, together with every header that is not `Accept`, `Accept-Language` or `User-Agent`. So a redirect target learns only what the calendar's own server chose to put in `Location`.
- The answer is the body only, read up to `MaxBytes` (at most **2 MiB**, the news limit; more is `invalid_response`). The integration never sees the response, its headers, its final URL or the redirect chain.
- **Errors are codes only**: `ReadAddress` returns `*integration.Error{Code, Status}` with `Err` nil, never Go's own error, because `*url.Error` prints the requested URL and the redirect target. Codes are the existing ones (`missing_secret`, `blocked_address`, `upstream_timeout`, `upstream_unreachable`, `upstream_unauthorized`, `upstream_status`, `upstream_rate_limited`, `invalid_response`).
- The whole card is still one fetch: one slot of the semaphore and the 20 s deadline (ADR 0016).

Around it:
- **Cache key** (ADR 0016): unchanged. It already holds the connection id and the secret's random revision, never the value, so a replaced address refetches at once and nothing derived from the address is kept.
- **Echo check** (ADR 0023 amendment, M8f): a value that contains the address is `invalid_value`, as for keys. For an address the check also looks for its path-and-query part, for each path segment and for each query value, when that piece is 16 bytes or longer, as written and percent-decoded and in the same plain and escaped forms, because a calendar file may name its own address or only its token.
- **Logs**: nothing logs a fetch's URL today and that stays; a test saves an address, makes every route and failure happen and looks for the address, and for its token alone, in responses, the config, the export and the captured log.
- **Test button**: `ConnectionTester` works as before with `Env.ReadAddress`. A typed address (`secret` in the test body) is checked and normalised like a saved one and used for that test only; a saved one is used only while Decision 3 holds. The answer is `{"ok": …}` and a code.
- `Env.HTTP` and `Env.NewHTTP` of such a card carry no secret, as for a card without a connection.

## Decision 5 — What the panel shows after saving: only "Saved"
Options: **(a)** nothing but "Saved · Replace · Remove", as for keys; **(b)** also the host name ("Saved · calendar.google.com"), so the user can tell calendars apart and spot a wrong paste.

*Chosen: (a).* Q2 = B says write-only, and the host is not always harmless: a self-hosted Nextcloud or Radicale host name says where the family's calendar lives, and nothing forbids a provider from putting an account in the host name. Nothing needs (b): the connection's **name** tells calendars apart, the form checks the address while it is typed (scheme, host, length, plain-http warning) and **Test** says whether it works. One bit is served besides `set`/`matches`: `plainHttp: true` when the saved address is `http://`, so the ADR 0019 4.1(a) warning stays visible after saving.

While it is typed the address is a normal text input (not a password box): a pasted address that cannot be seen cannot be checked, and it is gone from the screen once applied. It waits in the editor's memory until the dashboard is saved, as keys do (ADR 0023 Decision 5).

## Decision 6 — Several calendars on one card: ADR 0060, not a second way
ADR 0060 ("Cards with several connections") is written with the M12c design and is not on this branch yet, so it is named here without a link. One connection is one address (one secret per connection is what the store, the routes and Replace/Remove are built on), so "1–5 addresses" is "a card that names 1–5 calendar connections". Options:
1. **ADR 0060's `connection` fields with `integration`**, here five fields that all name `calendar`: `calendar` (required) and `calendar2` … `calendar5` (optional). *Chosen.* It reuses `Card.Connections`, the per-connection cache key, "a connection without a usable secret fails alone" and the form control. Two small widenings of ADR 0060 Decision 1: **up to 5** such fields (was 4), and **several fields may name the same integration** (the card's own `OptionsValidator` refuses the same connection twice).
2. **A list field of connection ids.** ADR 0060 looked at it and left it for later (new item type, new form control, per-item error paths). Still not needed for five.
3. **One connection holding up to five addresses.** A secret would need several values, and each address its own Replace/Remove and name.

As built in M11e4 (on the contract of ADR 0060 as merged by M12c), `Connection.Name` is set in `indexCard` for the `Card.Connections` entries only and written into the cache key only when not empty, so keys of existing cards do not change. Before that the card shipped with the one classic connection field `calendar`. Options written by that version (`{"calendar": "<id>", …}`) are valid unchanged once the field gains `integration: "calendar"` and its four siblings, so there is no migration. For the warning row of a calendar that failed and for "show calendar name", `integration.Connection` gains `Name` (the stored connection's name, set by the host, part of the cache key for `Card.Connections` entries only, so existing keys do not change).

## Decision 7 — Built-ins only
A plugin manifest whose secret says `in: "address"` is refused at install and at load with `unsupported_feature` (`builtinsOnly` in `internal/plugin`, and the "built-ins only" column of `docs/plugins/reference.md`), and the declarative runtime has no way to call `ReadAddress`. ADR 0061's consequences say plugins do not get the new host mechanisms unless a later decision says so; a plugin that could map the body of a user's private address onto a card is exactly that decision.

## Consequences
- Contract stays version 1: `SecretInAddress`, `Secret.In`, `Env.ReadAddress`, `AddressRequest` and `Connection.Name` are additive. No config schema bump: a calendar connection is `{id, integration: "calendar", name, options: {}}`.
- `secrets.json` keeps version 1 and its members. A build older than this one keeps a `calendar` connection as one of an unknown integration and never uses its entry.
- Integration code that reads an address is small and cannot leak it by mistake; the price is that it cannot see response headers (no `ETag`/`Last-Modified` revalidation, no charset from `Content-Type`). If a later user needs them, `ReadAddress` can return chosen, safe ones.
- A calendar served only with a user name and password (no secret link) is not supported until the Basic sign-in of ADR 0061 Q9 exists.
- An address typed with `http://` is sent in clear on the first hop; the form warns, as it does for keys over http.
- Two mechanisms now exist for "the host talks, the integration does not hold the secret": injection (keys) and `ReadAddress` (addresses). The sign-in ways of Q9/Q10 will be a third; each stays in `fetcher.go`.
