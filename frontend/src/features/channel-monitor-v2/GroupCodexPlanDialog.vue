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
            :loading="updateExisting ? loadingSchedules : loadingModels"
            :disabled="busy || finished || (updateExisting && (loadingSchedules || schedules.length === 0))"
            :creatable-prefix="t('channelMonitorV2.settings.qualityBatch.useModel')"
            searchable
            :creatable="!updateExisting"
          />
          <p v-if="!updateExisting && modelLoadFailed" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.settings.qualityBatch.modelLoadFailed') }}</p>
          <p v-if="updateExisting && scheduleLoadFailed" class="mt-1 text-xs text-red-600 dark:text-red-400" role="alert">
            {{ t('channelMonitorV2.settings.qualityBatch.scheduleLoadFailed') }}
          </p>
          <p v-else-if="updateExisting && !loadingSchedules && !schedules.length" class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('channelMonitorV2.settings.qualityBatch.noExistingPlans') }}
          </p>
        </div>
        <template v-if="!updateExisting || (model && !loadingSchedules)">
          <p v-if="updateExisting && !finished" class="text-sm text-gray-600 dark:text-gray-300">{{ currentScheduleLabel }}</p>
          <ScheduledTestInterval :key="updateExisting ? `edit-${model}` : 'create'" v-model="schedule" :disabled="busy || finished" :required="!updateExisting" />
          <div v-if="updateExisting">
            <label class="input-label" :for="`${formId}-effort`">{{ t('admin.scheduledTests.codexEffort') }}</label>
            <Select
              :id="`${formId}-effort`"
              v-model="editEffort"
              :aria-label="t('admin.scheduledTests.codexEffort')"
              :options="effortOptions"
              :disabled="busy || finished || !candyPlanCount"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ currentEffortLabel }}</p>
          </div>
        </template>
        <CodexQualityConfig v-if="!updateExisting" v-model="config" :expected-models="modelOptions" />
      </fieldset>
    </form>
    <template #footer>
      <div class="space-y-3">
        <p v-if="counts" class="text-sm text-gray-700 dark:text-gray-200" role="status">
          {{ summary }}
        </p>
        <p v-if="!finished && counts?.effort_skipped" class="text-xs text-gray-500 dark:text-gray-400">
          {{ t('channelMonitorV2.settings.qualityBatch.effortSkipped', { count: counts.effort_skipped }) }}
        </p>
        <p v-if="errorMessage" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ errorMessage }}</p>
        <div class="flex flex-wrap items-center justify-end gap-2">
          <button v-if="!busy && !finished && !updateExisting && counts && !newPlans && counts.existing" type="button" class="btn btn-secondary me-auto" @click="action = 'update'">
            {{ t('channelMonitorV2.settings.qualityBatch.updateMode') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="$emit('close')">{{ t(finished ? 'common.close' : 'common.cancel') }}</button>
          <button v-if="!finished" type="submit" :form="formId" class="btn btn-primary" :disabled="busy || !canPreview || (counts !== null && (!counts.confirmation || !pendingChanges))">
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
import { createGroupCodexPlans, listGroupCodexSchedules, type GroupCodexPlanCounts, type GroupCodexSchedule } from '@/api/admin/scheduledTests'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import { extractApiErrorMessage } from '@/utils/apiError'
import { parseScheduledTestInterval } from '@/utils/scheduledTestInterval'
import { codexEfforts } from '@/utils/codexQuality'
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

const createModel = ref('')
const editModel = ref('')
const model = computed({
  get: () => updateExisting.value ? editModel.value : createModel.value,
  set: (value: string) => { (updateExisting.value ? editModel : createModel).value = value },
})
const models = ref<string[]>([])
const loadingModels = ref(true)
const modelLoadFailed = ref(false)
const schedules = ref<GroupCodexSchedule[]>([])
const loadingSchedules = ref(false)
const scheduleLoadFailed = ref(false)
const existingModels = computed(() => [...new Set(schedules.value.map(row => row.model_id))])
const modelOptions = computed(() => (updateExisting.value ? existingModels.value : models.value).map(value => ({ value, label: value })))
const selectedSchedules = computed(() => schedules.value.filter(row => row.model_id === editModel.value))
const createSchedule = ref('@every 30m')
const editSchedule = ref('')
const editEffort = ref<CodexConfig['effort'] | ''>('')
const effortOptions = computed(() => [
  { value: '', label: t('channelMonitorV2.settings.qualityBatch.keepEffort') },
  ...codexEfforts.map(value => ({ value, label: value })),
])
const savedInterval = computed(() => {
  const rows = selectedSchedules.value
  const saved = rows.length === 1 ? rows[0].cron_expression : ''
  return parseScheduledTestInterval(saved) ? saved : ''
})
const intervalChange = computed(() => editSchedule.value === savedInterval.value ? '' : editSchedule.value)
const candyPlanCount = computed(() => selectedSchedules.value.reduce((total, row) => total + row.candy_plan_count, 0))
const currentEffortLabel = computed(() => {
  if (!candyPlanCount.value) return t('channelMonitorV2.settings.qualityBatch.noCandyPlans')
  const rows = selectedSchedules.value.filter(row => row.candy_plan_count > 0)
  const value = rows[0].candy_effort
  return value && rows.every(row => row.candy_effort === value)
    ? t('channelMonitorV2.settings.qualityBatch.currentEffort', { effort: value })
    : t('channelMonitorV2.settings.qualityBatch.mixedEffort')
})
const schedule = computed({
  get: () => updateExisting.value ? editSchedule.value : createSchedule.value,
  set: (value: string) => { (updateExisting.value ? editSchedule : createSchedule).value = value },
})
const currentScheduleLabel = computed(() => {
  const rows = selectedSchedules.value
  if (rows.length !== 1) {
    const count = rows.reduce((total, row) => total + row.plan_count, 0)
    return t('channelMonitorV2.settings.qualityBatch.mixedSchedules', { count })
  }
  const { cron_expression, plan_count } = rows[0]
  const interval = parseScheduledTestInterval(cron_expression)
  const saved = interval
    ? t(interval.unit === 'h' ? 'admin.scheduledTests.everyHours' : 'admin.scheduledTests.everyMinutes', { n: interval.amount })
    : cron_expression
  return t('channelMonitorV2.settings.qualityBatch.currentSchedule', { schedule: saved, count: plan_count })
})
const config = ref<CodexConfig>({ mode: 'candy', effort: 'low', expected_model: '' })
const counts = ref<GroupCodexPlanCounts | null>(null)
const errorMessage = ref('')
const busy = ref(false)
const finished = ref(false)
const newPlans = computed(() => counts.value ? counts.value.eligible - counts.value.existing : 0)
const pendingChanges = computed(() => updateExisting.value ? counts.value?.updatable ?? 0 : newPlans.value)
const canPreview = computed(() => Boolean(model.value && (updateExisting.value
  ? !loadingSchedules.value && (intervalChange.value || (candyPlanCount.value && editEffort.value))
  : createSchedule.value)))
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
    return t('channelMonitorV2.settings.qualityBatch.updatePreview', {
      updatable,
      unchanged: counts.value.existing - updatable,
      intervals: counts.value.interval_updatable ?? 0,
      efforts: counts.value.effort_updatable ?? 0,
    })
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

watch(action, async (mode, _previous, onCleanup) => {
  if (mode !== 'update') return
  loadingSchedules.value = true
  scheduleLoadFailed.value = false
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const list = await listGroupCodexSchedules(props.groupId, controller.signal)
    if (controller.signal.aborted) return
    schedules.value = list
    editModel.value = existingModels.value.find(value => value === (editModel.value || createModel.value))
      ?? (existingModels.value.length === 1 ? existingModels.value[0] : '')
  } catch {
    if (controller.signal.aborted) return
    schedules.value = []
    editModel.value = ''
    scheduleLoadFailed.value = true
  } finally {
    if (!controller.signal.aborted) loadingSchedules.value = false
  }
})

watch(selectedSchedules, () => {
  editSchedule.value = savedInterval.value
  editEffort.value = ''
})

watch([action, model, schedule, editEffort, config], () => {
  counts.value = null
  errorMessage.value = ''
})

async function submit() {
  if (busy.value || finished.value || !canPreview.value) return
  const preview = counts.value === null
  const confirmation = counts.value?.confirmation
  if (!preview && (!confirmation || !pendingChanges.value)) return
  busy.value = true
  errorMessage.value = ''
  try {
    counts.value = await createGroupCodexPlans(props.groupId, {
      model_id: model.value.trim(),
      cron_expression: updateExisting.value ? intervalChange.value : createSchedule.value,
      ...(updateExisting.value ? { update_existing: true } : { codex_config: config.value }),
      ...(updateExisting.value && editEffort.value ? { effort: editEffort.value } : {}),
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
