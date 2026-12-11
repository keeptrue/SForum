# Decision: Unicode Usernames And Encoded Profile Paths

## Status

Accepted (2026-12-11)

## Context

The username policy already accepted Unicode letters and numbers, but its
recommended minimum of three characters rejected common two-character Chinese
names. The editor suggestion entry also used Tiptap's ASCII-space-only prefix
rule, so it diverged from the authoritative mention parser. Browser acceptance
then exposed a third issue: Fiber preserves percent-encoded path parameters by
default, and profile handlers passed encoded usernames directly to SQL.

## Decision

- Keep Unicode username policy authoritative and configurable. Recommend a
  minimum of two characters and a maximum of twenty; ASCII mode remains strict.
- Migrate only the old recommended Unicode minimum (`3`) to `2`. Preserve ASCII
  mode, custom minima, missing rows, and operator choices at other values.
- Restore recommended registration settings to the same minimum of two.
- Keep one mention grammar: letters, numbers, `_`, and `-`, bounded by 64 code
  points. `@` must be at the start or follow a non-name character; letters,
  numbers, and underscores immediately before it remain excluded so email and
  embedded-word behavior do not change.
- Decode username route parameters exactly once at profile, activity, bookmark,
  and badge HTTP boundaries. Reject malformed escapes, encoded separators,
  and control characters. Do not enable global path unescaping.
- Generate public profile links through the existing `forumUserProfilePath`
  helper so all entries URL-encode exactly once.

## Consequences

- Two-character Chinese names work on fresh and upgraded Unicode-configured
  sites without a new identity field, transliteration, or database uniqueness
  change.
- Chinese mentions work after punctuation, whitespace, and line boundaries;
  `你好@张三` remains intentionally invalid under the existing grammar.
- Encoded Chinese profile URLs resolve to the same account as login and
  database uniqueness lookups.
- Malformed encoded usernames return the existing `profile.invalid` 400 reason
  instead of reaching storage or silently changing path structure.
- The matcher duplicates the mention character classes and maximum today; the
  accepted minor follow-up is to derive both from the shared mention source to
  prevent future grammar drift.

## Evidence

Implementation plan: `knowledge/plans/archive/2026-12/2026-12-11-unicode-usernames.md`.
Browser evidence: `storage/qa/unicode-usernames/ACCEPTANCE.md`.
