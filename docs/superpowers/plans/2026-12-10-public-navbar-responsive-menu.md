# 公开页页头响应式菜单修复计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复公开页在 `<= 980px` 时移动端菜单按钮与桌面导航样式同时生效的混显问题，同时保留移动端打开左侧导航所需的汉堡按钮。

**Architecture:** `SFNavbar` 继续拥有页头响应式编排；通过提高父组件在移动断点中的选择器优先级，确保桌面导航根节点的 `display: flex` 不再反盖移动断点的 `display: none`。不修改主题 artifact、API、登录态或导航数据。

**Tech Stack:** Vue 3 SFC scoped CSS、Nuxt 4、Bun、真实 Chrome/Chromium CDP 浏览器验收。

**Spec:** 本文件“诊断与验收标准”部分；来源为用户提供的 `www.dalao.me` 登录后页头截图与 2026-12-10 正式站复现。

## Global Constraints

- 默认保留 `<= 980px` 的移动端汉堡按钮；它是左侧抽屉的唯一页头入口。
- 不把菜单可见性绑定到登录态；API policy 与前端权限逻辑保持不变。
- 不修改 `extensions/builtin/themes/**` 的不可变发布产物来规避问题。
- 不引入新依赖；沿用仓库现有 Chrome/Chromium CDP 浏览器门禁。
- 不触碰当前工作树中与页头无关的备份、CSP 等未提交修改。

## 诊断与验收标准

### 已确认原因

1. `.navbar__mobile-shell-button` 在模板中无条件渲染，见 `apps/web/app/components/SFNavbar.vue:175-183`。
2. 它默认 `display: none`，在 `@media (max-width: 980px)` 中改为 `display: grid`，见 `apps/web/app/components/SFNavbar.vue:740-752`、`:887-890`。
3. 用户截图标注视口为 `400 x 874`，因此命中移动断点，汉堡按钮出现是现行设计，不是正式部署或登录态新增的条件渲染。
4. 真正异常是 `.navbar__desktop-nav` 在移动断点应隐藏，但子组件 `SFPublicNavigationLinks.vue:119-122` 的 `.sf-public-navigation-links { display: flex }` 与父组件 scoped 规则 specificity 相同且加载更晚，导致计算样式仍为 `flex`。
5. 正式站实时 DOM 验证：在 `980px` 视口移除 `sf-public-navigation-links` 类后，桌面导航立即变为 `display: none`；恢复类后重新变为 `flex`。这确认了样式优先级反盖。
6. `981px` 与 `1440px` 下汉堡按钮和底部导航均为 `display: none`。`v3.1.5` 已包含相同断点规则，当前 `HEAD` 与 `v3.2.1` 的 `SFNavbar.vue` 无差异，因此不是本次发布回归。

### 验收标准

- `980px` 与 `400px`：汉堡按钮可见；桌面导航根节点 `display: none`；底部导航可见；无异常空白导航带。
- `981px` 与 `1440px`：汉堡按钮不可见；桌面导航可见；底部导航不可见。
- 登录态与访客态均遵循同一断点契约；登录态只改变右侧头像/用户菜单。
- 公开页仍恰好一个全局 navbar 和一个全局 footer。
- 无横向溢出、无 console error、无 hydration 告警。
- 现有 navbar 契约测试继续通过。

## Review Focus

- 父组件 `:deep()` 编译后的 specificity 必须高于子组件根规则，否则修复无效。
- 不能仅添加源码字符串测试；必须用真实浏览器在 `980/981px` 边界证明计算样式。
- bare/错误页可能没有 navbar，浏览器断言必须按实际 chrome 存在性跳过。
- 移动端汉堡按钮不能被误删，否则页面左侧导航失去入口。
- 主题样式可能稍后加载，验收必须等待样式稳定后再读取 computed style。

---

### Task 1: 修复移动断点的桌面导航隐藏规则

