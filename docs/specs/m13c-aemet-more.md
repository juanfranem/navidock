# M13c — AEMET: municipality search, hourly forecast & warnings

## Goal
A user picks the AEMET municipality by name instead of typing a 5-digit code, and can add hourly-forecast and weather-warning cards.

## Scope
- In: a bundled list of Spanish municipalities (INE code + name) offered to the card form as a searchable field; `aemet.hourly` card; `aemet.warnings` card; `aemet` integration version bump; docs and gallery.
- Out (explicitly deferred): maps, radar images, observation data, warnings matched to a municipality (warnings are per area).

## Acceptance criteria
- [ ] AC1: the municipality list (INE code, name, province) is embedded in the binary from a file in the repo built from the official INE list, with its source and date in a README next to it; a test checks count (> 8000), code format and uniqueness. The size added to the binary is reported (target < 200 kB).
- [ ] AC2: the list reaches the browser only when the form needs it (lazy request, cacheable, read class), never in the initial bundle; initial JS stays under 150 kB gzip.
- [ ] AC3: the `municipality` field of AEMET cards offers search by name (accent- and case-insensitive), usable from the keyboard, and stores the 5-digit code as today; existing cards keep working unchanged; typing a code still works.
- [ ] AC4: `aemet.hourly`: the next 12–48 hours (`hours` option, default 24) from `/prediccion/especifica/municipio/horaria/{code}` with the existing two-step fetch; `list` view (hour, condition text, temperature, rain chance) unless the `forecast` shape fits without change; `stat` = current temperature.
- [ ] AC5: `aemet.warnings`: active warnings for an area chosen from a fixed select of AEMET areas, `list` view with the level (yellow/orange/red mapped onto `level`), phenomenon and time span; empty state "no warnings"; `stat` = number of active warnings.
- [ ] AC6: fixtures handcrafted from the AEMET OpenData docs, `httptest` only; error mapping as M4f (401 expired key, 404, 429).
- [ ] AC7: strings `en` + `es`; docs, gallery and their tests cover both new cards.
- [ ] AC8: Playwright: pick a municipality by name in the form; hourly and warnings cards render from canned values.

## Design notes
- The warnings endpoint returns a tar of CAP XML files: parse with `archive/tar` + `encoding/xml`, cap the archive size, the entry count and each entry; nothing is written to disk. If this proves out of proportion, the card is reported as deferred rather than half-built.
- The searchable field is a hint on the existing field schema (as the `import` hint of M7f), not a new field type, so plugins and the contract version are unaffected.

## Security considerations
Same fixed origin and key injection as M4f. New: reading a tar archive from AEMET, bounded as above. The municipality list route serves a static embedded file. No open decision.

## Risks / open questions
- The warnings format is the heaviest part; see design notes.
