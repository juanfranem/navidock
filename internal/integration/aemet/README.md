# AEMET municipality list

`municipalities.tsv` is the list of Spanish municipalities the AEMET card
forms search by name (M13c). It is embedded in the binary and served at
`GET /api/integrations/aemet/municipalities`.

- **Source:** INE, "Relación de municipios y sus códigos por provincias",
  <https://www.ine.es/daco/daco42/codmun/diccionario26.xlsx> (the 2026 edition,
  8132 municipalities). Downloaded once on 2026-12-08; nothing downloads it at
  build or run time, and tests read only this file.
- **Format** (UTF-8, tab separated, one record per line):
  - 52 province lines: a 2-digit INE province code and the province name.
  - then one line per municipality: the 5-digit INE code (province code +
    3-digit municipality code, without the check digit; this is what the AEMET
    API takes) and the name.
- **Changes to the INE data:** names written by INE as `Name, Article`
  (e.g. `Iglesuela del Cid, La`) are turned into `Article Name`
  (`La Iglesuela del Cid`); province names are the INE ones with the same
  treatment left as is (`Balears, Illes`). Nothing else is altered.
- **Refreshing:** take the newest `diccionario<YY>.xlsx` from the INE page,
  read columns CPRO (B), CMUN (C) and NOMBRE (E) of its only sheet, join
  CPRO and CMUN, sort by code, and write the format above.
