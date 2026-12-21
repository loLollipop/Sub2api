<template>
  <BaseDialog
    :show="true"
    :title="t('channelMonitorV2.settings.qualityBatch.title', { group: groupName })"
    :close-on-escape="!busy"
    :show-close-button="!busy"
    @close="$emit('close')"
  >
    <template #description>{{ t(updateExisting ? 'channelMonitorV2.settings.qualityBatch.updateHint' : 'channelMonitorV2.settings.qualityBatch.hint') }}</template>
    <form :id="formId" @submit.prevent="submit">
      <fieldset :disabled="busy || finished" class="space-y-4">
        <fieldset class="grid grid-cols-2 gap-1 rounded-xl border border-gray-200 bg-gray-100/70 p-1 dark:border-dark-600 dark:bg-dark-900/60">
          <legend class="sr-only">{{ t('channelMonitorV2.settings.qualityBatch.action') }}</legend>
          <label v-for="option in actions" :key="option.value" class="min-w-0">
            <input v-model="action" type="radio" :name="`${formId}-action`" :value="option.value" class="peer sr-only" />
            <span class="flex min-h-9 cursor-pointer items-center justify-center rounded-lg px-2 py-1.5 text-center text-sm font-medium text-gray-600 peer-checked:bg-white peer-checked:text-primary-700 peer-checked:shadow-sm peer-focus-visible:ring-2 peer-focus-visible:ring-primary-500 dark:text-gray-300 dark:peer-checked:bg-dark-700 dark:peer-checked:text-primary-300">
              {{ t(option.label) }}
            </span>
          </label>
        </fieldset>
        <div>
          <span class="input-label">{{ t('admin.scheduledTests.model') }}</span>
          <Select
            v-model="model"
            :options="modelOptions"
            :aria-label="t('admin.scheduledTests.model')"
            :placeholder="t('channelMonitorV2.settings.qualityBatch.modelPlaceholder')"
            :loading="loadingModels"
            :disabled="busy || finished"
            :creatable-prefix="t('channelMonitorV2.settings.qualityBatch.useModel')"
            searchable
            creatable
          />
          <p v-if="modelLoadFailed" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.settings.qualityBatch.modelLoadFailed') }}</p>
        </div>
        <ScheduledTestInterval v-model="schedule" :disabled="busy || finished" />
        <CodexQualityConfig v-if="!updateExisting" v-model="config" :expected-models="modelOptions" />
      </fieldset>
    </form>
    <template #footer>
      <div class="space-y-3">
        <p v-if="counts" class="text-sm text-gray-700 dark:text-gray-200" role="status">
          {{ summary }}
        </p>
        <p v-if="errorMessage" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ errorMessage }}</p>
        <div class="flex flex-wrap items-center justify-end gap-2">
          <button v-if="!busy && !finished && !updateExisting && counts && !newPlans && counts.existing" type="button" class="btn btn-secondary me-auto" @click="action = 'update'">
            {{ t('channelMonitorV2.settings.qualityBatch.updateMode') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="$emit('close')">{{ t(finished ? 'common.close' : 'common.cancel') }}</button>
          <button v-if="!finished" type="submit" :form="formId" class="btn btn-primary" :disabled="busy || !model || !schedule || (counts !== null && (!counts.confirmation || !pendingChanges))">
            {{ submitLabel }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import CodexQualityConfig from '@/components/admin/account/CodexQualityConfig.vue'
import ScheduledTestInterval from '@/components/admin/account/ScheduledTestInterval.vue'
import { createGroupCodexPlans, type GroupCodexPlanCounts } from '@/api/admin/scheduledTests'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { CodexQualityConfig as CodexConfig } from '@/types'

const props = defineProps<{ groupId: number; groupName: string }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const formId = `group-codex-plan-${useId()}`
const actions = [
  { value: 'create', label: 'channelMonitorV2.settings.qualityBatch.createMode' },
  { value: 'update', label: 'channelMonitorV2.settings.qualityBatch.updateMode' },
] as const
const action = ref<'create' | 'update'>('create')
const updateExisting = computed(() => action.value === 'update')

const model = ref('')
const models = ref<string[]>([])
const loadingModels = ref(true)
const modelLoadFailed = ref(false)
const modelOptions = computed(() => models.value.map(value => ({ value, label: value })))
const schedule = ref('@every 30m')
const config = ref<CodexConfig>({ mode: 'candy', effort: 'low', expected_model: '' })
const counts = ref<GroupCodexPlanCounts | null>(null)
const errorMessage = ref('')
const busy = ref(false)
const finished = ref(false)
const newPlans = computed(() => counts.value ? counts.value.eligible - counts.value.existing : 0)
const pendingChanges = computed(() => updateExisting.value ? counts.value?.updatable ?? 0 : newPlans.value)
const submitLabel = computed(() => {
  if (!counts.value) return t('channelMonitorV2.settings.qualityBatch.previewButton')
  return t(updateExisting.value ? 'channelMonitorV2.settings.qualityBatch.applyUpdate' : 'channelMonitorV2.settings.qualityBatch.create')
})
const summary = computed(() => {
  if (!counts.value) return ''
  if (updateExisting.value) {
    if (finished.value) return t('channelMonitorV2.settings.qualityBatch.updateResult', { updated: counts.value.updated ?? 0 })
    if (!counts.value.existing) return t('channelMonitorV2.settings.qualityBatch.noMatchingPlans')
    const updatable = counts.value.updatable ?? 0
    return t('channelMonitorV2.settings.qualityBatch.updatePreview', { updatable, unchanged: counts.value.existing - updatable })
  }
  return finished.value
    ? t('channelMonitorV2.settings.qualityBatch.result', { ...counts.value })
    : t('channelMonitorV2.settings.qualityBatch.preview', { ...counts.value, newPlans: newPlans.value })
})

onMounted(async () => {
  try {
    models.value = await getModelAllowlistCandidates(props.groupId)
  } catch {
    modelLoadFailed.value = true
  } finally {
    loadingModels.value = false
  }
})

watch([action, model, schedule, config], () => {
  counts.value = null
  errorMessage.value = ''
})

async function submit() {
  if (busy.value || finished.value || !model.value || !schedule.value) return
  const preview = counts.value === null
  const confirmation = counts.value?.confirmation
  if (!preview && (!confirmation || !pendingChanges.value)) return
  busy.value = true
  errorMessage.value = ''
  try {
    counts.value = await createGroupCodexPlans(props.groupId, {
      model_id: model.value.trim(),
      cron_expression: schedule.value,
      ...(updateExisting.value ? { update_existing: true } : { codex_config: config.value }),
      preview,
      ...(confirmation ? { confirmation } : {}),
    })
    finished.value = !preview
  } catch (error) {
    counts.value = null
    errorMessage.value = extractApiErrorMessage(error, t('channelMonitorV2.settings.qualityBatch.failed'), {
      GROUP_CODEX_PREVIEW_CHANGED: t('channelMonitorV2.settings.qualityBatch.scopeChanged'),
    })
  } finally {
    busy.value = false
  }
}
</script>
