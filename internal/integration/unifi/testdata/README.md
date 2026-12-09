# UniFi fixtures

Handcrafted from the UniFi Network API OpenAPI files 9.3.45 and 10.1.84
(https://developer.ui.com/network/v9.3.45/openapi.json). Fictional names,
RFC 5737 addresses, made-up UUIDs.

- `rxRateBps` / `txRateBps` have no unit in the OpenAPI file; the integration
  reads them as bits per second (ADR 0078). `stats-gateway.json` therefore
  means 50 Mbit/s down and 10 Mbit/s up.
- `clients-page.json` rows carry a name, MAC and IP on purpose: the integration
  must not decode them. `totalCount` is rewritten per `filter` by the tests.
- `login-page.html` is what a classic controller without the Integration API
  answers.
