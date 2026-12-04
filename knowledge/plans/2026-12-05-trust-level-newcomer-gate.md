# 2026-12-05 信任等级：新人基线门可配置化（D35）

Status: **done**（2026-12-05 实施并验证）
裁决：`../decisions/2026-12-05-trust-level-newcomer-gate.md`
模块：`../modules/trust-levels.md`（D35 增量）

## 触发

用户提问：「现在的信任等级是不是设计有问题？刚注册的用户无法发帖，并且没办法控制刚注册用户的权限。」

核实结论：**不是 bug，是 D34 的产品口径**；缺陷在**控制面**（门控键表是代码常量、TL0 被排除在
`trust.levels` 之外、后台无入口）与**解释面**（`GrantSource` 零生产调用，发帖页只有通用文案）。
另有两条说谎点：`trust.new_user.forbid_attachments` 是死配置；后台用户详情不反映装载期扣减。

## 目标

1. 运营能在后台一处开关「新成员可以开新主题 / 可以传附件」，保存即生效。
2. 新成员被拦时看得到原因、解锁条件与进度。
3. 后台用户详情与真实裁决一致。
4. 死配置退场。
5. 全仓门禁全绿。

## 实施项

| # | 项 | 落点 |
| --- | --- | --- |
| 1 | 两个 allow 极性 option 键（topic 默认 enabled / attachment 默认 disabled） | `Options/types.go`、`community_policy_options.go`、`service_normalize.go` |
| 2 | `TrustPolicy` 增两字段（同一次 `loadMap`，零额外查询） | `Options/community_policy_options.go` |
| 3 | `Policy.GatedPermissions()` 唯一派生点；`baselineGrants` 降为可门控白名单 | `TrustLevels/{policy,types,baseline_grants}.go` |
| 4 | `TrustLevelSource.Grants` 收敛为 `(level, earned, gated, err)`，删 `BaselineGrantsFor` | `Identity/trust_levels.go`、`trust_level_grants.go`、两个 loader |
| 5 | 装配把两开关灌进 Policy | `bootstrap/trust_levels_wiring.go` |
| 6 | 公开读面 `baselinePermissions`；后台读面改读配置 | `Http/Controllers/TrustLevels/{payload,dto,controller}.go`、`contracts/openapi/*/trust_levels.yaml` |
| 7 | 后台用户详情扣除 gated 键、跳过 allow 覆盖 | `Identity/postgres_store_roles.go`（`trustGateForUser`、`withoutGatedPermissions`） |
| 8 | 新人设置页两开关、删 `forbid_attachments` | `SFAdminSiteNewcomersTab.vue` |
| 9 | 发帖页三分支解释卡（新组件 `SFTopicComposerPermissionNotice.vue`） | `SFTopicComposerPage.vue`、`composables/profile/useTrustLevel.ts` |
| 10 | 等级页基线块：空则不渲染、非空给「新人设置」入口 | `SFAdminTrustLevelEarnableMatrix.vue`、`useTrustLevelEarnableMatrix.ts` |

## 验收矩阵

| ID | 断言 | 证据 |
| --- | --- | --- |
| A1 | 默认安装 `GatedPermissions() == ["attachment.upload"]` | `TrustLevels/baseline_grants_test.go` |
| A2 | 两开关全开 → `[]`（非 nil）；全关 → 两键且顺序固定 | 同上 |
| A3 | `post.create` 永不在门控集合（白名单子集断言） | 同上 |
| A4 | 四条不扣：关闭 / 未解析 / bot / allow 覆盖 | `Identity/trust_grant_state_test.go` |
| A5 | 双 loader 拿到同一 gated | `Identity` 包 DB 用例（隔离库） |
| A6 | 后台详情扣 gated、跳过 allow | `trust_gate_admin_detail_postgres_integration_test.go`（隔离库） |
| A7 | 公开读面恒数组、与 admin 同源 | `Http/Controllers/TrustLevels/controller_test.go` |
| A8 | options 目录/默认/归一化/恢复默认含两新键 | `Options/new_user_gate_options_test.go` |
| A9 | 前端三分支裁决（allowed / newcomer / denied）与 404 降级 | `tests/forum/topicComposerNewcomerGate.test.ts` |
| A10 | 新人设置页两开关、无 `forbid_attachments` | `tests/admin/settings/newcomerBaselineGates.test.ts` |
| A11 | 基线块空则不渲染、非空有入口 | `tests/admin/forum/trustLevelEarnableMatrix.test.ts` |
| A12 | i18n 两语言键集相等、无死键 | `tests/framework/i18nCatalog.test.ts`、`trustLevelI18nDeadKeys.test.ts` |

