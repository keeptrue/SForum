import { describe, expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { computed, reactive, ref, watch } from 'vue'
import { adminOptionMap } from '~/composables/admin/settings/useAdminOptionTab'
import { enabledOptionValue, normalizeEnabledOption, type AdminWebOption, type WebOption } from '~/composables/useWebOptions'
import { resolveRegistrationMode } from '~/utils/settings/registrationPolicy'
import { joinCooldownMinutes, splitCooldownMinutes } from '~/utils/settings/nicknamePolicy'
import { compileVueSfc, flushPromises, mount } from '../../helpers/vueSfc'

const messages = JSON.parse(readFileSync(new URL('../../../i18n/locales/zh-CN.json', import.meta.url), 'utf8')) as Record<string, unknown>
function t(key: string) {
  const value = key.split('.').reduce<unknown>((node, part) => node && typeof node === 'object' ? (node as Record<string, unknown>)[part] : undefined, messages)
  if (typeof value !== 'string') throw new Error(`missing locale key: ${key}`)
  return value
}

let savedPayload: WebOption[] = []
const componentPath = fileURLToPath(new URL('../../../app/components/admin/settings/site/tabs/SFAdminSiteRegistrationTab.vue', import.meta.url))
const RegistrationTab = await compileVueSfc(componentPath, 'sf-registration-defaults-test', {
  reactive,
  computed,
  watch,
  ref,
  useI18n: () => ({ t }),
  useToast: () => ({ add: () => undefined }),
  useSettingsSection: () => ({
    saving: ref(false),
    runSave: async (options: { prepare?: () => void, save: () => Promise<unknown> }) => {
      await options.prepare?.()
      await options.save()
      return true
    },
    runRestore: (options: { apply: () => void }) => options.apply()
  }),
  useAdminOptionTab: () => ({ saveOptions: async (items: WebOption[]) => { savedPayload = items } }),
  adminOptionMap,
  enabledOptionValue,
  normalizeEnabledOption,
  resolveRegistrationMode,
  joinCooldownMinutes,
  splitCooldownMinutes,
  SFAdminFormFooter: { template: '<button type="submit">save</button>' },
  SFNativeSelect: { template: '<select><slot /></select>' }
})

const option = (name: string, value: string): AdminWebOption => ({ name, value, public: false, secret: false, secretSet: false })
function mountTab() {
  savedPayload = []
  return mount(RegistrationTab, {
    props: { items: [option('identity.username.min_length', '5'), option('identity.username.charset', 'unicode_letters_numbers')] },
    global: {
      components: {
        UCard: { template: '<div><slot name="header" /><slot /><slot name="footer" /></div>' },
        UBadge: { template: '<span />' },
        UAlert: { template: '<div />' },
        UButton: { props: ['type'], template: '<button :type="type"><slot /></button>' },
        UFormField: { props: ['name'], template: '<label :data-name="name"><slot /></label>' },
        UInput: { props: ['modelValue'], template: '<input :value="modelValue" />' },
        UTextarea: { template: '<textarea />' }
      }
    }
  })
}

describe('registration recommended defaults', () => {
  test('restore and save accepts two-character usernames', async () => {
    const wrapper = mountTab()
    try {
      const minInput = () => wrapper.get('[data-name="username-min"] input')
      expect(Number(minInput().element.value)).toBe(5)
      await wrapper.get('button[type="button"]').trigger('click')
      expect(Number(minInput().element.value)).toBe(2)
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      expect(savedPayload.find(item => item.name === 'identity.username.min_length')?.value).toBe('2')
    } finally {
      wrapper.unmount()
    }
  })
})
