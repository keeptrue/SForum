# Decision: 文档 CSP 允许同源 `blob:` Worker，满足宿主 ALTCHA

Date: 2026-12-10
Status: accepted

## Context

公开文档由 `publicPageHostBaselinePolicy()` 统一下发，登录、注册、密码恢复与
发帖风控都使用同源捆绑的 `altcha@3.5.0`。ALTCHA 的 ESM 制品通过
`URL.createObjectURL(blob)` 创建 PoW Worker，构造失败时才回退到 `data:` URL。
此前基线与 `2026-11-18-public-document-csp-host-compatible.md` 把
`worker-src` 固定为恰好 `'self'`，真实 Chrome 会以 `worker-src` 拦截该 Worker。
结果是 widget 进入 `error`、拿不到验证 payload；浏览器表单仍可提交，API 随后
以 422 权威拒绝，表面看起来像“登录接口故障”。

默认文档 CSP 门禁只覆盖 `/`，没有触发人机验证交互；已有单元测试反而把
`worker-src 'self'` 固定为预期，因此没有提前发现宿主依赖与策略的冲突。

## Decision

宿主文档基线改为：

```text
worker-src 'self' blob:
```

- `blob:` 只放行由同源脚本创建的 object URL Worker，不新增网络可执行来源。
- 不加 `data:`、远程 Worker 源或 `'unsafe-eval'`。Chrome 实测 `'self' blob:` 已能
  完成 PBKDF2 解题，无需 ALTCHA 的 `data:` 回退。
- `script-src` 仍恰好 `'self'`（Nuxt 内联脚本继续走 per-request nonce），
  `style-src` 与图片策略不变。
- `strictPublicPagePolicySource()` 对扩展可执行指令的限制不变：扩展不能声明
  `worker-src blob:`、`data:` 或远程源；这是宿主为自身捆绑依赖提供的基线能力，
  不是扩展可自行主张的权限。
- `PublicFrontendDocumentPolicy.digest` 随基线正常变化，已有缓存键随 digest
  失效，无数据迁移。

## Verification

`tests/browser-altcha-csp.mjs` 使用仓库安装的 ALTCHA ESM 制品与真实 Chrome：

1. `worker-src 'self'` 夹具必须捕获 `worker-src` / `blob:` 违规并进入 `error`；
2. `worker-src 'self' blob:` 夹具必须完成 PBKDF2/SHA-256 解题并进入 `verified`；
3. 提供专用测试账号与环境变量时，真实登录先在没有验证 payload 时返回 422，
   再由 widget 解题并携带 payload 登录，断言 200 与 session 200。

该门禁接入 `scripts/test.sh` static 线，不依赖线上服务；真实登录模式显式要求
凭据，不自动创建账号或修改运营数据。它证明浏览器 Worker/CSP 链路，不替代
API 的 ALTCHA 签名、场景绑定与重放测试。

## Consequences

- 公开页上宿主自带的 ALTCHA 不再被自身 CSP 阻断，登录、注册、密码恢复和
  发帖风控共享同一修复。
- 任何能在同源页面执行脚本的主体仍可创建 Blob Worker；CSP 不是 Worker 内容
  的代码审计边界。Worker 代码来源仍由同源脚本与既有 `script-src` 约束。
- 将来升级 ALTCHA 或 Nuxt 时必须重跑浏览器门禁；若 Worker 来源发生变化，
  不能无审查地追加 `data:` 或远程源。
