<template>
  <div>
    <label :for="id" class="input-label">{{ t('admin.scheduledTests.testInterval') }}</label>
    <div class="flex gap-2">
      <input
        :id="id"
        v-model.number="amount"
        type="number"
        min="1"
        :max="maxAmount"
        step="1"
        required
        class="input min-w-0 flex-1"
      />
      <select
        v-model="unit"
        :aria-label="t('admin.scheduledTests.intervalUnit')"
        class="input w-auto shrink-0"
      >
        <option value="m">{{ t('admin.scheduledTests.intervalMinutes') }}</option>
        <option value="h">{{ t('admin.scheduledTests.intervalHours') }}</option>
      </select>
    </div>
    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.scheduledTests.intervalHelp') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { parseScheduledTestInterval } from '@/utils/scheduledTestInterval'

const schedule = defineModel<string>({ required: true })
const { t } = useI18n()
const id = useId()
const initial = parseScheduledTestInterval(schedule.value)
const amount = ref<number | ''>(initial?.amount ?? '')
const unit = ref<'m' | 'h'>(initial?.unit ?? 'm')
// Match the maximum number of whole units representable by Go time.Duration.
const maxAmount = computed(() => unit.value === 'h' ? 2562047 : 153722867)

watch(schedule, value => {
  const interval = parseScheduledTestInterval(value)
  if (interval) {
    amount.value = interval.amount
    unit.value = interval.unit
  }
})

watch([amount, unit], ([value, suffix]) => {
  schedule.value = typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= maxAmount.value
    ? `@every ${value}${suffix}`
    : ''
})
</script>
