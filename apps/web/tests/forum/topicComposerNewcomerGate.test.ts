import { describe, expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { computed, defineComponent, h, ref, watch, type Component } from 'vue'
import {
  localizedTierName,
  resolveTopicCreateGate,
  type NewcomerGateSnapshot
} from '~/composables/profile/useTrustLevel'
import { compileSfcSource, compileVueSfc, flushPromises, mount } from '../helpers/vueSfc'
import { forumUserProfilePath } from '~/utils/forum/forumTaxonomy'

/**
 * 发帖页的三分支拒绝卡（D35 前端部分）。
 *
 * 挂载的是**真实 SFC**（async setup + Suspense），只有 Nuxt 自动导入与 UI 组件被替换成桩；
 * `resolveTopicCreateGate` / `localizedTierName` 注入的是真实实现，所以「新人门控 vs 通用文案」
 * 的分支判定由真实模型驱动，不是测试自己复述一遍 if。
 *
 * 四个必须钉住的行为：
 * 1. 有权限 → 表单照常渲染，不出现拒绝卡；
 * 2. 缺 `topic.create` + 公开读面 `baselinePermissions` 含该键 + `viewer.level === 0` → 解释卡片；
 * 3. 其它缺权限 → 通用文案（不能凭空说「你是新人」）；
 * 4. 读面 404 / 失败（快照为 null）→ 通用文案，不抛错、不弹窗。
 */
const zhCN = JSON.parse(
  readFileSync(new URL('../../i18n/locales/zh-CN.json', import.meta.url), 'utf8')
) as Record<string, unknown>

function lookup(path: string): unknown {
  return path.split('.').reduce<unknown>(
    (node, key) => (node && typeof node === 'object' ? (node as Record<string, unknown>)[key] : undefined),
    zhCN
  )
}

function t(key: string, params: Record<string, unknown> = {}) {
  const template = lookup(key)
  if (typeof template !== 'string') throw new Error(`missing locale key: ${key}`)
  return template.replace(/\{(\w+)\}/g, (_match, name: string) => String(params[name] ?? `{${name}}`))
}

const limits = {
  topicTitleMinRunes: 0,
  topicTitleMaxRunes: 120,
  topicContentMinRunes: 0,
  topicContentMaxRunes: 50000,
  tagMinPerTopic: 0,
  tagMaxPerTopic: 5,
  defaultCategorySlug: '',
  tagCreationMode: 'open',
  mentionsEnabled: true
}

let canCreateTopic = false
let gateSnapshot: NewcomerGateSnapshot | null = null

function stubComponent(name: string) {
  return defineComponent({
    name,
    inheritAttrs: false,
    setup: (_, { slots }) => () => h('div', { 'data-stub': name }, slots.default?.())
  })
}

const NuxtLinkStub = defineComponent({
  name: 'NuxtLink',
  props: { to: { type: [String, Object], default: '' } },
  setup(props, { slots }) {
    return () => h('a', { href: typeof props.to === 'string' ? props.to : '', 'data-testid': 'nuxt-link' }, slots.default?.())
  }
})

const SFEmptyStateStub = defineComponent({
  name: 'SFEmptyState',
  props: { title: { type: String, default: '' }, description: { type: String, default: '' }, iconLabel: { type: String, default: '' } },
  setup(props) {
    return () => h('div', { 'data-sf-empty-state': '' }, [props.title, props.description])
  }
})

const composerPagePath = fileURLToPath(
  new URL('../../app/components/forum/SFTopicComposerPage.vue', import.meta.url)
)

/** 解释卡已抽成独立组件（发帖页有 1000 行硬上限）：这里挂真实实现，不复制它的模板。 */
const noticePath = fileURLToPath(
  new URL('../../app/components/forum/SFTopicComposerPermissionNotice.vue', import.meta.url)
)
const SFTopicComposerPermissionNotice = await compileVueSfc(noticePath, 'sf-topic-composer-permission-notice', {
  computed,
  useI18n: () => ({ t, locale: ref('zh-CN') }),
  localizedTierName
})

const SFTopicComposerPage = await compileVueSfc(composerPagePath, 'sf-topic-composer-page-gate', {
  ref,
  computed,
  watch,
  onMounted: (hook: () => void) => hook(),
  onBeforeUnmount: () => undefined,
  useI18n: () => ({ t, locale: ref('zh-CN') }),
  useLocalePath: () => (path: string) => path,
  useWebOptions: () => ({ seoSettings: computed(() => ({ topicUrlMode: 'id' })) }),
  useToast: () => ({ add: () => undefined }),
  useState: <T>(_key: string, init: () => T) => ref(init()),
  navigateTo: async () => undefined,
  apiErrorMessage: () => '',
  apiErrorFields: () => ({}),
  useAsyncData: async (_key: string, fn: () => Promise<unknown>) => ({
    data: ref(await fn()),
    pending: ref(false)
  }),
  useSForumSeo: () => undefined,
  userDisplayName: () => 'alice',
  FORUM_PERMISSIONS: { topicCreate: 'topic.create' },
  usePermissions: () => ({ can: () => canCreateTopic }),
  useAuthSession: () => ({ user: ref({ id: 1, username: 'alice' }) }),
  forumUserProfilePath,
  useForumContentLimits: () => ({
    limits: ref(limits),
    runeLength: (value: string) => value.length,
    validateTopicTitle: () => '',
    validateTopicBody: () => '',
    validateTagCount: () => ''
  }),
  useForumCooldownError: () => ({
    active: ref(false),
    message: ref(''),
    capture: () => false
  }),
  useForumApi: () => ({
    listCategoryGroups: async () => [],
    listTags: async () => [],
    listComposerToolbarActions: async () => [],
    applyComposerToolbarAction: async () => undefined,
    createTopic: async () => ({ id: 42, slug: 'topic-42', status: 'active' })
  }),
  usePostRiskVerification: () => ({
    enabled: ref(false),
    widget: ref(null),
    fieldMessage: ref(''),
    widgetSettings: { type: 'checkbox', auto: 'off', display: 'standard', hideLogo: true, hideFooter: true, workers: 2, minDuration: 500 },
    challengeUrl: '',
    configuration: '',
    language: 'zh-CN',
    handleVerified: () => undefined,
    handleStateChange: () => undefined,
    reset: () => undefined,
    field: () => ({}),
    capture: () => false,
    settle: () => undefined
  }),
  usePublicSidebarDrawer: () => ({ closeDrawer: () => undefined }),
  // 门控读面：404 / 失败在 composable 内部收敛成 null，这里直接喂收敛后的快照。
  useNewcomerGate: () => ({ gateSnapshot: ref(gateSnapshot) }),
  resolveTopicCreateGate,
  SFTopicComposerPermissionNotice,
  forumContentFromEditorPayload: (payload: { markdown?: string }) => ({
    rawContent: payload.markdown ?? '',
    sourceFormat: 'markdown'
  }),
  forumTopicPath: () => '/t/42',
  isForumTagSlug: () => true,
  sforumDocumentPublishIssue: () => '',
  sforumPublishFailureKey: () => 'errors.unknown',
  onBeforeRouteLeave: () => undefined,
  SFTopicComposerRightRail: stubComponent('SFTopicComposerRightRail'),
  SFTopicComposerLeftRail: stubComponent('SFTopicComposerLeftRail'),
  SFTagInput: stubComponent('SFTagInput'),
  SFHomeNavigation: stubComponent('SFHomeNavigation'),
  SFCategorySelect: stubComponent('SFCategorySelect'),
  SFResponsivePublicSidebar: stubComponent('SFResponsivePublicSidebar'),
  SFPublicMobileUserMenu: stubComponent('SFPublicMobileUserMenu'),
  SFPublicMobileRightDrawerHeader: stubComponent('SFPublicMobileRightDrawerHeader')
})

const ComposerHarness = await compileSfcSource(
  '<script setup lang="ts">\nconst harnessReady = true\n</script><template><Suspense><Page /></Suspense></template>',
  'composer-gate-harness',
  {},
  'composer-gate-harness.vue'
)

async function mountComposer(options: {
  canCreate: boolean
  snapshot?: NewcomerGateSnapshot | null
}) {
  canCreateTopic = options.canCreate
  gateSnapshot = options.snapshot ?? null
  const wrapper = mount(ComposerHarness as Component, {
    global: {
      components: {
        Page: SFTopicComposerPage as Component,
        LazySFEditor: stubComponent('LazySFEditor'),
        SFInput: stubComponent('SFInput'),
        SFButton: stubComponent('SFButton'),
        SFCard: stubComponent('SFCard'),
        SFAlert: stubComponent('SFAlert'),
        SFEmptyState: SFEmptyStateStub,
        SFRegionOutlet: stubComponent('SFRegionOutlet'),
        SFAvatar: stubComponent('SFAvatar'),
        UIcon: stubComponent('UIcon'),
        NuxtLink: NuxtLinkStub,
        ClientOnly: stubComponent('ClientOnly'),
        'altcha-widget': stubComponent('altcha-widget')
      }
    }
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

const GATED_SNAPSHOT: NewcomerGateSnapshot = {
  baselinePermissions: ['topic.create', 'attachment.upload'],
  viewer: {
    level: 0,
    levelSlug: 'newcomer',
    nextLevel: 1,
    bottleneck: { metric: 'days_visited', current: 1, threshold: 3 },
    conditions: [
      { satisfied: true, text: { zh: '已访问 1 天', en: 'Visited 1 day' } },
      { satisfied: false, text: { zh: '还需访问 2 天', en: '2 more days needed' } }
    ]
  },
  newUserDays: 7
}

describe('发帖页拒绝卡三分支（D35）', () => {
  test('有权限：渲染表单，不渲染任何拒绝卡', async () => {
    const wrapper = await mountComposer({ canCreate: true, snapshot: GATED_SNAPSHOT })
    expect(wrapper.find('form').exists()).toBe(true)
    expect(wrapper.find('[data-sf-composer-gate]').exists()).toBe(false)
    expect(wrapper.find('[data-sf-empty-state]').exists()).toBe(false)
    wrapper.unmount()
  })

  test('新人门控：解释「暂不能开新主题」+ 下一档 + 条件/进度 + 本人等级卡入口', async () => {
    const wrapper = await mountComposer({ canCreate: false, snapshot: GATED_SNAPSHOT })
    const gate = wrapper.find('[data-sf-composer-gate="newcomer"]')
    expect(gate.exists()).toBe(true)
    expect(gate.text()).toContain(t('composer.permissionDenied.newcomerTitle'))
    // 下一档名字来自阶梯（目录不可用时是内置兜底名），不是前端写死的「TL1」。
    expect(gate.text()).toContain(t('composer.permissionDenied.newcomerDescription', { next: t('profile.trustLevel.name.member') }))
    // 条件句是服务端双语文本，按当前语言取；满足与否都有可读状态词。
    const conditions = gate.find('[data-sf-composer-gate-conditions]')
    expect(conditions.exists()).toBe(true)
    expect(conditions.text()).toContain('已访问 1 天')
    expect(conditions.text()).toContain(t('composer.permissionDenied.conditionMet'))
    expect(conditions.text()).toContain('还需访问 2 天')
    expect(conditions.text()).toContain(t('composer.permissionDenied.conditionPending'))
    // 有 conditions 时不重复渲染瓶颈进度行（两者说的是同一件事）。
    expect(gate.find('[data-sf-composer-gate-progress]').exists()).toBe(false)
    // 新人期天数来自同一响应：有值才说明，0/缺失不编造。
    expect(gate.text()).toContain(t('composer.permissionDenied.newUserWindow', { days: 7 }))
    expect(gate.find('[data-sf-composer-gate-link]').attributes('href')).toBe('/u/alice')
    wrapper.unmount()
  })

  test('新人门控但只有瓶颈指标：渲染「当前 / 阈值」进度行', async () => {
    const wrapper = await mountComposer({
      canCreate: false,
      snapshot: {
        baselinePermissions: ['topic.create'],
        viewer: { level: 0, levelSlug: 'newcomer', nextLevel: 1, bottleneck: { metric: 'comment_count', current: 2, threshold: 5 } },
        newUserDays: 0
      }
    })
    const progress = wrapper.find('[data-sf-composer-gate-progress]')
    expect(progress.exists()).toBe(true)
    expect(progress.text()).toContain(t('composer.permissionDenied.progress', {
      metric: t('profile.trustLevel.metric.commentCount'),
      current: 2,
      threshold: 5
    }))
    // newUserDays = 0 → 不渲染新人期句子。
    expect(wrapper.find('[data-sf-composer-gate="newcomer"]').text())
      .not.toContain(t('composer.permissionDenied.newUserWindow', { days: 0 }))
    wrapper.unmount()
  })

  test('其它缺权限：保留通用文案，不说「你是新人」', async () => {
    const wrapper = await mountComposer({
      canCreate: false,
      snapshot: { baselinePermissions: [], viewer: { level: 0, levelSlug: 'newcomer' }, newUserDays: 7 }
    })
    expect(wrapper.find('[data-sf-composer-gate]').exists()).toBe(false)
    const empty = wrapper.find('[data-sf-empty-state]')
    expect(empty.exists()).toBe(true)
    expect(empty.text()).toContain(t('composer.permissionDenied.title'))
    expect(empty.text()).toContain(t('composer.permissionDenied.description'))
    wrapper.unmount()
  })

  test('读面 404 / 失败（快照 null）：降级为通用文案，不抛错', async () => {
    const wrapper = await mountComposer({ canCreate: false, snapshot: null })
    expect(wrapper.find('[data-sf-composer-gate]').exists()).toBe(false)
    expect(wrapper.find('[data-sf-empty-state]').text()).toContain(t('composer.permissionDenied.title'))
    wrapper.unmount()
  })

  test('有 topic.create 的基线门（老用户）不冒充新人：viewer.level > 0 走通用文案', async () => {
    const wrapper = await mountComposer({
      canCreate: false,
      snapshot: {
        baselinePermissions: ['topic.create'],
        viewer: { level: 1, levelSlug: 'member', nextLevel: 2 },
        newUserDays: 7
      }
    })
    expect(wrapper.find('[data-sf-composer-gate]').exists()).toBe(false)
    expect(wrapper.find('[data-sf-empty-state]').exists()).toBe(true)
    wrapper.unmount()
  })
})
