# Unicode Username Support Handoff

Date: 2026-12-11. Status: implemented and verified.

## Shipped Changes

- Recommended Unicode username minimum is 2 characters (maximum remains 20).
  Migration `202612110001_unicode_username_min_length.sql` updates only Unicode
  mode with the old recommended minimum of 3. ASCII mode and other values stay
  untouched. Admin registration restore/fallbacks use 2.
- Tiptap mention suggestions use a Unicode-aware matcher aligned with the
  authoritative backend grammar. Chinese punctuation, whitespace, and line
  boundaries work; embedded-word and email at-signs remain excluded.
- Public profile links consistently use `forumUserProfilePath`.
- Browser QA found and fixed encoded Chinese profile 404s: profile, activity,
  bookmark, and badge HTTP boundaries decode one path segment exactly once,
  reject malformed escapes/separators/controls, and return `profile.invalid`
  400. OpenAPI documents the new 400 response for those four operations.

## Verification

- `go build ./...`: PASS.
- `./scripts/test-api-isolated.sh`: PASS, all 6 shards exit 0, no-cache.
- Web `bun run typecheck`: PASS.
- Web `bun test`: 3600 pass, 1 skip, 0 fail.
- Web `bun run build`: PASS.
- `node tests/validate-architecture-boundaries.mjs`: PASS.
- `ruby scripts/validate-openapi-refs.rb`: PASS (3812 refs, 65 files).
- Independent code review: initial important admin-default issue fixed; focused
  follow-up approved the path decoder with no blocking findings.
- Browser acceptance: `storage/qa/unicode-usernames/ACCEPTANCE.md`; registration
  as `张三`, encoded profile 200, Chinese suggestion selection, cross-user
  `mention` notification to `李四`, and 390x844 no-overflow all verified.

## Deliberate Rulings

- `你好@张三` remains invalid: the backend mention grammar excludes Unicode
  letters immediately before `@`. Changing this would diverge UI and notices.
- No commits were made because the user did not request them and the approved
  plan had no commit steps.

## Deferred Minors

- Derive the matcher's character classes and maximum from the shared mention
  source to prevent future grammar drift.
- Add matcher negative coverage for a right parenthesis at end of text.
- Add an Options resolver assertion for `MinLength == 2` beyond the default map.
- Add direct HTTP-level malformed-username and bookmark/badge decoding tests.

## Cleanup

Disposable QA database and Redis were removed, preview servers stopped, and
temporary `.claude/launch.json` / `.playwright-mcp` files deleted. The existing
port-3000 service and development database content were not modified.
