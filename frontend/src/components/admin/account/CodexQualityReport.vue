<template>
  <div class="space-y-4 p-4 text-sm text-gray-700 dark:text-gray-200" data-testid="codex-quality-report">
    <div class="flex flex-wrap justify-between gap-2">
      <span class="font-medium">{{ t('admin.scheduledTests.codexCandy') }} · {{ report.config.mode }}</span>
      <span class="break-all font-mono text-xs">{{ report.model }} · {{ report.config.effort }}</span>
    </div>
    <p class="text-xs leading-5">{{ report.reason }}</p>
    <div v-if="report.candy?.length" class="space-y-2">
      <p class="font-medium">{{ t('admin.scheduledTests.codexAnswers') }}</p>
      <details v-for="(sample, index) in report.candy" :key="index" class="rounded-lg border border-gray-200 p-3 dark:border-dark-600" :open="index === 0">
        <summary class="cursor-pointer text-xs">#{{ index + 1 }} · {{ sampleLabel(sample.status) }} · {{ t('admin.scheduledTests.codexAttempts') }} {{ sample.attempts }}</summary>
        <pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words text-xs leading-5">{{ sample.answer || sample.error || '—' }}</pre>
        <p class="mt-2 text-xs text-gray-500">Tokens: {{ sample.usage?.input_tokens ?? 0 }} / {{ sample.usage?.output_tokens ?? 0 }} · {{ t('admin.scheduledTests.codexReasoningTokens') }}: {{ sample.usage?.reasoning_tokens ?? 0 }}</p>
      </details>
    </div>
    <div v-if="report.fingerprint || report.fingerprint_samples?.length" class="space-y-2 rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-900" data-testid="codex-fingerprint-result">
      <p class="font-medium">{{ t('admin.scheduledTests.codexModeFingerprint') }}</p>
      <p>{{ t('admin.scheduledTests.codexExpectedModel') }}: {{ report.config.expected_model || report.model }}</p>
      <p class="break-all">{{ t('admin.scheduledTests.codexCandidate') }}: {{ report.fingerprint?.prediction_name || report.fingerprint?.prediction || '—' }}</p>
      <p>{{ t('admin.scheduledTests.codexProbability') }}: {{ report.fingerprint?.probability != null ? `${(report.fingerprint.probability * 100).toFixed(1)}%` : '—' }}</p>
      <p>{{ t('admin.scheduledTests.codexValidSamples') }}: {{ report.fingerprint?.used_outputs ?? 0 }} / 3</p>
      <p class="break-all text-gray-500">{{ report.detector_revision }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { CodexReport } from '@/utils/codexQuality'
defineProps<{ report: CodexReport }>()
const { t } = useI18n()
function sampleLabel(status: string) {
  if (status === 'correct') return t('admin.scheduledTests.codexCorrect')
  if (status === 'wrong') return t('admin.scheduledTests.codexWrong')
  return t('admin.scheduledTests.failed')
}
</script>