## 门禁证据（2026-12-05）

```
cd apps/api && go build ./...                                        → EXIT=0
cd apps/api && go test ./app/Models/TrustLevels/ ./app/Models/Identity/ \
    ./app/Models/Options/ ./app/Http/Controllers/TrustLevels/ -count=1 → 四包 ok
./scripts/test-api-isolated.sh ./app/Models/Identity/ \
    -run 'TestAdminUserDetailDeductsGatedBaselinePermissions|TestTrustGate|TestWithoutGatedPermissions' -count=1
                                                                      → ok .../app/Models/Identity 1.499s
ruby scripts/validate-openapi-refs.rb                                 → 3807 refs / 65 files OK
node tests/validate-architecture-boundaries.mjs                       → passed（2350 文件）
cd apps/web && bun run typecheck                                      → EXIT=0
cd apps/web && bun test                                               → 3584 pass / 1 skip / 0 fail
node tests/validate-v3-p0-catalogs.mjs                                → 436 routes / 432 UI / 99 rows OK
node tests/validate-public-page-surface-catalog.mjs                   → 38 pages / 44 host islands OK
./scripts/test-api-isolated.sh ./app/Models/Forum/ -run TestTrustGate -count=1 → ok（N-01/N-02/N-02b/N-03）
```

> `./scripts/test.sh --fast` 在本机跑不完（两轮均被 SIGKILL，疑似并行起 6 组 PG+Redis 容器
> 触发 OOM）。三条线分别单跑：static 全 PASS、API 受影响包 + 隔离库用例 ok、web 全量 3584 pass。
> 未做端到端运行时验证（浏览器里用真实新注册账号走一遍发帖）。

## 偏差登记

1. `TrustLevels/types.go` 也被改：`Policy` 结构体定义在那里，新字段只能加在定义处。
2. `applyTrustGrants` / 两个 adapter 去掉已无用的 `TrustLevelSource` 参数；`needsBaselineDeduction`
   改签名为 `(gated, kind)`，因此 `trust_levels_merge_test.go` 只改了调用签名。
3. 后台详情判据用 `len(gated) > 0` 而非字面 `level < 1`：等价，且避免 identity 复制 `LevelMember`。
4. 前端新增 `SFTopicComposerPermissionNotice.vue`：composer 916 → 1001 行触发架构棘轮 1000 行硬红线，
   按「extract before growing baseline」拆卡，composer 回落到 947 行。
5. `TestAdminUserDetailDeductsGatedBaselinePermissions` 首版红：fixture 是手写最小 schema，
   `permissions` 只有 2 行且 member 无 `role_permissions`，测试必须自己补前置数据（已修，隔离库转绿）。
6. **D34 验收门 N-02 被改写**：原 `TestTrustGateN02NewcomerCannotCreateTopic` 断言「TL0 不能开主题」，
   与 D35 默认（`allow_topic_create=enabled`）直接冲突，全仓门禁因此红。改为两条：
   `TestTrustGateN02NewcomerCanCreateTopicByDefault`（默认必须放行）+
   `TestTrustGateN02bNewcomerCannotCreateTopicWhenGateClosed`（关掉开关必须拒绝）。
   只留一条等于把回归当通过。
7. **新增组件需要稳定身份**：`SFTopicComposerPermissionNotice.vue` 触发 V3 目录门
   （`new or moved UI surface needs a reviewed stable identity mapping`）。已在
   `docs/extensions/v3/catalog-identities.json` 补
   `core.component.shared.sftopic_composer_permission_notice@1`（owner=public），
   重新生成 `docs/extensions/v3/catalogs/ui-surfaces.*` 与
   `apps/api/app/Support/ComponentCatalog/core_catalog_gen.go`。

## 未覆盖

- L5 / L8 loader 不合并 earned（既有缺口，本刀未动）。
- 父→子继承缺口（residual 3）不变。
- 浏览器 QA 未做：窄屏几何未实测。
