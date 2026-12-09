# 0060 — Cards with several connections

Status: accepted (architecture). Stays inside the maintainer's answers of [ADR 0019](0019-m4-security-decisions.md) (Q4 = A: a secret goes only to the origin it was entered for) and [ADR 0023](0023-integration-connections-and-secrets.md) (host-side injection, binding to integration, source and origin). Extends [ADR 0014](0014-integration-contract.md) (contract), [ADR 0016](0016-integration-polling-and-cache.md) (cache key) and [ADR 0050](0050-guest-value-links.md) (guest values). First user: the `arr.upcoming` card ([M12c spec](../specs/m12c-arr-upcoming.md)).

## Context
M12c adds one card that merges the Sonarr, Radarr and Lidarr calendars. Today:
- a card spec has at most one `connection` field, always required, and its value must be a connection **of the card's own integration** (ADR 0023 Decision 1);
- `Fetch` gets one `Card.Connection` and one `Env.HTTP`, whose transport adds the connection's secret to requests to that connection's origin (Decision 2);
- a secret is bound to (integration, source, origin, insecureTls) and the fetcher checks the binding with the integration id taken **from the card type** (Decision 3, #75);
- the server refuses a whole card with `missing_secret` before any fetch when its connection has no bound secret;
- each \*arr app is its own integration with its own connection and key ([ADR 0027](0027-arr-integrations.md)), so one card that reads three apps needs three connections of three integrations.

Prior art: Homarr widgets pick one or more *integrations* of the kinds the widget supports, e.g. its calendar widget takes Sonarr, Radarr, Lidarr and Readarr integrations together ([integrations](https://homarr.dev/docs/category/integrations/), [calendar widget](https://homarr.dev/docs/widgets/calendar/)). The apps' calendar endpoints are the ones ADR 0027 already uses (`GET <api>/calendar?start&end`, OpenAPI files linked there).

## Decision 1 — Several `connection` fields, each naming the integration it accepts
Options:
1. **A new optional field attribute `integration` on `connection` fields.** Without it the field means what it means today. With it the field accepts connections of the named integration, may be optional, and a card spec may have several (1–5; widened from 4 by ADR 0063 Decision 6, M11e4). Several fields may name the same integration; a card whose fields do must refuse the same connection twice in its own `OptionsValidator`. The card's options stay a flat object of strings: `{"sonarr": "c1", "radarr": "c2", "days": 7}`. *Chosen.*
2. **One list field of connection ids** (any number, of a set of accepted integrations). Allows two Sonarr servers on one card, but needs a new list item type, a new form control (the list control is rows of text inputs), a rule for "which integrations", and per-item error paths; the integration code would have to find out which app each id is.
3. **One `arr` integration with its own connection kind** holding the three addresses and keys. Users would type every address and key again, a secret would need several values and origins per connection (ADR 0023 has one), and ADR 0027 already refused the single `arr` connection.
4. **Do it in the browser**: three ordinary calendar cards merged by the UI. No contract change, but sorting, the limit and the stat would live in the frontend, and plugins or the stat variant could not use it.

Rules of option 1 (checked by `integration.Check` and, across manifests, when the registry is built):
- A card spec has **either** one classic connection field (no `integration`; required; the manifest declares a connection; exactly as today) **or** 1 to 4 fields with `integration`; never both kinds.
- A field with `integration` names a **built-in** integration of the same registry that declares a connection; it may be optional; the manifest that owns the card needs no connection of its own.
- "At least one of them is filled" is the card's own rule (`OptionsValidator`), not the host's.
- Two servers of the same app on one card are not supported: the user adds a second card. A list form can be added later on top of the same attribute if a milestone needs it.

## Decision 2 — The card type belongs to a new built-in integration `arr` without a connection
Options: **(a)** `sonarr.upcoming`: a card that may use only Radarr and Lidarr would be listed under Sonarr and versioned with it; **(b)** a new built-in integration `arr` (package `internal/integration/arrupcoming`, since `internal/integration/arr` is the helper the three apps import) with no `Manifest.Connection` and one card `arr.upcoming`. *Chosen: (b).* ADR 0027's reason against one `arr` integration was one shared connection and key; this one has none: it only borrows the apps' connections. The three app packages export their calendar mapping so the merged card and the single-app calendar cards cannot drift.

## Decision 3 — The host builds one client per connection; binding follows the connection's integration
Options for how `Fetch` reaches each app:
1. **One client per connection, built by the host.** `Card.Connections` maps a field key to its resolved connection (absent when an optional field is empty), and `Env.ClientFor(key)` returns that connection's client or an error. Each client is built by the same `clientFor` as today with that connection alone: its own `insecureTls`, its own "no local address after a public one" state, and a `secretTransport` holding only that connection's secret. *Chosen.*
2. **One client whose transport knows every secret** and picks one by the request's origin. Two apps behind one reverse proxy (`http://nas/sonarr`, `http://nas/radarr`) share an origin, so the transport could not tell which key to send.
3. **Run the owning integrations' own `Fetch`** (`sonarr.calendar`, …) from the host and merge the values. No new env, but the host would need a merge contract per view, and options such as Radarr's `release` do not map.

Details:
- `integration.Connection` gains `Integration` (set by the host from the stored connection). The fetcher binds each secret with **that** id and its `SecretSource`, not with the card type's: `Secret.BoundTo(conn.Integration, source, conn)` is the unchanged check. A Sonarr key is therefore sent only when the stored connection is a Sonarr connection, the field's compiled manifest says `integration: "sonarr"`, the config validator and the values index both checked that they match, and the request goes to the origin the key was saved for. A config (edited or imported) cannot point a field at a connection of another integration: that is `unknown_connection` on save and `invalid_options` at fetch time.
- For such a card `Card.Connection` is nil and `Env.HTTP` / `Env.NewHTTP` carry no secret, as for a card without a connection today.
- The checks that a value does not carry the secret (ADR 0023 amendment, M8f) run for every bound secret of the card.
- Images and actions (`Fetcher.Image`, `Fetcher.Act`) keep reading `Card.Connection`, so a card of this kind has neither until a milestone needs them.
- All of a card's requests run inside one fetch: one slot of the fetch semaphore and the 20 s deadline (ADR 0016).

## Decision 4 — A connection without a usable secret fails alone
Today the values index answers `missing_secret` for the whole card. For fields with `integration` the index does not: the connection is passed with an empty `SecretRev`, the fetcher's `bind` fails for it alone, and `Env.ClientFor(key)` returns `missing_secret` **without building a client**, so nothing is sent to that server. The integration decides what a partial result looks like; a host-level "partial error" list in `/api/values` was considered and left out (a second error channel in the result contract and in every view, for one card).

How `arr.upcoming` uses it is in the spec: apps that answered are shown, each app that failed is one `warning` row at the top, and the card is an error only when every chosen app failed.

## Decision 5 — Cache key, revisions, `Retain`, Test
- `Key` appends, for each connection of `Card.Connections` in the card spec's field order: the field key, the connection id, its canonical options, `insecureTls` and `SecretRev`. A card without `Connections` hashes exactly the bytes it hashes today.
- Saving, replacing or removing any of the secrets changes the secrets generation, the index is rebuilt, the revision in the key changes and the card is fetched again at once (ADR 0023 Decision 3, unchanged mechanism).
- `Retain` needs no change (the index passes the new keys). A connection named by any connection field of any card cannot be removed (`unknown_connection`), and `secrets.Retain` keeps working by connection id.
- **Test** stays where it is: per connection, in the Connections dialog, through each app's own `ConnectionTester`. The card has no test of its own.

## Decision 6 — Guests
ADR 0050 rewrites a guest's value using the card's one connection (drop links to its host, replace its host in text by the connection name). For a card with several connections the same rewrite runs once per connection. Links to LAN hosts are dropped in any case.

A card is also private (ADR 0045) when **any** integration named by its connection fields is private, not only the integration it belongs to: a field may name a private built-in (Frigate, Paperless), and the card would otherwise show that service's data to guests. Such a card answers `sign_in_required` to callers without write access, is not fetched for them, and the guest config drops its options, like the cards of the private integration itself. The check reads the card type's fields, so it holds whether or not the optional field is set.

## Decision 7 — Built-ins only
A plugin manifest with a field that has `integration` is refused at install and load (`builtinsOnly` in `internal/plugin`). Letting plugin code drive requests that carry another integration's key (a Home Assistant token, a Sonarr key) is a wider reach than ADR 0021 Q6 = B and #90 gave plugins, and would be a maintainer decision; nothing in the roadmap needs it.

## Consequences
- Contract stays version 1: `Field.Integration`, `Connection.Integration`, `Card.Connections` and `Env.ClientFor` are additive. `GET /api/integrations` serves the new attribute; the UI's connection field lists the connections of `field.integration ?? manifest.id`.
- **No config schema bump** (`config.CurrentVersion` unchanged): the document's shape does not change; `arr.upcoming` is one more card type whose options are strings and numbers. An older build keeps the card as an unknown external card (`not_installed`), as for any card type it does not know.
- Existing single-connection cards do not change: same manifest rules, same `Card.Connection` and `Env.HTTP`, same key bytes, same `missing_secret` before any request. Tests pin this.
- What changes in the security model is *which code may ask for a request with a key*, not *where a key may go*: until now only the integration a connection belongs to; from now on also a built-in card whose compiled manifest names that integration. The destination stays the bound origin, on a client that holds that key alone. ADR 0027's "a Sonarr key is never sent by the Radarr integration" still holds; "…nor by any other integration" becomes "…nor by any integration that does not name `sonarr` in a reviewed, compiled manifest".
- Two apps behind one reverse proxy share an origin. Each key is still injected only on its own connection's client, and the `arr` helper builds every URL from that connection's address, so each key reaches only its own sub-path; a test covers it. As for every built-in, this rests on reviewed code, not on a path guard (#90 applies to plugins).
- A card of this kind costs up to five upstream requests per fetch instead of one; the semaphore still counts it as one fetch.
