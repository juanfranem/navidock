# 0075 — Which tag is an image's newest version

Status: accepted (M20e, [spec](../specs/m20e-image-releases.md)). Companion of [ADR 0074](0074-container-image-registries.md).

## Context
A GitHub release has a "latest" field; a container image does not. Tags are free-form names (`latest`, `1.27.3`, `1.27.3-alpine`, `v2.4.0`, `4.0.11.2680-ls263`, `10.10.3ubu2404-ls45`, `3.14.0a3`, `sha-1a2b3c`, `pr-1234`, `20241201`), one image often has hundreds, and GHCR returns them in lexical order with no dates (ADR 0074). The card must pick one tag per image, the same one every time, with no setting for most images.

Prior art: Homarr's Releases widget asks for a per-entry filter built from a prefix, a precision and a suffix ([docs](https://homarr.dev/docs/widgets/releases/)); its users report that a fixed precision breaks when a project goes from `2.9.5` to `3.0` ([#4797](https://github.com/homarr-labs/homarr/issues/4797)). What's Up Docker compares semver tags of running containers with include/exclude regexes per container.

## Options
1. **Most recently pushed tag.** Simple on Docker Hub, but it is often `latest`, `edge`, `nightly` or a variant rebuilt by a cron job, and GHCR has no dates at all.
2. **Strict semver only** (`MAJOR.MINOR.PATCH[-pre]`). Well defined, but drops `1.27`, `v2.4`, four-part versions and every linuxserver.io tag, which are a large share of homelab images.
3. **A fixed "version-looking tag" rule, no user setting.** Parse a numeric core and a suffix, skip pre-releases by keyword, rank numerically. Covers the tag styles above; per-entry filters can be added later as an option if users need them.
4. **Option 3 plus a user regex per entry.** Most flexible; a field most users would not understand, and one more input to validate. Not needed for the first version.

## Decision
Option 3, as one pure function `newest(tags []tag) (tag, bool)` with table tests. A tag is the name plus, on Docker Hub, its push time.

1. **Parse.** A tag is a version when it matches `^[vV]?(\d{1,9})(\.\d{1,9}){0,3}` (the *core*, 1–4 numbers) followed by a *suffix* that is either empty or, after one optional leading separator from `-_.+`, matches `^[A-Za-z0-9][A-Za-z0-9._+-]*$`. Anything else (`latest`, `sha-…`, `pr-…`, `main`) is not a version and is ignored.
2. **Pre-releases are skipped.** Split the suffix into tokens on `-_.+`; the tag is a pre-release when the leading letters of any token, lower-cased, are one of `alpha`, `beta`, `rc`, `pre`, `preview`, `dev`, `nightly`, `snapshot`, `canary`, `unstable`, `next`, `test`, or are `a` or `b` directly followed by a digit (`3.14.0a3`, PEP 440). `ls263`, `alpine3.20`, `ubu2404`, `bookworm` are variants, not pre-releases.
3. **Rank**, highest first, comparing in this order:
   1. dotted cores (two or more numbers) before single numbers, so build numbers and dates like `20241201` never beat `1.2.3` (an image with only single-number tags still gets its highest one);
   2. the core numerically, component by component, a missing component counting as 0 (`17.2` > `17.1.4` > `16.6`; `2.0` = `2.0.0`);
   3. more components first (`1.2.0` before `1.2`);
   4. no suffix before a suffix (`1.27.3` before `1.27.3-alpine`);
   5. Docker Hub only: the newer push time first;
   6. the suffix in natural order, digit runs compared as numbers, highest first (`ls263` before `ls99`);
   7. the tag name, lexically, so the result never depends on the input order.
4. **No version tag** (every tag ignored or a pre-release): the image's row is a warning with source `—`, like a repo that failed in M20a.
5. **Shown as is.** The row shows the tag string unchanged (cut to the list's limit); the parsed numbers are never shown.

## Consequences
- Works with no setting for official images, plain semver, `v`-prefixed versions, four-part versions and linuxserver.io tags.
- An image whose suffix-less tags lag behind its variants shows the variant (`1.28.0-alpine` over `1.27.3`): correct as "newest version", even if not the user's flavour. A per-entry filter (Option 4) can be added later as an optional option field without changing this rule.
- A project whose stable tags carry one of the pre-release words (a variant called `dev`) shows an older tag or none; documented as a limitation.
- The rule is pure and table-tested; no network in its tests.
