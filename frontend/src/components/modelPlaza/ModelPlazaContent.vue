<template>
  <div class="model-plaza-content space-y-5">
    <header class="plaza-heading" :class="{ 'plaza-heading-embedded': embedded }">
      <h1>{{ t('modelPlaza.title') }}</h1>
      <p>{{ t('modelPlaza.description') }}</p>
    </header>

    <!-- 全局价格说明(管理员配置,Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description text-sm"
      v-html="descriptionHtml"
    ></div>

    <!-- 未登录提示 -->
    <p
      v-if="!isAuthenticated"
      class="plaza-hint"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="plaza-status plaza-status-loading" role="status" :aria-label="t('common.loading')">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="plaza-status plaza-status-error" role="alert"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <div class="plaza-catalog-search">
        <Icon name="search" size="sm" aria-hidden="true" />
        <input v-model="searchQuery" type="search" :placeholder="t('modelPlaza.list.searchPlaceholder')" :aria-label="t('modelPlaza.filters.modelLabel')" />
      </div>

      <div class="plaza-catalog-layout">
        <button type="button" class="plaza-mobile-filter-toggle" :aria-expanded="filtersOpen" aria-controls="plaza-catalog-filters" @click="filtersOpen = !filtersOpen">
          <Icon name="filter" size="sm" aria-hidden="true" />
          {{ t('modelPlaza.list.filters') }}
          <span v-if="hasActiveFilters" class="plaza-filter-dot" aria-hidden="true"></span>
          <Icon name="chevronDown" size="xs" :class="{ 'rotate-180': filtersOpen }" aria-hidden="true" />
        </button>
        <aside id="plaza-catalog-filters" class="plaza-catalog-sidebar" :class="{ 'is-open': filtersOpen }" :aria-label="t('modelPlaza.list.filters')">
          <div class="plaza-filter-heading">
            <h2>{{ t('modelPlaza.list.filters') }}</h2>
            <button v-if="hasActiveFilters" type="button" class="plaza-catalog-reset" data-testid="plaza-clear-filters" @click="resetFilters">{{ t('modelPlaza.filters.clearAll') }}</button>
          </div>
          <PlazaFilterBar
            :platforms="platforms"
            :groups="groupOptions"
            :platform="selectedPlatform"
            :group-id="selectedGroupId"
            :search="searchQuery"
            hide-search
            sidebar
            @update:platform="selectedPlatform = $event"
            @update:group-id="selectedGroupId = $event"
            @update:search="searchQuery = $event"
            @reset="resetFilters"
          />
          <div class="plaza-billing-filters">
            <h3>{{ t('modelPlaza.list.billingType') }}</h3>
            <div role="radiogroup" :aria-label="t('modelPlaza.list.billingType')" @keydown="plazaRadioKeyboard">
              <button v-for="mode in billingChoices" :key="mode.value" type="button" role="radio" :aria-checked="selectedBilling === mode.value" :tabindex="selectedBilling === mode.value ? 0 : -1" @click="selectedBilling = mode.value">{{ mode.label }}</button>
            </div>
          </div>
        </aside>
        <div class="plaza-catalog-results">
          <div ref="resultsToolbar" class="plaza-catalog-toolbar">
            <p class="plaza-catalog-count" aria-live="polite" role="status">{{ t('modelPlaza.list.catalogCount', { count: filteredEntries.length, total: allEntries.length }) }}</p>
            <div class="plaza-catalog-controls">
              <Select v-model="sortOrder" :options="sortOptions" :aria-label="t('modelPlaza.list.sort')" class="plaza-sort" />
              <div class="plaza-view-toggle" role="group" :aria-label="t('modelPlaza.list.view')">
                <button type="button" :aria-pressed="viewMode === 'grid'" :aria-label="t('modelPlaza.list.gridView')" @click="viewMode = 'grid'"><Icon name="grid" size="sm" /></button>
                <button type="button" :aria-pressed="viewMode === 'list'" :aria-label="t('modelPlaza.list.listView')" @click="viewMode = 'list'"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M3 4h14M3 10h14M3 16h14" /></svg></button>
              </div>
            </div>
          </div>
          <p class="plaza-catalog-price-hint">{{ t('modelPlaza.list.catalogPriceHint') }}</p>
          <div v-if="pageGroups.length" class="plaza-catalog-sections">
            <section v-for="section in pageGroups" :key="section.group.id" class="plaza-catalog-section" :data-group-id="section.group.id" :aria-labelledby="`plaza-group-${section.group.id}`">
              <header class="plaza-section-heading">
                <div class="plaza-section-title">
                  <h2 :id="`plaza-group-${section.group.id}`">{{ section.group.name }}</h2>
                  <span class="plaza-section-rate">{{ effectiveRate(section.group) }}x</span>
                  <span class="plaza-section-count">{{ t('modelPlaza.list.groupModelCount', { count: section.count }) }}</span>
                  <span v-if="section.group.is_exclusive" class="plaza-section-badge">{{ t('modelPlaza.badges.exclusive') }}</span>
                  <span v-if="section.group.subscription_type === 'subscription'" class="plaza-section-badge">{{ t('modelPlaza.badges.subscription') }}</span>
                  <span v-if="section.group.quality_status" class="plaza-section-badge" :class="{ 'plaza-section-warning': section.group.quality_status === 'suspect' }">{{ t(`modelPlaza.badges.quality.${section.group.quality_status}`) }}</span>
                </div>
                <p v-if="section.group.description">{{ section.group.description }}</p>
              </header>
              <div class="plaza-catalog" :class="`plaza-catalog-${viewMode}`">
                <PlazaCatalogCard v-for="entry in section.entries" :key="entry.key" :entry="entry" :view="viewMode" grouped />
              </div>
            </section>
          </div>
          <div v-else class="plaza-status">
            <p>{{ hasActiveFilters ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}</p>
            <button v-if="hasActiveFilters" type="button" class="btn btn-secondary mt-3" data-testid="plaza-empty-clear-filters" @click="resetFilters">{{ t('modelPlaza.filters.clearAll') }}</button>
          </div>
          <Pagination v-if="filteredEntries.length > PAGE_SIZE" :total="filteredEntries.length" :page="page" :page-size="PAGE_SIZE" :show-page-size-selector="false" @update:page="changePage" />
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaCatalogCard from './PlazaCatalogCard.vue'
import Select from '@/components/common/Select.vue'
import Pagination from '@/components/common/Pagination.vue'
import { buildModelCatalog, type PlazaCatalogEntry } from './modelPlazaCatalog'
import { modelProvider, providerLabel } from './modelPlazaProviders'
import { plazaRadioKeyboard } from './plazaRadioKeyboard'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const searchQuery = ref('')
const appliedSearchQuery = ref('')
const SEARCH_DEBOUNCE_MS = 120
const selectedBilling = ref('all')
const viewMode = ref<'grid' | 'list'>('grid')
const sortOrder = ref('name')
const filtersOpen = ref(false)
const page = ref(1)
const PAGE_SIZE = 24
const resultsToolbar = ref<HTMLElement | null>(null)
const billingChoices = computed(() => [
  { value: 'all', label: t('modelPlaza.filters.all') },
  { value: 'token', label: t('modelPlaza.list.tokenBilling') },
  { value: 'per_request', label: t('modelPlaza.table.perRequest') },
  { value: 'image', label: t('modelPlaza.table.perImage') },
  { value: 'video', label: t('modelPlaza.list.videoBilling') }
])
const sortOptions = computed(() => [
  { value: 'name', label: t('modelPlaza.list.nameAsc') },
  { value: 'name-desc', label: t('modelPlaza.list.nameDesc') },
  { value: 'provider', label: t('modelPlaza.list.byProvider') }
])

watch(searchQuery, (value, _, onCleanup) => {
  const query = value.trim().toLowerCase()
  if (!query) {
    appliedSearchQuery.value = ''
    return
  }
  const timer = setTimeout(() => { appliedSearchQuery.value = query }, SEARCH_DEBOUNCE_MS)
  onCleanup(() => clearTimeout(timer))
}, { flush: 'sync' })

const hasActiveFilters = computed(() => selectedPlatform.value !== 'all' || selectedGroupId.value !== 'all' || searchQuery.value.trim() !== '' || selectedBilling.value !== 'all')
const resetFilters = () => {
  selectedPlatform.value = 'all'
  selectedGroupId.value = 'all'
  searchQuery.value = ''
  selectedBilling.value = 'all'
}

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const selectedGroups = computed(() => (props.response?.groups ?? [])
  .filter(group => selectedGroupId.value === 'all' || group.id === selectedGroupId.value))
const platforms = computed(() => [...new Set(selectedGroups.value.flatMap(group => group.models.map(modelProvider)))].sort())

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platforms: [...new Set(g.models.map(modelProvider))],
    modelCount: g.models.length,
    rate: effectiveRate(g)
  }))
)

