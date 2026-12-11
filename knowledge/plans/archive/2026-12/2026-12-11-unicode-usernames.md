# 中文用户名支持修复 Implementation Plan

> **For agentic workers:** Implementation is complete in the working tree. Use superpowers:executing-plans only if resuming unfinished verification; do not redo completed tasks. Steps use checkbox (`- [x]`) syntax for tracking.

**Status:** implemented and verified (2026-12-11).

**Goal:** 让中文用户名可以按常规姓名长度注册，并保证中文、标点、换行后的 `@中文名` 能打开候选、被解析和通知。

**Architecture:** 保留现有 Identity 用户名策略与 Forum 提及语法，不引入新身份字段或 ASCII 映射。后端只调整 Unicode 用户名的最短长度及既有部署的一次性迁移；前端为 Tiptap suggestion 提供与 `forumMentionTokens` 同源的自定义匹配器，消除默认前缀白名单造成的差异。

**Tech Stack:** Go 1.26、PostgreSQL/Goose、Nuxt 4、Vue 3、Tiptap Suggestion、Bun。

**Spec:** 本计划依据 2026-12-11 的代码调查与真实函数复现；没有独立产品规格书。

## Global Constraints

- 计划已完成实施与验证。
- 保留 `identity.username.charset=ascii` 的严格限制；Unicode 模式允许各语言字母、数字、`_`、`-`，按 Unicode code point 计长。
- 长度继续由 `identity.username.min_length` / `identity.username.max_length` 管理，不写死第二套策略。
- 既有运营自定义值不得被默认值迁移覆盖；没有显式用户名配置的部署才应用新推荐值。
- 提及通知的唯一权威仍是 `apps/api/app/Models/Forum/mentions.go` 的 `MentionedUsernames`，不得为中文增加另一套解析器。
- 邮箱中的 `@`、字母/数字/下划线相邻的 `@`、代码块与行内代码仍不得触发候选或通知。
- 不修改 `.gitignore` 等无关用户改动；不新增权限、路由、表或前端公开 API 形状。

## Evidence

| 现象 | 定位 | 真实复现 |
| --- | --- | --- |
| 两字中文名被拒绝 | `apps/api/app/Models/Options/community_policy_options.go:114` 默认 `min_length=3`；`username_policy.go:15-18` 按字符计长 | 真实 `UsernamePolicy{MinLength:3, Charset:"unicode_letters_numbers"}.Validate`：`张三` 返回 `auth.username_too_short`，`张三丰`、`用户-123`、`Élodie` 通过 |
| 中文/标点/换行后不能打开 @ 候选 | `apps/web/app/utils/editor/mentions.ts:274-298` 未传 `allowedPrefixes` / `findSuggestionMatch`；Tiptap 默认只允许空前缀或单个空格 | 直接调用真实 `findSuggestionMatch`：`@张三`、` @张三` 有结果；`你好@张三`、`你好，@张三`、`你好\n@张三` 全部返回 `null` |
| 后端最终提及解析已经支持中文 | `apps/api/app/Models/Forum/mentions.go:15` 使用 `\pL\pN`；`apps/web/app/utils/forum/forumMentions.ts:15-22` 同源 | 现有前后端测试均覆盖 `@张三`；问题只在编辑器候选入口，不在通知解析器 |

补充：`identity.username.charset` 的代码默认值与后台推荐均为 `unicode_letters_numbers`，所以不能把中文注册失败归因于“只支持 ASCII”。也没有发现把中文用户名转拼音、转 URL 编码后再登录的逻辑。

## Review Focus

- 单字与两字中文名：本计划推荐最短 2 字；单字仍拒绝，因为公共 `identity.username.min_length` 的允许下限是 2。
- 全角字符、扩展汉字与 emoji：扩展汉字按 Unicode 字母接受；全角数字/字母是否属于策略范围不静默扩大；emoji 继续拒绝。
- 既有 ASCII 模式与自定义最短长度：继续严格按原策略执行，不被中文修复或迁移放宽。
- 提及前导为中文、全角标点、换行、括号、邮箱或代码：中文、全角标点、换行、括号可作为合法边界；汉字/字母/数字相邻仍不是边界，邮箱与代码继续排除。
- 中文用户名的链接、登录和大小写不敏感唯一性：登录/资料查询已有 `lower` 归一化；链接必须继续经过 URL 编码，不得出现双重编码或 404。

