# 2026-12-05 信任等级：新人基线门改为运营可配置（D35）

Status: **accepted**（2026-12-05 立，已实施）
前置：`2026-11-10-trust-levels.md`（D1–D32）、`2026-11-11-trust-level-earnable.md`（D33）、
`2026-11-11-trust-level-baseline-narrowing.md`（D34，本文件是它的机制修订，不改其产品口径）。
计划：`../plans/2026-12-05-trust-level-newcomer-gate.md`

## 问题

D34 的减法门把「TL0 不能开新主题、不能传附件」写成**代码常量**
（`apps/api/app/Models/TrustLevels/baseline_grants.go` 的 `baselineGrants`），
由 `Identity/trust_level_grants.go` 在装载 actor 时扣除。默认安装下
`features.trust_levels=enabled`、`trust.new_user_days=7`，于是每个新注册用户都是 TL0：
能回复、不能开主题、不能传附件，而**运营没有任何入口可以改这件事**。

四条具体缺陷（都已在代码里核实，不是推测）：

| # | 缺陷 | 位置 |
| --- | --- | --- |
| 1 | 门控键表是代码常量，没有 option 键；TL0 又被刻意排除在 `trust.levels` 之外，所以后台任何页面都改不到它 | `TrustLevels/baseline_grants.go`；`TrustLevels/config.go` 拒绝 `newcomer` id；`Http/Controllers/TrustLevels/payload.go` 合成项 `editable:false` |
| 2 | 后台「新人设置」只有限流（冷却/日限/外链），没有一个能力开关 | `apps/web/app/components/admin/settings/site/tabs/SFAdminSiteNewcomersTab.vue` |
| 3 | `trust.new_user.forbid_attachments` 是**死配置**：后台勾了、值也存了、`Options.TrustPolicy.ForbidAttachments` 也读出来，但全仓无消费者。真正的附件拦截来自第 1 条的门 | D20 遗留；`Forum/service_trust_limits.go` 的 `newUserLimits` 不读它 |
| 4 | 后台用户详情不反映装载期扣减：TL0 用户详情显示「能开主题」，实际请求被拒 | `Identity/postgres_store_roles.go` 的 `loadAdminUserAccess` 只算静态授予 |

另有一条**解释面**缺口：D1 设计的 `Actor.GrantSource()`（`Identity/permission_origin.go`）
在生产代码里**零调用**，发帖页只有一句通用文案「你的账号当前没有发布话题的权限」，
用户既不知道原因，也看不到解锁条件。

## 决定 D35

### D35-a 两个 allow 极性开关（产品口径不变，控制面新增）

新增两个 option 键，与既有 `trust.new_user.*` 同命名空间、同 `forum.settings.manage` 权限、同为 `public`：

| 键 | 推荐默认 | 语义 |
| --- | --- | --- |
| `trust.new_user.allow_topic_create` | `enabled` | 关闭时 TL0 失去 `topic.create` |
| `trust.new_user.allow_attachment_upload` | `disabled` | 开启时 TL0 得到 `attachment.upload` |

**极性刻意选 allow 而不是 forbid**：`forbid_attachments` 的教训是「默认 false 的 forbid 键」
在 UI 上语义反直觉，而且新增键若默认 forbid=true 会静默改变存量站点行为。allow 极性的默认值
直接表达产品意图，读代码时不需要在脑子里取反。

### D35-b 门控派生只有一个函数

`Policy.GatedPermissions()`（`TrustLevels/policy.go`）是**唯一**的「现在扣哪几个键」派生点：

- 输入是 `baselineGrants`（可门控白名单）+ 两个开关；
- 输出恒为白名单的**子集**，顺序固定 `topic.create` → `attachment.upload`（也是公开读面的下发顺序）；
- 空集返回 `[]string{}` 而非 nil（直接投影到公开 JSON，null 会让前端 `.length` 炸掉）。

`baselineGrants` 从「门控键表」降级为「**可门控白名单**」：它回答「允许被扣什么」，
不回答「现在扣什么」。白名单是安全边界，开关只能缩小集合，不能扩大。