watch(() => props.response, () => {
  if (selectedGroupId.value !== 'all' && !groupOptions.value.some(g => g.id === selectedGroupId.value)) selectedGroupId.value = 'all'
}, { flush: 'sync' })

// A group can always be selected; release a brand absent from its actual models.
watch(platforms, available => {
  if (selectedPlatform.value !== 'all' && !available.includes(selectedPlatform.value)) selectedPlatform.value = 'all'
}, { flush: 'sync' })

const filteredGroups = computed(() => {
  let groups = selectedGroups.value
  if (selectedPlatform.value !== 'all') {
    groups = groups.map(g => ({ ...g, models: g.models.filter(m => modelProvider(m) === selectedPlatform.value) })).filter(g => g.models.length > 0)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = appliedSearchQuery.value
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => {
        const provider = modelProvider(m)
        const label = provider === 'other' ? t('modelPlaza.filters.otherProviders') : providerLabel(provider)
        return m.name.toLowerCase().includes(q) || provider.includes(q) || label.toLowerCase().includes(q)
      }) }))
      .filter((g) => g.models.length > 0)
  }
  if (selectedBilling.value !== 'all') {
    groups = groups.map(g => ({ ...g, models: g.models.filter(m => (m.pricing?.billing_mode || 'token') === selectedBilling.value) })).filter(g => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})