---

### Task 1: Unicode 用户名最短长度改为 2，并迁移旧推荐值

**Files:**
- Modify: `apps/api/app/Models/Options/community_policy_options.go:114`（默认值）、`:17-20`（保持可配置范围 2–64）
- Create: `apps/api/database/migrations/202612110001_unicode_username_min_length.sql`
- Create: `apps/api/app/Models/Identity/username_policy_test.go`
- Modify: `apps/api/app/Models/Options/community_policy_options_test.go`
- Create: `apps/api/database/migrations/username_min_length_migration_test.go`
- Modify: `apps/web/i18n/locales/zh-CN.json:4976`、`apps/web/i18n/locales/en-US.json:4937`

**Interfaces:**
- Consumes: `identity.UsernamePolicy.Validate(username string) (bool, string)`，不改签名。
- Produces: 新安装默认 `identity.username.min_length=2`；既有数据库仅将「Unicode 模式且仍为旧推荐值 3」的配置迁移为 2。

- [x] **Step 1: Write failing policy tests**

创建表驱动测试，固定断言：

| username | min | charset | expected |
| --- | --- | --- | --- |
| `张` | 2 | `unicode_letters_numbers` | `auth.username_too_short` |
| `张三` | 2 | `unicode_letters_numbers` | 通过 |
| `用户-123` | 2 | `unicode_letters_numbers` | 通过 |
| `𠀀𠀁` | 2 | `unicode_letters_numbers` | 通过（按 code point，不是字节） |
| `ＡＢＣ` | 2 | `unicode_letters_numbers` | 通过（字母） |
| `user😀` | 2 | `unicode_letters_numbers` | `auth.username_invalid_charset` |
| `张三` | 3 | `ascii` | `auth.username_invalid_charset`（保持 ASCII 严格模式） |
| `ab` | 3 | `ascii` | `auth.username_too_short`（自定义策略不被覆盖） |

同时钉住空串、首尾空白、保留名不区分大小写与最大 20 字边界。新增 Options 默认值断言 `NameIdentityUsernameMinLength == "2"`，该断言必须在修改默认值前失败。

- [x] **Step 2: Run the focused test and confirm failure**

Run: `cd apps/api && go test ./app/Models/Identity -run TestUsernamePolicyUnicode -count=1`

Expected: `张三` 在 min=2 的测试已经通过，但新增默认值/Options 测试应断言当前默认仍为 3 而失败；先运行 Options 的默认断言定位旧值。

- [x] **Step 3: Change the default and migration**

将代码默认 `NameIdentityUsernameMinLength` 从 `"3"` 改为 `"2"`。新增 Goose Up/Down 迁移：Up 只在 `identity.username.charset='unicode_letters_numbers'` 且 `identity.username.min_length='3'` 时改为 `'2'`；Down 只把 `'2'` 改回 `'3'`，不得触碰其他值。迁移应可通过既有 reversible 检查。

- [x] **Step 4: Add migration behavior tests**

覆盖：Unicode+3→2；Unicode+4 不变；ASCII+3 不变；缺行不插入；重复执行幂等；Down 恢复 2→3 且不碰 4。更新 Options 测试，断言默认值为 2 且后台仍允许 2–64。

- [x] **Step 5: Update operator copy and verify**

把后台推荐从「3–20 字」改为「2–20 字」，英文同步。运行：

```bash
cd apps/api && go test ./app/Models/Identity ./app/Models/Options -run 'TestUsernamePolicyUnicode|TestCommunityPolicy' -count=1
```

```bash
cd apps/web && bun test tests/framework/i18nCatalog.test.ts
```

Expected: 全部通过，无新迁移遗漏。

### Task 2: 让编辑器 @ 候选与权威提及边界一致

**Files:**
- Modify: `apps/web/app/utils/editor/mentions.ts`
- Modify: `apps/web/tests/framework/editorMentions.test.ts`
- Modify: `apps/web/tests/forum/forumMentions.test.ts`（同源语法对照）

