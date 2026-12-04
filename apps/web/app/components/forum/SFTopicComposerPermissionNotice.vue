<script setup lang="ts">
import { localizedTierName, type TopicCreateGate } from '~/composables/profile/useTrustLevel'

/**
 * 发帖页的「新成员暂不能开新主题」解释卡（D35）。
 *
 * 只负责渲染**已经裁决过**的门控结论：`gate.kind` 一定是 `newcomer`（父组件用 `v-if` 保证）。
 * 三条口径：
 * - 解锁目标用 `nextLevel` 的展示名（目录不可用时是 `TL{n}`），没有更高档时换成
 *   `newcomerDescriptionNoNext` —— 不能承诺一个不存在的等级；
 * - 条件句是**服务端下发**的双语文本，这里只按语言取一侧，不自己拼指标名；
 * - 没有 conditions 时才退回瓶颈进度行（两者说的是同一件事，不重复渲染）。
 */
const props = defineProps<{
  gate: Extract<TopicCreateGate, { kind: 'newcomer' }>
  /** 本人资料页（等级卡所在处）。 */
  profilePath: string
}>()

const { t, locale } = useI18n()

const progressLabel = computed(() => (props.gate.metricLabelKey ? t(props.gate.metricLabelKey) : ''))
</script>

<template>
  <div class="sf-composer-gate" data-sf-composer-gate="newcomer">
    <div class="sf-composer-gate__head">
      <UIcon name="i-lucide-sprout" class="sf-composer-gate__icon" aria-hidden="true" />
      <h2 class="sf-composer-gate__title">
        {{ t('composer.permissionDenied.newcomerTitle') }}
      </h2>
    </div>
    <p class="sf-composer-gate__text">
      {{ gate.nextLevel === null
        ? t('composer.permissionDenied.newcomerDescriptionNoNext')
        : t('composer.permissionDenied.newcomerDescription', { next: gate.nextLevelName }) }}
    </p>
    <div v-if="gate.conditions.length" data-sf-composer-gate-conditions>
      <p class="sf-composer-gate__subtitle">
        {{ t('composer.permissionDenied.conditionsTitle') }}
      </p>
      <ul class="sf-composer-gate__conditions">
        <li
          v-for="(condition, index) in gate.conditions"
          :key="`gate-condition-${index}`"
          class="sf-composer-gate__condition"
        >
          <UIcon
            :name="condition.satisfied ? 'i-lucide-circle-check' : 'i-lucide-circle'"
            class="sf-composer-gate__condition-icon"
            aria-hidden="true"
          />
          <span>{{ localizedTierName(condition.text, locale) }}</span>
          <span class="sf-composer-gate__condition-state">
            {{ condition.satisfied ? t('composer.permissionDenied.conditionMet') : t('composer.permissionDenied.conditionPending') }}
          </span>
        </li>
      </ul>
    </div>
    <p
      v-else-if="gate.progress"
      class="sf-composer-gate__text"
      data-sf-composer-gate-progress
    >
      {{ t('composer.permissionDenied.progress', {
        metric: progressLabel,
        current: gate.progress.now,
        threshold: gate.progress.max
      }) }}
    </p>
    <p v-if="gate.newUserDays" class="sf-composer-gate__text">
      {{ t('composer.permissionDenied.newUserWindow', { days: gate.newUserDays }) }}
    </p>
    <NuxtLink
      :to="profilePath"
      class="sf-composer-gate__link"
      data-sf-composer-gate-link
    >
      {{ t('composer.permissionDenied.profileLink') }}
    </NuxtLink>
  </div>
</template>

<style scoped>
.sf-composer-gate {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.sf-composer-gate__head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sf-composer-gate__icon {
  width: 20px;
  height: 20px;
  flex: 0 0 auto;
  color: var(--sf-accent);
}

.sf-composer-gate__title {
  font-size: 16px;
  font-weight: 600;
  line-height: 24px;
}

.sf-composer-gate__subtitle {
  font-size: 14px;
  font-weight: 600;
  line-height: 20px;
}

.sf-composer-gate__text,
.sf-composer-gate__condition {
  color: var(--sf-public-text-muted);
  font-size: 14px;
  line-height: 20px;
}

.sf-composer-gate__conditions {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 8px;
}

.sf-composer-gate__condition {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.sf-composer-gate__condition-icon {
  width: 16px;
  height: 16px;
  margin-top: 2px;
  flex: 0 0 auto;
}

.sf-composer-gate__condition-state {
  flex: 0 0 auto;
  opacity: 0.8;
}

.sf-composer-gate__link {
  align-self: flex-start;
  color: var(--sf-accent);
  font-size: 14px;
  font-weight: 600;
}
</style>