const allEntries = computed(() => buildModelCatalog(props.response?.groups ?? []))
const filteredEntries = computed(() => filteredGroups.value.flatMap(group => buildModelCatalog([group]).sort((a, b) => {
  const nameCompare = a.name.localeCompare(b.name, undefined, { numeric: true })
  if (sortOrder.value === 'provider') return a.provider.localeCompare(b.provider) || nameCompare
  return (sortOrder.value === 'name-desc' ? -nameCompare : nameCompare) || a.provider.localeCompare(b.provider)
})))
const pageEntries = computed(() => filteredEntries.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
const pageGroups = computed(() => {
  const sections = new Map<number, { group: ModelPlazaGroup; entries: PlazaCatalogEntry[]; count: number }>()
  const counts = new Map<number, number>()
  for (const entry of filteredEntries.value) {
    const groupId = entry.offers[0]!.group.id
    counts.set(groupId, (counts.get(groupId) ?? 0) + 1)
  }
  for (const entry of pageEntries.value) {
    const group = entry.offers[0]!.group
    const section = sections.get(group.id) ?? { group, entries: [], count: counts.get(group.id) ?? 0 }
    section.entries.push(entry)
    sections.set(group.id, section)
  }
  return [...sections.values()]
})
watch([selectedPlatform, selectedGroupId, selectedBilling, appliedSearchQuery, sortOrder, () => props.response], () => { page.value = 1 }, { flush: 'sync' })

function changePage(next: number) {
  page.value = next
  resultsToolbar.value?.scrollIntoView({ block: 'start' })
}
</script>

<style scoped>
.model-plaza-content {
  min-width: 0;
  color: var(--ui-text-highlighted);
}

.plaza-heading h1 {
  font-size: clamp(22px, 3vw, 28px);
  line-height: 34px;
  font-weight: 600;
  letter-spacing: 0;
}

.plaza-heading p,
.plaza-hint {
  margin-top: 6px;
  color: var(--ui-text-muted);
  font-size: 13px;
}

.plaza-hint {
  display: flex;
  align-items: center;
  gap: 6px;
}

.plaza-status {
  padding: 32px 20px;
  border: 1px solid var(--ui-border);
  background: var(--ui-bg);
  border-radius: var(--radius-card);
  color: var(--ui-text-muted);
  text-align: center;
  font-size: 14px;
}

.plaza-status-error {
  border-style: solid;
  border-color: color-mix(in srgb, var(--ui-error) 25%, var(--ui-border));
  background: color-mix(in srgb, var(--ui-error) 7%, var(--ui-bg));
  color: var(--ui-error);
}

.plaza-catalog-search { position: relative; width: min(100%, 520px); }
.plaza-catalog-search > svg { position: absolute; top: 50%; left: 15px; transform: translateY(-50%); color: var(--ui-text-muted); pointer-events: none; }
.plaza-catalog-search input { display: block; width: 100%; min-height: 42px; padding: 10px 16px 10px 42px; border: 1px solid var(--ui-border); border-radius: 10px; background: var(--ui-bg); color: var(--ui-text-highlighted); font-size: 13px; }
.plaza-catalog-search input::placeholder { color: var(--ui-text-muted); }
.plaza-catalog-search input:focus-visible { outline: 2px solid var(--ui-primary); outline-offset: 2px; }
.plaza-catalog-layout { display: grid; grid-template-columns: 210px minmax(0, 1fr); align-items: start; gap: 20px; }
.plaza-catalog-sidebar { display: grid; gap: 22px; position: sticky; top: 84px; max-height: calc(100dvh - 104px); overflow-y: auto; overscroll-behavior: contain; min-width: 0; padding: 16px; border: 1px solid var(--ui-border); border-radius: var(--radius-card); background: var(--ui-bg); }
.plaza-filter-heading { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.plaza-filter-heading h2 { font-size: 13px; font-weight: 600; }
.plaza-catalog-reset { font-size: 11px; color: var(--ui-text-muted); min-height: 28px; }
.plaza-catalog-reset:hover { color: var(--ui-text-highlighted); }
.plaza-billing-filters { display: grid; gap: 10px; padding-top: 18px; border-top: 1px solid var(--ui-border); }
.plaza-billing-filters h3 { font-size: 12px; font-weight: 500; }
.plaza-billing-filters > div { display: flex; flex-wrap: wrap; gap: 6px; }
.plaza-billing-filters button { min-height: 28px; padding: 4px 8px; border: 1px solid var(--ui-border); border-radius: 6px; color: var(--ui-text-muted); font-size: 11px; }
.plaza-billing-filters button[aria-checked='true'] { background: var(--ui-bg-muted); color: var(--ui-text-highlighted); border-color: var(--ui-border-accented); }
.plaza-catalog-results { min-width: 0; }
.plaza-catalog-toolbar { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px 12px; min-height: 52px; padding: 8px 12px; border: 1px solid var(--ui-border); border-radius: var(--radius-card); background: var(--ui-bg); scroll-margin-top: 90px; }
.plaza-catalog-count { color: var(--ui-text-highlighted); font-size: 12px; }
.plaza-catalog-controls { display: flex; align-items: center; gap: 10px; }
.plaza-sort { width: 142px; }
.plaza-sort :deep(.select-trigger) { min-height: 34px; padding-block: 5px; font-size: 12px; border-radius: var(--radius-control); background: var(--ui-bg); }
.plaza-view-toggle { display: flex; gap: 2px; padding: 2px; border: 1px solid var(--ui-border); border-radius: 8px; }
.plaza-view-toggle button { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-chip); color: var(--ui-text-muted); }
.plaza-view-toggle button[aria-pressed='true'] { background: var(--ui-bg-muted); color: var(--ui-text-highlighted); }
.plaza-view-toggle svg { width: 14px; height: 14px; }
.plaza-catalog-price-hint { margin: 12px 0 16px; color: var(--ui-text-muted); font-size: 11px; line-height: 18px; }
.plaza-catalog { display: grid; gap: 14px; }
.plaza-catalog-sections { display: grid; gap: 28px; }
.plaza-catalog-section { min-width: 0; }
.plaza-section-heading { margin-bottom: 12px; padding-bottom: 8px; border-bottom: 1px solid var(--ui-border); }
.plaza-section-title { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.plaza-section-title h2 { font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
.plaza-section-rate, .plaza-section-count, .plaza-section-heading p { color: var(--ui-text-muted); font-size: 12px; }
.plaza-section-rate { font-variant-numeric: tabular-nums; white-space: nowrap; }
.plaza-section-heading p { margin-top: 6px; line-height: 1.6; white-space: pre-line; overflow-wrap: anywhere; }
.plaza-section-badge { padding: 2px 7px; border: 1px solid var(--ui-border); border-radius: 5px; color: var(--ui-text-muted); font-size: 10px; }
.plaza-section-warning {
  color: color-mix(in srgb, var(--ui-warning) 60%, var(--ui-text-highlighted));
  border-color: color-mix(in srgb, var(--ui-warning) 30%, var(--ui-border));
  background: color-mix(in srgb, var(--ui-warning) 9%, var(--ui-bg));
}
.plaza-catalog-grid { grid-template-columns: repeat(auto-fill, minmax(min(100%, max(280px, (100% - 28px) / 3)), 1fr)); }
.plaza-catalog-list { grid-template-columns: minmax(0, 1fr); gap: 8px; }
.plaza-mobile-filter-toggle { display: none; }
.plaza-filter-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--ui-primary); }
.plaza-catalog-results :deep(.table-pagination) { margin-top: 22px; padding-inline: 0; border-top: 0; background: transparent; }
.plaza-catalog-layout button:focus-visible { outline: 2px solid var(--ui-primary); outline-offset: 2px; }
@media (max-width: 1023px) {
  .plaza-catalog-layout { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .plaza-mobile-filter-toggle { display: inline-flex; justify-self: start; align-items: center; gap: 8px; min-height: 44px; padding: 8px 12px; border: 1px solid var(--ui-border); border-radius: 8px; color: var(--ui-text-highlighted); font-size: 12px; }
  .plaza-catalog-sidebar { display: none; position: static; max-height: none; }
  .plaza-catalog-sidebar.is-open { display: grid; }
}
@media (max-width: 639px) {
  .plaza-catalog-grid { grid-template-columns: minmax(0, 1fr); }
  .plaza-catalog-controls { gap: 6px; }
  .plaza-catalog-toolbar { flex-wrap: wrap; }
  .plaza-sort { width: 134px; }
  .plaza-catalog-search { margin-bottom: 20px; }
  .plaza-catalog-search input { min-height: 44px; }
  .plaza-view-toggle button { width: 40px; height: 40px; }
  .plaza-sort :deep(.select-trigger) { min-height: 44px; }
  .plaza-billing-filters button, .plaza-catalog-reset { min-height: 44px; }
}



.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}

.plaza-heading {
  padding: 0 0 14px;
  border-bottom: 1px solid var(--ui-border);
}
.model-plaza-content > .plaza-heading:not(.plaza-heading-embedded) {
  min-height: auto;
  margin-bottom: 0;
  padding-block: 0 14px;
}
.plaza-heading h1, .plaza-hint { overflow-wrap: anywhere; }
.plaza-hint {
  padding: 10px 12px;
  border: 1px solid var(--ui-border);
  border-radius: var(--radius-control);
  background: var(--ui-bg-muted);
}
.plaza-hint > svg { flex-shrink: 0; color: var(--ui-primary); }
.plaza-status-loading { display: grid; min-height: 240px; place-items: center; }
.plaza-description {
  min-width: 0;
  padding: 12px 16px;
  border: 1px solid var(--ui-border);
  border-radius: var(--radius-card);
  background: var(--ui-bg);
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.plaza-catalog-sidebar .plaza-catalog-reset { color: var(--ui-primary); }
.plaza-billing-filters button[aria-checked='true'],
.plaza-view-toggle button[aria-pressed='true'] {
  color: var(--ui-primary);
  background: color-mix(in srgb, var(--ui-primary) 11%, var(--ui-bg));
}
@media (max-width: 480px) {
  .plaza-catalog-controls { flex-wrap: wrap; gap: 6px; }
}
</style>
