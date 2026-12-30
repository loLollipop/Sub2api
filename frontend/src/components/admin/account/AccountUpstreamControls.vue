<template>
  <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 px-3 py-2 dark:border-dark-700">
    <p class="text-xs text-gray-600 dark:text-gray-300">
      <template v-if="activeHost">
        {{ t('admin.accounts.upstreamGrouping.filteredScopeSummary', { host: hostLabel(activeHost), total }) }}
      </template>
      <template v-else-if="shown < total">
        {{ t('admin.accounts.upstreamGrouping.pageScopeSummary', { groups: groups.length, shown, total }) }}
      </template>
      <template v-else>
        {{ t('admin.accounts.upstreamGrouping.allScopeSummary', { groups: groups.length, total }) }}
      </template>
    </p>
    <div class="flex flex-wrap items-center gap-2">
      <Select
        v-if="grouped"
        class="w-60 max-w-full"
        :model-value="activeHost || null"
        :options="locatorOptions"
        :placeholder="t('admin.accounts.upstreamGrouping.locatePlaceholder')"
        :search-placeholder="t('admin.accounts.upstreamGrouping.locateSearchPlaceholder')"
        :aria-label="t('admin.accounts.upstreamGrouping.locateAriaLabel')"
        :empty-text="t('admin.accounts.upstreamGrouping.locateEmpty')"
        :loading="catalogLoading"
        :disabled="busy"
        searchable
        creatable
        @update:model-value="locate"
      />
      <button v-if="activeHost" type="button" class="btn btn-secondary px-2 py-1 text-xs" :disabled="busy" @click="emit('locate', '')">
        {{ t('admin.accounts.upstreamGrouping.clearFilter') }}
      </button>
      <button v-if="grouped && groups.length > 0" type="button" class="btn btn-secondary px-2 py-1 text-xs" :disabled="busy" @click="emit('toggleAll')">
        {{ t(allCollapsed ? 'admin.accounts.upstreamGrouping.expandAll' : 'admin.accounts.upstreamGrouping.collapseAll') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AccountUpstreamHostSummary } from '@/api/admin/accounts'
import Select from '@/components/common/Select.vue'
import { normalizeUpstreamLocatorInput, UPSTREAM_DEFAULT_GROUP_KEY, type AccountUpstreamGroup } from '@/utils/accountUpstreamGroup'

const props = defineProps<{
  grouped: boolean
  activeHost: string
  groups: AccountUpstreamGroup[]
  shown: number
  total: number
  allCollapsed: boolean
  busy: boolean
  filters: Parameters<typeof adminAPI.accounts.listUpstreamHosts>[0]
  refreshKey: number
}>()
const emit = defineEmits<{
  locate: [key: string]
  toggleAll: []
}>()
const { t } = useI18n()
const hostLabel = (key: string) => key === UPSTREAM_DEFAULT_GROUP_KEY ? t('admin.accounts.upstreamGrouping.defaultHost') : key
const catalog = ref<AccountUpstreamHostSummary[] | null>(null)
const catalogLoading = ref(false)
const locate = (value: string | number | boolean | null) => {
  if (typeof value !== 'string') return
  const host = normalizeUpstreamLocatorInput(value)
  if (host) emit('locate', host)
}

watch(
  () => [props.grouped, props.filters, props.refreshKey] as const,
  async ([grouped, filters], _, onCleanup) => {
    catalog.value = null
    catalogLoading.value = false
    if (!grouped || typeof adminAPI.accounts.listUpstreamHosts !== 'function') return
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    catalogLoading.value = true
    try {
      const response = await adminAPI.accounts.listUpstreamHosts(filters, { signal: controller.signal })
      if (!controller.signal.aborted) catalog.value = response.items
    } catch (error) {
      if (!controller.signal.aborted) console.error('Failed to load upstream host catalog:', error)
    } finally {
      if (!controller.signal.aborted) catalogLoading.value = false
    }
  },
  { immediate: true }
)

const locatorOptions = computed(() => {
  const hosts = new Map<string, number | null>(
    props.groups.map(group => [group.key, group.accounts.length])
  )
  for (const host of catalog.value ?? []) hosts.set(host.key, host.account_count)
  if (props.activeHost && !hosts.has(props.activeHost)) hosts.set(props.activeHost, null)
  return [...hosts].map(([value, count]) => ({
    value,
    label: count === null ? hostLabel(value) : hostLabel(value) + ' · ' + t('admin.accounts.upstreamGrouping.accountCount', { count })
  }))
})
</script>
