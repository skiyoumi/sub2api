<template>
  <fieldset class="mt-3 space-y-3">
    <legend class="text-sm font-medium text-gray-700 dark:text-gray-300">
      {{ t(tier === 'ultrafast' ? 'admin.groups.openaiFast.ultrafastTimeRanges' : 'admin.groups.openaiFast.timeRanges') }}
    </legend>
    <p class="text-xs text-gray-500 dark:text-gray-400">
      {{ t("admin.groups.openaiFast.timeRangesHint") }}
    </p>
    <p
      v-if="!modelValue.length"
      class="text-sm text-gray-600 dark:text-gray-400"
      data-testid="free-fast-all-day"
    >
      {{ t(tier === 'ultrafast' ? 'admin.groups.openaiFast.ultrafastAllDay' : 'admin.groups.openaiFast.allDay') }}
    </p>
    <div v-for="(range, index) in modelValue" :key="index" class="space-y-1">
      <div class="flex flex-wrap items-end gap-2">
        <label class="min-w-0 flex-1 text-xs text-gray-600 dark:text-gray-400">
          {{ t("admin.groups.openaiFast.startTime") }}
          <input
            type="time"
            step="60"
            required
            class="input mt-1 min-h-11 w-full"
            :value="range.start"
            :aria-invalid="!isValidFreeOpenAIFastTimeRange(range)"
            :aria-describedby="!isValidFreeOpenAIFastTimeRange(range) || range.start > range.end ? `${id}-range-${index}-hint` : undefined"
            @input="updateTime(index, 'start', $event)"
          />
        </label>
        <label class="min-w-0 flex-1 text-xs text-gray-600 dark:text-gray-400">
          {{ t("admin.groups.openaiFast.endTime") }}
          <input
            type="time"
            step="60"
            required
            class="input mt-1 min-h-11 w-full"
            :value="range.end"
            :aria-invalid="!isValidFreeOpenAIFastTimeRange(range)"
            :aria-describedby="!isValidFreeOpenAIFastTimeRange(range) || range.start > range.end ? `${id}-range-${index}-hint` : undefined"
            @input="updateTime(index, 'end', $event)"
          />
        </label>
        <button
          type="button"
          class="btn btn-secondary min-h-11"
          data-testid="remove-free-fast-time-range"
          :aria-label="t('admin.groups.openaiFast.removeTimeRange', { index: index + 1 })"
          @click="remove(index)"
        >
          {{ t("common.remove") }}
        </button>
      </div>
      <p
        v-if="!isValidFreeOpenAIFastTimeRange(range)"
        :id="`${id}-range-${index}-hint`"
        class="text-xs text-red-600 dark:text-red-400"
        role="alert"
      >
        {{ t("admin.groups.openaiFast.invalidTimeRange") }}
      </p>
      <p
        v-else-if="range.start > range.end"
        :id="`${id}-range-${index}-hint`"
        class="text-xs text-gray-500 dark:text-gray-400"
      >
        {{ t("admin.groups.openaiFast.crossMidnight") }}
      </p>
    </div>
    <button
      type="button"
      class="btn btn-secondary min-h-11"
      data-testid="add-free-fast-time-range"
      @click="emit('update:modelValue', [...modelValue, { start: '', end: '' }])"
    >
      {{ t("admin.groups.openaiFast.addTimeRange") }}
    </button>
  </fieldset>
</template>

<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { useId } from "vue";
import type { DailyTimeRange } from "@/types";
import { isValidFreeOpenAIFastTimeRange } from "@/views/admin/groupsOpenAIFast";

const props = withDefaults(defineProps<{ modelValue: DailyTimeRange[]; tier?: 'fast' | 'ultrafast' }>(), { tier: 'fast' });
const emit = defineEmits<{ "update:modelValue": [value: DailyTimeRange[]] }>();
const { t } = useI18n();
const id = useId();

function updateTime(index: number, field: keyof DailyTimeRange, event: Event) {
  const value = (event.target as HTMLInputElement).value;
  emit("update:modelValue", props.modelValue.map((range, i) =>
    i === index ? { ...range, [field]: value } : range,
  ));
}

function remove(index: number) {
  emit("update:modelValue", props.modelValue.filter((_, i) => i !== index));
}
</script>
