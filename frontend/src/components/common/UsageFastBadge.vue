<template>
  <span
    v-if="label"
    data-testid="usage-fast-badge"
    :title="title"
    class="inline-flex shrink-0 items-center gap-0.5 whitespace-nowrap rounded bg-emerald-100 px-1 py-px align-middle text-[10px] font-semibold leading-tight text-emerald-700 ring-1 ring-inset ring-emerald-200 dark:bg-emerald-500/15 dark:text-emerald-300 dark:ring-emerald-500/30"
  >
    <Icon name="bolt" size="xs" aria-hidden="true" />
    {{ label }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UpstreamSpeedMetadata } from '@/types'
import { getUsageServiceTierLabel, normalizeUsageServiceTier } from '@/utils/usageServiceTier'

const props = defineProps<{
  serviceTier?: string | null
  freeServiceTier?: boolean
  upstreamServiceTier?: string | null
  upstreamSpeedMetadata?: UpstreamSpeedMetadata | null
}>()

const { t } = useI18n()
const declaration = computed(() => props.upstreamSpeedMetadata?.source === 'chiyi_headers' ? props.upstreamSpeedMetadata : null)
const label = computed(() => {
  if (declaration.value?.applied && declaration.value.status !== 'valid') return null
  const observed = normalizeUsageServiceTier(props.upstreamServiceTier)
  const tier = declaration.value?.status === 'valid'
    ? normalizeUsageServiceTier(declaration.value.speed)
    : observed === 'priority' || observed === 'ultrafast'
      ? observed : normalizeUsageServiceTier(props.serviceTier)
  if (tier !== 'priority' && tier !== 'ultrafast') return null
  const tierLabel = getUsageServiceTierLabel(tier, t)
  return props.freeServiceTier ? `${tierLabel} · ${t('usage.serviceTierFree')}` : tierLabel
})
const title = computed(() => `${t('usage.serviceTier')}: ${label.value}`)
</script>
