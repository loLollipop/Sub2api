<template>
  <BaseDialog :show="true" :title="t('keys.ccsImport.title')" width="normal" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-400">
        {{ t('keys.ccsImport.description') }}
      </p>
      <div>
        <label class="input-label" for="ccs-import-platform">{{ t('keys.ccsImport.platform') }}</label>
        <Select
          id="ccs-import-platform"
          :model-value="ccsImportApp"
          :options="ccsAppOptions"
          :aria-label="t('keys.ccsImport.platform')"
          @update:model-value="onCcsAppChange"
        />
      </div>
      <div>
        <label class="input-label" for="ccs-import-model">{{ t('keys.ccsImport.model') }}</label>
        <Select
          id="ccs-import-model"
          :model-value="ccsImportModel"
          :options="ccsModelOptions"
          :placeholder="t('keys.ccsImport.modelPlaceholder')"
          :searchable="true"
          :creatable="true"
          :disabled="ccsModelsLoading"
          :clearable="true"
          :error="ccsImportModelMissing"
          :aria-describedby="ccsImportModelMissing ? 'ccs-import-model-error' : undefined"
          :aria-label="t('keys.ccsImport.model')"
          @update:model-value="onCcsModelChange"
        />
        <p v-if="ccsImportModelMissing" id="ccs-import-model-error" class="mt-1 text-xs text-red-600 dark:text-red-400">
          {{ t('keys.ccsImport.modelRequired') }}
        </p>
        <p class="input-hint mt-1">
          {{ ccsModelsLoading ? t('keys.ccsImport.modelLoading') : ccsAvailableModels.length ? t('keys.quick.liveModels') : t('keys.quick.noModels') }}
        </p>
      </div>
      <p
        v-if="ccsImportDeeplinkUnsupported"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs leading-5 text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/30 dark:text-amber-200"
      >
        {{ t('keys.ccsImport.deeplinkUnsupported') }}
      </p>
      <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('keys.quick.confirmClient') }}</p>
      <a href="https://ccswitch.io" target="_blank" rel="noreferrer noopener" class="text-xs text-primary-600 dark:text-primary-400">{{ t('keys.quick.download', { name: 'CC Switch' }) }}</a>
    </div>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="emit('back')">
          {{ t('keys.quick.back') }}
        </button>
        <button
          type="button"
          class="btn btn-primary"
          :disabled="ccsImportDeeplinkUnsupported || ccsImportModelMissing || ccsModelsLoading"
          @click="confirmCcsImport"
        >
          {{ t('common.import') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import { useAppStore } from '@/stores/app'
import { initialCcApp, rememberClient, validModelId, type ccSwitchRoutes } from '@/utils/quickConnect'
import {
  buildCcSwitchImportDeeplink,
  CC_SWITCH_APP_LABEL_KEYS,
  CC_SWITCH_APPS,
  ccSwitchProviderDeeplinkSupported,
  ccSwitchModelRequired,
  defaultCcSwitchModel,
  fetchCcSwitchModels,
  isCcSwitchApp,
  pickCcSwitchModel,
  resolveCcSwitchEndpoint
} from '@/utils/ccswitchImport'

const props = defineProps<{
  apiKey: string
  baseUrl: string
  routes: ReturnType<typeof ccSwitchRoutes>
  siteName: string
}>()
const emit = defineEmits<{ back: [], close: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const ccsImportApp = ref(initialCcApp(props.routes.values().next().value?.group.platform, [...props.routes.keys()]))
const selectedRoute = computed(() => props.routes.get(ccsImportApp.value))
const ccsImportModel = ref('')
const ccsAvailableModels = ref<string[]>([])
const ccsModelsLoading = ref(false)

const ccsAppOptions = computed(() =>
  CC_SWITCH_APPS.filter(value => props.routes.has(value)).map((value) => ({
    value,
    label: t(`keys.ccsImport.${CC_SWITCH_APP_LABEL_KEYS[value]}`)
  }))
)

const ccsImportDeeplinkUnsupported = computed(
  () => !selectedRoute.value || !ccSwitchProviderDeeplinkSupported(ccsImportApp.value)
)

const ccsImportModelMissing = computed(
  () => ccSwitchModelRequired(ccsImportApp.value) && !ccsImportModel.value.trim()
)

const ccsModelOptions = computed(() => {
  const values = [...ccsAvailableModels.value]
  const current = ccsImportModel.value.trim()
  if (current && !values.includes(current)) {
    values.unshift(current)
  }
  return values.map((value) => ({ value, label: value }))
})

function applyCcsModelDefault() {
  ccsImportModel.value = ccsAvailableModels.value.length
    ? pickCcSwitchModel(defaultCcSwitchModel(ccsImportApp.value), ccsAvailableModels.value)
    : ''
}

const discoveryBase = computed(() => selectedRoute.value
  ? resolveCcSwitchEndpoint(selectedRoute.value.group.platform, ccsImportApp.value, props.baseUrl)
  : '')

watch([discoveryBase, () => props.apiKey], async ([base, key], _, onCleanup) => {
  ccsAvailableModels.value = []
  ccsImportModel.value = ''
  ccsModelsLoading.value = !!base
  if (!base) return

  const request = new AbortController()
  const timeout = window.setTimeout(() => request.abort(), 8000)
  let current = true
  onCleanup(() => {
    current = false
    window.clearTimeout(timeout)
    request.abort()
  })
  try {
    const ids = await fetchCcSwitchModels(base, key, request.signal)
    if (!current || request.signal.aborted) return
    ccsAvailableModels.value = ids.filter(validModelId)
    applyCcsModelDefault()
  } catch {
    // The model selector also accepts a manually entered model when discovery is unavailable.
  } finally {
    window.clearTimeout(timeout)
    if (current) ccsModelsLoading.value = false
  }
}, { immediate: true })

const onCcsAppChange = (value: string | number | boolean | null) => {
  const app = String(value)
  if (!isCcSwitchApp(app) || !props.routes.has(app)) return
  ccsImportApp.value = app
  applyCcsModelDefault()
}

const onCcsModelChange = (value: string | number | boolean | null) => {
  ccsImportModel.value = value == null ? '' : String(value)
}

function confirmCcsImport() {
  if (ccsModelsLoading.value || ccsImportDeeplinkUnsupported.value || ccsImportModelMissing.value) return
  const route = selectedRoute.value
  if (!route) return
  const app = ccsImportApp.value
  const model = ccsImportModel.value.trim()
  if (model && !validModelId(model)) {
    appStore.showError(t('keys.quick.invalidModel'))
    return
  }
  const usageScript = `({
    request: {
      url: (() => {
        const base = "{{baseUrl}}".split("#")[0];
        const queryAt = base.indexOf("?");
        const path = queryAt < 0 ? base : base.slice(0, queryAt);
        const query = queryAt < 0 ? "" : base.slice(queryAt);
        return path.replace(/\\/+$/, "").replace(/\\/v1(?:beta)?$/, "") + "/v1/usage" + query;
      })(),
      method: "GET",
      headers: { "Authorization": "Bearer {{apiKey}}" }
    },
    extractor: function(response) {
      const remaining = response?.remaining ?? response?.quota?.remaining ?? response?.balance;
      const unit = response?.unit ?? response?.quota?.unit ?? "USD";
      return {
        isValid: response?.is_active ?? response?.isValid ?? true,
        remaining,
        unit
      };
    }
  })`
  try {
    const link = buildCcSwitchImportDeeplink({
      baseUrl: props.baseUrl,
      platform: route.group.platform,
      apiFormat: route.apiFormat,
      providerName: props.siteName.trim() || 'Sub2API',
      apiKey: props.apiKey,
      usageScript, app, model
    })
    window.open(link, '_self')
    rememberClient('ccs', app)
  } catch {
    appStore.showError(t('keys.ccSwitchNotInstalled'))
  }
}
</script>