**Files:**
- Modify: `apps/web/app/components/SFNavbar.vue:825-831`
- Test: `tests/browser-public-390x844.mjs`

**Interfaces:**
- Consumes: 现有 `.navbar__desktop-nav` 根节点与 `SFPublicNavigationLinks` 的 `sf-public-navigation-links` 类。
- Produces: `<= 980px` 时桌面导航根节点稳定为 `display: none`，不改变组件结构或导航数据。

- [ ] **Step 1: 在真实浏览器基线中记录失败**

运行现有公开页浏览器脚本，分别使用 `SFORUM_VIEWPORT_WIDTH=980` 与 `981`，确认 `980px` 时 `.navbar__desktop-nav` 当前错误地为 `flex`，而 `981px` 为正常桌面布局。

- [ ] **Step 2: 增加浏览器回归断言**

在 `tests/browser-public-390x844.mjs` 的 measure/assert 流程中，对存在 navbar 的路径增加：

- `innerWidth <= 980`：`.navbar__mobile-shell-button` 可见、`.navbar__desktop-nav` 不可见、`.sf-public-mobile-bottom-nav` 可见。
- `innerWidth > 980`：`.navbar__mobile-shell-button` 不可见、`.navbar__desktop-nav` 可见、`.sf-public-mobile-bottom-nav` 不可见。
- 无 navbar 的 bare 路径跳过这组断言。
- 等待页面完成水合和样式加载后再测量，避免把未稳定页面误判为通过。

- [ ] **Step 3: 运行新增断言并确认失败**

Run: `SFORUM_PUBLIC_PATHS=/ SFORUM_BARE_PATHS= SFORUM_VIEWPORT_WIDTH=980 SFORUM_VIEWPORT_HEIGHT=844 node tests/browser-public-390x844.mjs`

Expected: FAIL，明确指出 `.navbar__desktop-nav` 在 `980px` 仍为 `flex`。

- [ ] **Step 4: 提高父组件移动断点规则优先级**

在 `SFNavbar.vue` 的 `@media (max-width: 980px)` 中，为桌面导航增加独立规则：

```css
.navbar__inner :deep(.navbar__desktop-nav) {
  display: none;
}
```

保留原分组规则中的 `.navbar__desktop-nav` 或按等价方式整理，确保普通桌面断点行为不变。

- [ ] **Step 5: 运行边界浏览器验收**

分别运行：

```bash
SFORUM_PUBLIC_PATHS=/ SFORUM_BARE_PATHS= SFORUM_VIEWPORT_WIDTH=980 SFORUM_VIEWPORT_HEIGHT=844 node tests/browser-public-390x844.mjs
SFORUM_PUBLIC_PATHS=/ SFORUM_BARE_PATHS= SFORUM_VIEWPORT_WIDTH=981 SFORUM_VIEWPORT_HEIGHT=844 node tests/browser-public-390x844.mjs
SFORUM_PUBLIC_PATHS=/ SFORUM_BARE_PATHS= SFORUM_VIEWPORT_WIDTH=400 SFORUM_VIEWPORT_HEIGHT=844 node tests/browser-public-390x844.mjs
```

Expected: 全部 PASS；`980/400px` 桌面导航隐藏，`981px` 桌面导航显示。

- [ ] **Step 6: 运行聚焦测试与前端门禁**

```bash
cd apps/web && bun test tests/navigation/publicMobileNavbar.test.ts tests/themes/defaultThemeNavbar.test.ts
cd apps/web && bun run typecheck
cd apps/web && bun test
```

Expected: 全部 PASS。共享 public chrome 变更按仓库规则运行完整 web suite。

- [ ] **Step 7: 更新知识模块并提交**

在 `knowledge/modules/frontend.md` 的响应式公开导航段落补充：父组件移动断点必须覆盖子组件根 `display` 规则，并以 `980/981px` 浏览器证据为验收。

仅提交本任务涉及的 `SFNavbar.vue`、浏览器脚本与模块笔记，不夹带当前工作树其他修改。
