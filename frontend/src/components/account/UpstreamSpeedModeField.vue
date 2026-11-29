<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChiyiSpeedMode } from './upstreamSpeedMode'

const mode = defineModel<ChiyiSpeedMode>({ default: '' })
const { t } = useI18n()
const id = useId()
</script>

<template>
  <div>
    <label :for="id" class="input-label">{{ t('admin.accounts.chiyiSpeed.title') }}</label>
    <select :id="id" v-model="mode" class="input" data-testid="chiyi-speed-mode" :aria-describedby="`${id}-hint`">
      <option value="">{{ t('admin.accounts.chiyiSpeed.disabled') }}</option>
      <option value="observe">{{ t('admin.accounts.chiyiSpeed.observe') }}</option>
      <option value="follow">{{ t('admin.accounts.chiyiSpeed.follow') }}</option>
    </select>
    <p :id="`${id}-hint`" class="mt-1 text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.chiyiSpeed.hint') }}
    </p>
    <p v-if="mode === 'follow'" class="mt-1 text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.chiyiSpeed.followHint') }}
    </p>
  </div>
</template>
