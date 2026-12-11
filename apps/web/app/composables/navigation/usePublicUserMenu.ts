import { forumUserProfilePath } from '~/utils/forum/forumTaxonomy'
import { FORUM_PERMISSIONS, usePermissions } from '~/composables/identity/usePermissions'
import { userDisplayName } from '~/utils/forum/userDisplay'
import { useAuthSession } from '~/composables/identity/useAuthSession'
import { useAdminRoutes } from '~/composables/admin/useAdminRoutes'
import { useApiClient } from '~/composables/useApiClient'
import { normalizeEnabledOption, useWebOptions } from '~/composables/useWebOptions'

export type PublicUserMenuEntry = {
  key: string
  label: string
  description?: string
  icon: string
  to?: string
  tone?: 'danger'
  disabled?: boolean
  keepOpen?: boolean
  onSelect?: () => void
}

type PublicUserDropdownItem = {
  label: string
  description?: string
  icon?: string
  to?: string
  type?: 'label'
  color?: 'error'
  disabled?: boolean
  onSelect?: (event: Event) => void
}

export function usePublicUserMenu() {
  const { t } = useI18n()
  const localePath = useLocalePath()
  const router = useRouter()
  const { user, status, refresh } = useAuthSession()
  const { can } = usePermissions()
  const { request } = useApiClient()
  const { webOption } = useWebOptions()
  const adminRoutes = useAdminRoutes()

  const displayName = computed(() => userDisplayName(user.value))
  const emailVerificationRequired = computed(() => normalizeEnabledOption(
    webOption('identity.registration.require_email_verification', 'off'),
    false
  ))
  const needsEmailVerification = computed(() => Boolean(
    user.value && emailVerificationRequired.value && !user.value.emailVerified
  ))
  const canReviewContent = computed(() => can(FORUM_PERMISSIONS.moderationReview))
  // 后台入口准入：super_admin 或持有 admin.access 的岗位角色（版主/运营/技术管理）。
  // 这是 UX 辅助，后台路由与 API policy 仍是权威。
  const canAccessAdmin = computed(() => can(FORUM_PERMISSIONS.adminAccess))

  const menuGroups = computed<PublicUserMenuEntry[][]>(() => {
    if (!user.value) return []

    return [
      ...(needsEmailVerification.value
        ? [[{
            key: 'resend-email-verification',
            label: t('auth.emailVerificationTitle'),
            description: t('auth.emailVerificationRequiredHint'),
            icon: 'i-lucide-mail-warning',
            to: localePath('/email-verification')
          }]]
        : []),
      [
        {
          key: 'profile',
          label: t('nav.myProfile'),
          icon: 'i-lucide-user',
          to: localePath(forumUserProfilePath(user.value.username))
        },
        {
          key: 'profile-settings',
          label: t('nav.profileSettings'),
          icon: 'i-lucide-settings',
          to: localePath('/settings/profile')
        },
        ...(canAccessAdmin.value
          ? [{
              key: 'admin',
              label: t('nav.admin'),
              description: t('nav.adminEntryHint'),
              icon: 'i-lucide-layout-dashboard',
              to: adminRoutes.path('/')
            }]
          : []),
        ...(canReviewContent.value
          ? [{
              key: 'moderation',
              label: t('nav.moderationWorkbench'),
              icon: 'i-lucide-shield-check',
              to: localePath('/moderation')
            }]
          : [])
      ],
      [{
        key: 'logout',
        label: t('nav.logout'),
        icon: 'i-lucide-log-out',
        tone: 'danger',
        onSelect: () => {
          void logout()
        }
      }]
    ]
  })

  const userMenuItems = computed<PublicUserDropdownItem[][]>(() => {
    if (!user.value) return []

    return [
      [{
        label: displayName.value,
        description: `@${user.value.username}`,
        type: 'label'
      }],
      ...menuGroups.value.map(group => group.map(entry => ({
        label: entry.label,
        ...(entry.description ? { description: entry.description } : {}),
        icon: entry.icon,
        ...(entry.to ? { to: entry.to } : {}),
        ...(entry.tone === 'danger' ? { color: 'error' as const } : {}),
        ...(entry.disabled ? { disabled: true } : {}),
        ...(entry.onSelect
          ? {
              onSelect: (event: Event) => {
                if (entry.keepOpen) event.preventDefault()
                entry.onSelect?.()
              }
            }
          : {})
      })))
    ]
  })

  async function logout() {
    try {
      await request('/auth/logout', { method: 'POST' })
    } catch {
      // 服务端退出失败时仍刷新会话，以服务端实际状态为准。
    }

    await refresh()
    await router.push(localePath('/login'))
  }

  return {
    user,
    status,
    displayName,
    needsEmailVerification,
    menuGroups,
    userMenuItems
  }
}
