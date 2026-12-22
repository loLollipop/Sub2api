<template>
  <div class="space-y-3 rounded-lg border border-blue-200 p-3 dark:border-blue-900 sm:col-span-2" data-testid="scheduled-quality-config">
    <p class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ t('admin.scheduledTests.codexCandy') }}</p>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="min-w-0 text-xs text-gray-600 dark:text-gray-400">
        {{ t('admin.scheduledTests.codexMode') }}
        <select class="input mt-1 w-full" :value="modelValue.mode" data-testid="codex-mode" @change="update('mode', ($event.target as HTMLSelectElement).value as CodexQualityConfig['mode'])">
          <option value="candy">{{ t('admin.scheduledTests.codexModeCandy') }}</option>
          <option value="fingerprint">{{ t('admin.scheduledTests.codexModeFingerprint') }}</option>
          <option value="both">{{ t('admin.scheduledTests.codexModeBoth') }}</option>
        </select>
      </label>
      <label v-if="modelValue.mode !== 'fingerprint'" class="min-w-0 text-xs text-gray-600 dark:text-gray-400">
        {{ t('admin.scheduledTests.codexEffort') }}
        <select class="input mt-1 w-full" :value="modelValue.effort" data-testid="codex-effort" @change="update('effort', ($event.target as HTMLSelectElement).value as CodexQualityConfig['effort'])">
          <option v-for="effort in codexEfforts" :key="effort" :value="effort">{{ effort }}</option>
        </select>
      </label>
      <label v-if="modelValue.mode !== 'candy'" class="text-xs text-gray-600 dark:text-gray-400 sm:col-span-2">
        {{ t('admin.scheduledTests.codexExpectedModel') }}
        <Select
          v-if="expectedModels"
          :model-value="modelValue.expected_model"
          :options="expectedModels"
          :placeholder="t('admin.scheduledTests.codexExpectedHint')"
          :aria-label="t('admin.scheduledTests.codexExpectedModel')"
          class="mt-1"
          searchable
          creatable
          clearable
          @update:model-value="update('expected_model', typeof $event === 'string' ? $event : '')"
        />
        <input v-else class="input mt-1 w-full" :value="modelValue.expected_model" :placeholder="t('admin.scheduledTests.codexExpectedHint')" data-testid="codex-expected-model" @input="update('expected_model', ($event.target as HTMLInputElement).value)" />
      </label>
    </div>
    <p class="text-xs leading-5 text-gray-600 dark:text-gray-400">{{ t('admin.scheduledTests.codexPrivacy') }}</p>
    <p class="text-xs leading-5 text-amber-700 dark:text-amber-400">{{ t('admin.scheduledTests.codexCost') }}</p>
    <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.scheduledTests.codexPolicy') }}</p>
    <p v-if="modelValue.mode !== 'candy'" class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.scheduledTests.codexFingerprintHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import type { CodexQualityConfig } from '@/types'
import { codexEfforts } from '@/utils/codexQuality'
const props = defineProps<{ modelValue: CodexQualityConfig; expectedModels?: SelectOption[] }>()
const emit = defineEmits<{ (event: 'update:modelValue', value: CodexQualityConfig): void }>()
const { t } = useI18n()
function update<K extends keyof CodexQualityConfig>(key: K, value: CodexQualityConfig[K]) {
  emit('update:modelValue', { ...props.modelValue, [key]: value })
}
</script>