### D35-c 安全红线：`post.create` 永不可门控

`post.create` **不在** `baselineGrants` 里，连候选都不是。理由沿用 D34 §1 的死锁推导：

TL0 若失去回复权 → `comment_count` 恒 0 → TL1 的门槛（回复 5 条）永不满足 →
新人窗口内到不了 TL1 → 只能等账龄闸。把「新人不许发帖」和「升级需要发帖」同时打开，
就是把新人静音成有界的死锁。这条红线由 `newUserAllows` 的 `default: return false` 之外的
**白名单结构**保证：新增可门控键必须同时进白名单与开关分支，漏一处就是编译期之外的结构缺口，
所以 `baseline_grants_test.go` 有子集断言。

### D35-d 接口收敛：gated 与 level 同源同快照

`Identity.TrustLevelSource` 的 `Grants` 由 `(level, earned, err)` 改为
`(level, earned, gated, err)`，删除 `BaselineGrantsFor(level int)`。

理由：旧形态下装载器拿等级**回查**一次「该扣什么」，两次读取之间运营改开关，
同一请求就会出现两个答案（D22 的同形）。改成同源回传后：

- 一次策略快照同时决定 level、earned、gated；
- 「谁是成员」（`level >= LevelMember`）的判据只在 `TrustLevels/resolver.go` 的
  `gatedPermissionsFor` 一处，identity 不复制 `LevelMember` 的数值（D18）；
- `trustGrantState` 增 `Gated` 字段，`deductBaselineGrants` 不再回查 source；
- 四条「不扣」原样保留：产品关闭 / 未解析 / bot / `user_permission_overrides` 的 `allow`。

`needsBaselineDeduction(gated, kind)` 同时是「要不要多读一次 allow 覆盖」的判据：
gated 为空（TL1+ / 全开）时零额外查询，与本刀之前逐字相同。

### D35-e 默认值（本刀唯一的行为变化）

`DefaultPolicy()` 显式给出 `NewUserAllowTopicCreate=true`、`NewUserAllowAttachmentUpload=false`，
与 options 推荐默认、前端 `restoreRecommended()` 三处一致（三处不一致 = 运营一键恢复后行为跳变）。

**升级影响**：默认安装升级后，新成员**可以**开新主题（此前不能），仍不能传附件。
这覆盖了 D34-a 的默认口径，是 YG 在本轮明确批准的方案 A——注册后第一帖发不出去是致命的增长问题，
而真正的刹车已经存在（`topic_cooldown_seconds=300`、`daily_topic_limit=3`、禁外链）。
要回到严格模式：把 `allow_topic_create` 置 `disabled`，无迁移、无重启依赖（走 options 缓存语义）。

### D35-f 读面与解释面

- 公开读面 `GET /api/v1/trust-levels` 新增 `baselinePermissions`（required，恒数组）；
- 后台读面 `GET /admin/trust-levels` 的 `baselinePermissions` 改为读配置（原读常量），与公开面同源同值；
- 发帖页三分支：只有「缺 `topic.create` + `baselinePermissions` 含该键 + `viewer.level === 0`」
  三条同时成立才解释「新成员暂不能开新主题」并给出解锁条件与进度；其余缺权限保持通用文案；
  读面 404/失败一律降级为通用文案，不弹错误、不阻塞 SSR；有权限时不发这次请求。

### D35-g 两个「说谎点」关闭

- 后台用户详情：`loadAdminUserAccess` 复用 `trustGateForUser`（与 `TrustLevelFor` 同一实现），
  在 `resolved && len(gated) > 0` 时从展示集里扣除 gated 键，**跳过 `overrides.Allow`**；
- `trust.new_user.forbid_attachments`：保留键位与库中值（避免迁移与归一化失败），
  在 `Options/types.go`、`TrustPolicy`、验收脚本三处标注 `Deprecated`，后台 UI 与 i18n 移除，
  新逻辑不读。它想表达的行为由 `allow_attachment_upload` 承接。

## 被否方案