**Interfaces:**
- Consumes: `forumMentionTokens` 与 `forumMentionPatternSource` 的边界定义 `[^\p{L}\p{N}_]`。
- Produces: 导出 `findSForumMentionMatch(config: Parameters<typeof findSuggestionMatch>[0]): SuggestionMatch | null`，供 Tiptap `findSuggestionMatch` 使用；不改变候选 item 或存储格式。

- [x] **Step 1: Write failing matcher tests**

先定义并测试 `findSForumMentionMatch`，直接构造 `$position={pos,nodeBefore:{isText:true,text}}`：

- `@张三`、` @张三`、`你好，@张三`、`你好\n@张三`、`(@张三)` 中，前四项返回正确 range/query；光标停在右括号后时返回 `null`，全角 `＠` 不触发。
- `你好@张三`、`用户@张三`、`a@张三`、`_@张三`、`user@example.com` 返回 `null`（遵循后端权威边界）。
- `@用户-123` 完整返回 query；`@` 后 64 个汉字可匹配，65 个不产生可提交候选。
- 在光标位于 token 中间时，range 覆盖当前完整 token；不匹配最后一个 `@` 之前的普通文本。

再用真实 `Editor` 添加 `@张三`，断言调用 `fetch` 得到 query `张三`，选择候选后 Markdown 含 `@张三丰`，`forumMentionTokens` 能提取。现有代码应因 `你好@张三` 不请求候选而失败。

- [x] **Step 2: Run tests and confirm failure**

Run: `cd apps/web && bun test tests/framework/editorMentions.test.ts tests/forum/forumMentions.test.ts`

Expected: 新 matcher 用例及中文/标点后的 suggestion 用例失败。

- [x] **Step 3: Implement the custom matcher**

在 `mentions.ts` 中基于 Tiptap `findSuggestionMatch` 返回类型实现轻量 matcher：仅在 `@` 前一个字符是行首、空白、标点或其它非 `\p{L}\p{N}_` 字符时识别；token 只允许 `\p{L}\p{N}_-`。使用字符边界而不是 `allowedPrefixes: null`，否则会把邮箱也纳入候选。传入 `Suggestion({ findSuggestionMatch: findSForumMentionMatch })`，保留代码上下文 `allow`、去抖、插入纯文本与既有装饰逻辑。

- [x] **Step 4: Run focused tests**

Run: `cd apps/web && bun test tests/framework/editorMentions.test.ts tests/forum/forumMentions.test.ts`

Expected: 全部通过；中文候选请求、序列化、最终 token 提取都成立，邮箱与代码负例保持通过。

### Task 3: 统一中文资料链接的编码入口

**Files:**
- Modify: `apps/web/app/components/forum/SFHomeRightRail.vue:50-52`
- Modify: `apps/web/app/components/forum/SFHomeTopicRow.vue:153-166`
- Modify: `apps/web/app/components/forum/SFTopicComposerPage.vue:117-118`
- Modify: `apps/web/app/components/forum/SFReactionRoster.vue:129`
- Modify: `apps/web/app/components/settings/SFSettingsAccountSidebar.vue:58`
- Modify: `apps/web/app/components/settings/SFProfileSettingsPage.vue:97`
- Modify: `apps/web/app/composables/navigation/usePublicUserMenu.ts:72`
- Test: 对应组件/composable 的现有渲染测试；若不存在，新增 `apps/web/tests/forum/forumUserProfilePath.test.ts` 只测共享 helper 的既有契约。

**Interfaces:**
- Consumes: 既有 `forumUserProfilePath(username: string): string`（`apps/web/app/utils/forum/forumTaxonomy.ts:799`），它返回 `/u/${encodeURIComponent(username)}`。
- Produces: 上述入口全部调用同一 helper，再交给 `localePath` / `NuxtLink`；不改 helper 签名。

- [x] **Step 1: Write failing route tests**

为至少首页右栏、主题列表作者、设置页公开资料入口添加渲染断言：username=`张三` 时目标为 `/u/%E5%BC%A0%E4%B8%89`（经语言路由时保留对应前缀），username=`用户-123` 不重复编码。现有直接拼接代码应无法满足编码断言。

