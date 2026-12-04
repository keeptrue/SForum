import { describe, expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { computed, defineComponent, h, reactive, ref, watch } from 'vue'
import {
  adminOptionMap
} from '~/composables/admin/settings/useAdminOptionTab'
import { enabledOptionValue, normalizeEnabledOption, type AdminWebOption, type WebOption } from '~/composables/useWebOptions'
import { compileVueSfc, flushPromises, mount } from '../../helpers/vueSfc'

/**
 * 新人设置页的 TL0 基线门（D35 前端部分）。
 *
 * 两件事必须由**渲染 + 保存载荷**证明，不能只靠源码字符串：
 * 1. 两个开关写的是新键 `trust.new_user.allow_topic_create` /
 *    `trust.new_user.allow_attachment_upload`，语义是「允许」；
 * 2. 死配置 `trust.new_user.forbid_attachments` 既不读也不写 —— 读到旧值不得影响表单，
 *    保存时不得再发出去（后端已退场，发出去就是一条幽灵配置）。
 *
 * 文案取自真实 zh-CN locale：键缺失直接抛错，而不是悄悄用键名兜底。
 */
const messages = JSON.parse(
  readFileSync(new URL('../../../i18n/locales/zh-CN.json', import.meta.url), 'utf8')
) as Record<string, unknown>

function lookup(path: string): unknown {
  return path.split('.').reduce<unknown>(
    (node, key) => (node && typeof node === 'object' ? (node as Record<string, unknown>)[key] : undefined),
    messages
  )
}

function t(key: string, params: Record<string, unknown> = {}) {
  const template = lookup(key)
  if (typeof template !== 'string') throw new Error(`missing locale key: ${key}`)
  return template.replace(/\{(\w+)\}/g, (_match, name: string) => String(params[name] ?? `{${name}}`))
}

const option = (name: string, value: string): AdminWebOption => ({
  name,
  value,
  public: false,
  secret: false,
  secretSet: false
})

const UCardStub = {
  name: 'UCard',
  props: { ui: { type: Object, default: () => ({}) } },
  template: '<div class="u-card"><slot name="header" /><slot /><slot name="footer" /></div>'
}
const UBadgeStub = { name: 'UBadge', template: '<span class="u-badge"><slot /></span>' }
const UAlertStub = {
  name: 'UAlert',
  props: { title: { type: String, default: '' }, description: { type: String, default: '' } },
  template: '<div class="u-alert">{{ title }}<slot /></div>'
}
const UButtonStub = {
  name: 'UButton',
  props: { type: { type: String, default: 'button' } },
  template: '<button :type="type" v-bind="$attrs"><slot /></button>'
}
const UFormFieldStub = {
  name: 'UFormField',
  props: { label: { type: String, default: '' }, description: { type: String, default: '' }, name: { type: String, default: '' } },
  template: '<label class="u-form-field" :data-name="name"><span class="u-form-field__label">{{ label }}</span><slot /></label>'
}
const UInputStub = {
  name: 'UInput',
  props: { modelValue: { type: [String, Number], default: '' } },
  emits: ['update:modelValue'],
  template: '<input class="u-input" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
}

/** 页脚只承担「提交表单 / 重置」两个入口：保住真实表单语义，不复制布局。 */
const SFAdminFormFooterStub = defineComponent({
  name: 'SFAdminFormFooter',
  props: {
    saving: { type: Boolean, default: false },
    showUnsavedAlert: { type: Boolean, default: false },
    submitText: { type: String, default: '' }
  },
  emits: ['submit', 'reset'],
  setup(_props, { emit }) {
    return () => h('div', { class: 'sf-admin-form-footer' }, [
      h('button', { type: 'submit', 'data-testid': 'save' }, 'save'),
      h('button', { type: 'button', 'data-testid': 'reset', onClick: () => emit('reset') }, 'reset')
    ])
  }
})

let savedPayload: WebOption[] = []

const tabPath = fileURLToPath(
  new URL('../../../app/components/admin/settings/site/tabs/SFAdminSiteNewcomersTab.vue', import.meta.url)
)

const SFAdminSiteNewcomersTab = await compileVueSfc(tabPath, 'sf-admin-site-newcomers-tab', {
  reactive,
  computed,
  watch,
  useI18n: () => ({ t, locale: ref('zh-CN') }),
  useToast: () => ({ add: () => undefined }),
  // 传输层边界：这里收下的就是真实 saveMany 的入参。
  useAdminOptionTab: (emitSaved: (items: AdminWebOption[]) => void) => ({
    saveOptions: async (items: WebOption[]) => {
      savedPayload = items
      emitSaved(items as AdminWebOption[])
    }
  }),
  // 外壳（saving → save → toast）不属于本 tab 的契约：直接执行 prepare/save。
  useSettingsSection: () => ({
    saving: ref(false),
    runSave: async (options: { prepare?: () => void | Promise<void>, save: () => void | Promise<void> }) => {
      await options.prepare?.()
      await options.save()
      return true
    },
    runRestore: (options: { apply: () => void }) => options.apply()
  }),
  adminOptionMap,
  enabledOptionValue,
  normalizeEnabledOption,
  SFAdminFormFooter: SFAdminFormFooterStub
})

function mountTab(items: AdminWebOption[] = []) {
  savedPayload = []
  return mount(SFAdminSiteNewcomersTab, {
    props: { items },
    global: {
      components: {
        UCard: UCardStub,
        UBadge: UBadgeStub,
        UAlert: UAlertStub,
        UButton: UButtonStub,
        UFormField: UFormFieldStub,
        UInput: UInputStub
      }
    }
  })
}

function checkboxByLabel(wrapper: ReturnType<typeof mountTab>, label: string) {
  const match = wrapper.findAll('label').find(node => node.text().includes(label))
  if (!match) throw new Error(`missing switch: ${label}`)
  return match.find('input[type="checkbox"]')
}

async function save(wrapper: ReturnType<typeof mountTab>) {
  await wrapper.find('form').trigger('submit')
  await flushPromises()
  return new Map(savedPayload.map(item => [item.name, item.value]))
}

describe('新人设置页的 TL0 基线门（D35）', () => {
  test('渲染两个「允许」开关，且不再有「禁止新人附件」', () => {
    const wrapper = mountTab()
    expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(3)
    expect(wrapper.text()).toContain(t('admin.settings.newcomers.allowTopicCreate'))
    expect(wrapper.text()).toContain(t('admin.settings.newcomers.allowTopicCreateHint'))
    expect(wrapper.text()).toContain(t('admin.settings.newcomers.allowAttachmentUpload'))
    expect(wrapper.text()).toContain(t('admin.settings.newcomers.allowAttachmentUploadHint'))
    // 死配置的文案与开关一起退场：留着就是在告诉运营「这里能配」。
    expect(wrapper.text()).not.toContain('禁止新人附件')
    wrapper.unmount()
  })

  test('默认值与后端推荐默认一致：开主题允许、传附件禁止', async () => {
    const wrapper = mountTab()
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowTopicCreate')).element as HTMLInputElement).checked)
      .toBe(true)
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowAttachmentUpload')).element as HTMLInputElement).checked)
      .toBe(false)

    const payload = await save(wrapper)
    expect(payload.get('trust.new_user.allow_topic_create')).toBe(enabledOptionValue(true))
    expect(payload.get('trust.new_user.allow_attachment_upload')).toBe(enabledOptionValue(false))
    wrapper.unmount()
  })

  test('读配置：两个新键的 enabled/disabled 决定勾选状态', () => {
    const wrapper = mountTab([
      option('trust.new_user.allow_topic_create', 'disabled'),
      option('trust.new_user.allow_attachment_upload', 'enabled')
    ])
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowTopicCreate')).element as HTMLInputElement).checked)
      .toBe(false)
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowAttachmentUpload')).element as HTMLInputElement).checked)
      .toBe(true)
    wrapper.unmount()
  })

  test('旧键 forbid_attachments 既不读也不写', async () => {
    // 旧值故意写成与推荐默认相反的 enabled：如果它还被读取，附件开关会被点亮。
    const wrapper = mountTab([option('trust.new_user.forbid_attachments', 'enabled')])
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowAttachmentUpload')).element as HTMLInputElement).checked)
      .toBe(false)

    const payload = await save(wrapper)
    expect(payload.has('trust.new_user.forbid_attachments')).toBe(false)
    // 写出去的键集合必须恰好是这 7 个（5 个数值 + 2 个门控），没有幽灵键。
    expect([...payload.keys()]).toEqual([
      'trust.new_user_days',
      'trust.new_user.topic_cooldown_seconds',
      'trust.new_user.comment_cooldown_seconds',
      'trust.new_user.daily_topic_limit',
      'trust.new_user.daily_comment_limit',
      'trust.new_user.forbid_outbound_links',
      'trust.new_user.allow_topic_create',
      'trust.new_user.allow_attachment_upload'
    ])
    wrapper.unmount()
  })

  test('开关变更写回 enabled/disabled', async () => {
    const wrapper = mountTab()
    await checkboxByLabel(wrapper, t('admin.settings.newcomers.allowTopicCreate')).setValue(false)
    await checkboxByLabel(wrapper, t('admin.settings.newcomers.allowAttachmentUpload')).setValue(true)
    await flushPromises()

    const payload = await save(wrapper)
    expect(payload.get('trust.new_user.allow_topic_create')).toBe(enabledOptionValue(false))
    expect(payload.get('trust.new_user.allow_attachment_upload')).toBe(enabledOptionValue(true))
    wrapper.unmount()
  })

  test('「恢复推荐默认」回到 topic=允许、attachment=禁止（不沿用旧 forbidAttachments 值）', async () => {
    const wrapper = mountTab([
      option('trust.new_user.allow_topic_create', 'disabled'),
      option('trust.new_user.allow_attachment_upload', 'enabled')
    ])
    const restore = wrapper.findAll('button').find(button => button.text().includes(t('admin.settings.newcomers.restoreDefaults')))
    expect(restore).toBeTruthy()
    await restore!.trigger('click')
    await flushPromises()

    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowTopicCreate')).element as HTMLInputElement).checked)
      .toBe(true)
    expect((checkboxByLabel(wrapper, t('admin.settings.newcomers.allowAttachmentUpload')).element as HTMLInputElement).checked)
      .toBe(false)

    const payload = await save(wrapper)
    expect(payload.get('trust.new_user.allow_topic_create')).toBe(enabledOptionValue(true))
    expect(payload.get('trust.new_user.allow_attachment_upload')).toBe(enabledOptionValue(false))
    wrapper.unmount()
  })
})