| 方案 | 为什么否 |
| --- | --- |
| 把 TL0 放进 `trust.levels` 的 `tiers[]` | TL0 的语义来自 `trust.new_user.*` 七键 + 白名单，给它留位置就是第二份真相；且 `newcomer` id 已被 `config.go` 显式拒绝（D34 的裁决），改动会波及 `editable` 契约、合成档位与「档位 id 永不复用」 |
| 只加 `forbid_*` 键、接线死配置 | 极性反直觉、默认值会静默改变存量站点；且附件门已经有了真实实现（减法门），接线等于并存两套门 |
| 让运营直接改 `baselineGrants`（配置化白名单） | 白名单是安全边界，不是产品配置。放开它等于允许把 `post.create` 配进去，直接踩 D35-c 的死锁 |
| 保留 `BaselineGrantsFor`、只让实现读新开关 | 装载器仍要拿等级回查一次，两个答案的窗口还在；接口收敛是一次性成本，不收敛是永久风险 |

## 与既有决策的关系

| 决策 | 本刀后 |
| --- | --- |
| D34-a（产品口径） | **默认值修订**：新成员可开主题，仍不可传附件；机制从代码常量改为可配置 |
| D34-b（减法门机制） | 保留：仍是装载期扣除、仍只有一处合并点、四条不扣不变 |
| D17（默认 `earnable = ∅`） | 不变。两个新开关不是 earnable，不改变「等级不授予任何键」的默认 |
| D24（earnable 白名单封闭） | 不变。可门控白名单与 earnable 白名单是两张表，方向相反 |
| D9（关闭语义） | 不变。`features.trust_levels` 关闭 ⇒ 未解析 ⇒ 不做减法 ⇒ 七键全在 |
| D1（`GrantSource` 解释面） | 本刀**未**接线 `GrantSource`；解释走公开读面的 `baselinePermissions` + `viewer`，比逐请求派生来源更便宜 |

## 未覆盖 / 已知缺口

1. **L5 / L8 两条装载路径仍不合并 earned**（既有缺口，本刀未动）：CLI 无 `WithTrustLevelSource`，
   事务路径不合并 earned。表现为 fail-open（TL0 多键），不挡人。
2. **父→子继承缺口（residual 3）不变**：事务装载不做父→子展开。
3. **DB 集成测试需在隔离库环境跑**：`TestAdminUserDetailDeductsGatedBaselinePermissions`
   与 `TestTrustGate*` 依赖 `SFORUM_TEST_DATABASE_URL`，裸 `go test` 会 SKIP。
4. **浏览器 QA 未做**：发帖页新人卡与后台新人 tab 的窄屏几何未实测，只有挂载测试覆盖渲染结果。

## 证据

- 门控派生：`apps/api/app/Models/TrustLevels/policy.go`（`GatedPermissions`）、
  `baseline_grants.go`（白名单 + 子集注释）
- 装载扣减：`apps/api/app/Models/Identity/trust_level_grants.go`、
  `postgres_store_roles.go`（`applyTrustLevel` / `loadAdminUserAccess` / `withoutGatedPermissions`）、
  `actor_postgres_tx.go`
- 装配：`apps/api/bootstrap/trust_levels_wiring.go`
- 读面：`apps/api/app/Http/Controllers/TrustLevels/{payload,dto,controller}.go`、
  `contracts/openapi/{schemas,paths}/trust_levels.yaml`
- 前端：`apps/web/app/components/admin/settings/site/tabs/SFAdminSiteNewcomersTab.vue`、
  `apps/web/app/components/forum/SFTopicComposerPage.vue`、
  `apps/web/app/components/forum/SFTopicComposerPermissionNotice.vue`、
  `apps/web/app/composables/profile/useTrustLevel.ts`
- 验证：`./scripts/test-api-isolated.sh ./app/Models/Identity/ -run 'TestAdminUserDetailDeductsGatedBaselinePermissions|TestTrustGate|TestWithoutGatedPermissions' -count=1`
  → `ok .../app/Models/Identity`