- [x] **Step 2: Replace ad-hoc profile URLs**

仅在上述文件用 `forumUserProfilePath(username)` 替换 `` `/u/${username}` ``，显式导入 helper。不得对已经编码的路径再次 `encodeURIComponent`。

- [x] **Step 3: Run focused tests and typecheck**

Run: `cd apps/web && bun test tests/forum tests/profile tests/settings`

Run: `cd apps/web && bun run typecheck`

Expected: 全部通过；普通英文用户名路径保持不变。

### Task 4: 双语文档、知识记录与端到端验收

**Files:**
- Modify: `knowledge/decisions/2026-10-03-forum-mention-rendering.md`（补充候选入口也必须服从同一语法）
- Modify: `knowledge/modules/identity.md`
- Modify: `knowledge/modules/frontend.md`
- Modify: `knowledge/modules/profile.md`
- Create: `knowledge/decisions/2026-12-11-unicode-usernames.md`
- Modify: `knowledge/index.md`
- Modify: `knowledge/plans/README.md`
- Create: `knowledge/sessions/2026-12-11-unicode-usernames.md`（实施完成后）

**Interfaces:**
- Consumes: Task 1–3 的最终行为。
- Produces: 一份产品/架构裁决、当前模块事实、实施热 handoff；计划状态从 `draft` 更新为实际状态。

- [x] **Step 1: Record the decision**

记录：用户名继续是 Unicode 身份锚点；最短默认 2；保留 ASCII 严格模式；不做拼音/slug 字段；Tiptap 候选必须复用权威提及边界；既有显式配置不被迁移覆盖。

- [x] **Step 2: Run repository gates**

```bash
cd apps/api && go build ./...
```

```bash
./scripts/test-api-isolated.sh
```

```bash
cd apps/web && bun run typecheck && bun test && bun run build
```

```bash
node tests/validate-architecture-boundaries.mjs
```

Expected: 全部通过；如实记录任何未运行门禁或环境阻塞。

- [x] **Step 3: Browser acceptance**

使用既有开发服务（不得占用或终止用户拥有的 3000 端口），验证：

1. Unicode 默认配置的新站点可用 `张三` 注册、自动登录；既有 ASCII 配置仍拒绝。
2. 主题与评论中，行首、中文逗号后、换行后输入 `@张三` 均出现候选；选中后提交，`@张三` 被解析并产生对应通知。
3. `user@example.com`、`你好@张三`、代码块/行内代码不出现候选。
4. 个人主页、主题作者、首页右栏、设置页跳转均能打开 `张三` 的资料页，无双重编码或 404。
5. 桌面与 `390x844` 下中文候选、用户名和链接无横向溢出。

- [x] **Step 4: Update living notes and handoff**

更新模块笔记与 `knowledge/index.md` 的当前工作流；写一份短 handoff，记录实际命令、测试数量、浏览器证据与残留。完成后更新 `knowledge/plans/README.md` 并按仓库规则归档计划。

## Explicit Non-Goals

- 不增加用户名自助修改、拼音用户名、独立 slug 或用户名字符串哈希列。
- 不修改登录凭据、邮箱规则、数据库 `username_lower` 唯一性语义。
- 不把昵称的唯一性改成与用户名一致。
- 不扩展用户名策略接受 emoji、空格、标点或组合字符。
- 不修改后端 `MentionedUsernames` 的最终解析语法；它已支持中文。

## Self-Review

- 规格覆盖：两字中文注册由 Task 1 覆盖；中文后 @ 候选由 Task 2 覆盖；链接编码由 Task 3 覆盖；既有配置、ASCII、邮箱和代码边界均有测试。
- 接口一致：Task 2 定义的 matcher 只在 Web 内部消费；Task 3 复用既有 `forumUserProfilePath`；后端校验签名不变。
- 未覆盖风险已列入 Review Focus，并分配到 Task 1–3 的测试或 Task 4 的浏览器验收。
- 本计划只批准后实施；Task 4 的浏览器验收不得以单元测试通过代替。
