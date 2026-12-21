<template>
  <BaseDialog
    :show="true"
    :title="t('channelMonitorV2.settings.qualityBatch.title', { group: groupName })"
    :close-on-escape="!busy"
    :show-close-button="!busy"
    @close="$emit('close')"
  >
    <template #description>{{ t('channelMonitorV2.settings.qualityBatch.hint') }}</template>
    <form :id="formId" @submit.prevent="submit">
      <fieldset :disabled="busy || finished" class="space-y-4">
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
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="block">
            <span class="input-label">{{ t('channelMonitorV2.settings.qualityBatch.frequency') }}</span>
            <select v-model="frequency" class="input">
              <option value="interval">{{ t('channelMonitorV2.settings.qualityBatch.interval') }}</option>
              <option value="hourly">{{ t('channelMonitorV2.settings.qualityBatch.hourly') }}</option>
              <option value="daily">{{ t('channelMonitorV2.settings.qualityBatch.daily') }}</option>
            </select>
          </label>
          <label v-if="frequency === 'interval'" class="block">
            <span class="input-label">{{ t('channelMonitorV2.settings.qualityBatch.intervalMinutes') }}</span>
            <select v-model.number="intervalMinutes" class="input">
              <option v-for="minutes in [5, 10, 15, 20, 30]" :key="minutes" :value="minutes">
                {{ t('channelMonitorV2.settings.qualityBatch.minutes', { minutes }) }}
              </option>
            </select>
          </label>
          <label v-else-if="frequency === 'hourly'" class="block">
            <span class="input-label">{{ t('channelMonitorV2.settings.qualityBatch.minuteOfHour') }}</span>
            <input v-model.number="minuteOfHour" class="input" type="number" min="0" max="59" required />
          </label>
          <label v-else class="block">
            <span class="input-label">{{ t('channelMonitorV2.settings.qualityBatch.runTime') }}</span>
            <input v-model="runTime" class="input" type="time" required />
          </label>
        </div>
        <CodexQualityConfig v-model="config" :expected-models="modelOptions" />
      </fieldset>
    </form>
    <template #footer>
      <div class="space-y-3">
        <p v-if="counts" class="text-sm text-gray-700 dark:text-gray-200" role="status">
          {{ finished ? t('channelMonitorV2.settings.qualityBatch.result', { ...counts }) : t('channelMonitorV2.settings.qualityBatch.preview', { ...counts, newPlans }) }}
        </p>
        <p v-if="errorMessage" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ errorMessage }}</p>
        <div class="flex flex-wrap justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="$emit('close')">{{ t(finished ? 'common.close' : 'common.cancel') }}</button>
          <button v-if="!finished" type="submit" :form="formId" class="btn btn-primary" :disabled="busy || !model || !schedule || (counts !== null && (!counts.confirmation || newPlans === 0))">
            {{ counts ? t('channelMonitorV2.settings.qualityBatch.create') : t('channelMonitorV2.settings.qualityBatch.previewButton') }}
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
import { createGroupCodexPlans, type GroupCodexPlanCounts } from '@/api/admin/scheduledTests'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { CodexQualityConfig as CodexConfig } from '@/types'

const props = defineProps<{ groupId: number; groupName: string }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const formId = `group-codex-plan-${useId()}`

const model = ref('')
const models = ref<string[]>([])
const loadingModels = ref(true)
const modelLoadFailed = ref(false)
const modelOptions = computed(() => models.value.map(value => ({ value, label: value })))
const frequency = ref<'interval' | 'hourly' | 'daily'>('interval')
const intervalMinutes = ref(30)
const minuteOfHour = ref<number | ''>(0)
const runTime = ref('09:00')
const schedule = computed(() => {
  if (frequency.value === 'interval') return `*/${intervalMinutes.value} * * * *`
  if (frequency.value === 'hourly') {
    const minute = minuteOfHour.value
    return typeof minute === 'number' && Number.isInteger(minute) && minute >= 0 && minute < 60 ? `${minute} * * * *` : ''
  }
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(runTime.value)) return ''
  const [hour, minute] = runTime.value.split(':').map(Number)
  return `${minute} ${hour} * * *`
})
const config = ref<CodexConfig>({ mode: 'candy', effort: 'low', expected_model: '' })
const counts = ref<GroupCodexPlanCounts | null>(null)
const errorMessage = ref('')
const busy = ref(false)
const finished = ref(false)
const newPlans = computed(() => counts.value ? counts.value.eligible - counts.value.existing : 0)

onMounted(async () => {
  try {
    models.value = await getModelAllowlistCandidates(props.groupId)
  } catch {
    modelLoadFailed.value = true
  } finally {
    loadingModels.value = false
  }
})

watch([model, schedule, config], () => {
  counts.value = null
  errorMessage.value = ''
})

async function submit() {
  if (busy.value || finished.value || !model.value || !schedule.value) return
  const preview = counts.value === null
  const confirmation = counts.value?.confirmation
  if (!preview && (!confirmation || newPlans.value === 0)) return
  busy.value = true
  errorMessage.value = ''
  try {
    counts.value = await createGroupCodexPlans(props.groupId, {
      model_id: model.value.trim(),
      cron_expression: schedule.value,
      codex_config: config.value,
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
