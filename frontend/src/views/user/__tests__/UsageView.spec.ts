import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'

import UsageView from '../UsageView.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import UsageTable from '@/components/admin/usage/UsageTable.vue'

const {
  query,
  getStats,
  getDashboardModels,
  getDashboardSnapshotV2,
  listMyErrorRequests,
  list,
  getAvailable,
  showError,
  showWarning,
  showSuccess,
  showInfo,
} = vi.hoisted(() => ({
  query: vi.fn(),
  getStats: vi.fn(),
  getDashboardModels: vi.fn(),
  getDashboardSnapshotV2: vi.fn(),
  listMyErrorRequests: vi.fn(),
  list: vi.fn(),
  getAvailable: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn(),
  showSuccess: vi.fn(),
  showInfo: vi.fn(),
}))

const desktopMatches = ref(false)
vi.mock('@vueuse/core', async () => ({
  ...await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core'),
  useMediaQuery: () => desktopMatches,
}))

const messages: Record<string, string> = {
  'admin.dashboard.timeRange': 'Time range',
  'admin.dashboard.granularity': 'Granularity',
  'admin.dashboard.day': 'Day',
  'admin.dashboard.hour': 'Hour',
  'admin.users.columnSettings': 'Columns',
  'admin.usage.group': 'Group',
  'admin.usage.billingType': 'Billing type',
  'admin.usage.billingMode': 'Billing mode',
  'admin.usage.allTypes': 'All types',
  'admin.usage.allBillingTypes': 'All billing types',
  'admin.usage.billingTypeBalance': 'Balance',
  'admin.usage.billingTypeSubscription': 'Subscription',
  'admin.usage.allBillingModes': 'All billing modes',
  'admin.usage.billingModeToken': 'Token',
  'admin.usage.billingModePerRequest': 'Per request',
  'admin.usage.billingModeImage': 'Image',
  'admin.usage.allGroups': 'All groups',
  'admin.usage.allModels': 'All models',
  'usage.allApiKeys': 'All API Keys',
  'usage.title': 'Usage',
  'usage.errors.allKeys': 'All API Keys',
  'usage.tabs.usage': 'Usage records',
  'usage.tabs.errors': 'Error records',
  'usage.apiKeyFilter': 'API Key',
  'usage.model': 'Model',
  'usage.type': 'Type',
  'usage.ws': 'WS',
  'usage.stream': 'Stream',
  'usage.sync': 'Sync',
  'usage.compactionFilter': 'Request Kind',
  'usage.allCompactionTypes': 'All Requests',
  'usage.compactionOnly': 'Compaction Only',
  'usage.exporting': 'Exporting',
  'usage.exportCsv': 'Export CSV',
  'usage.failedToLoad': 'Failed to load',
  'usage.noDataToExport': 'No data',
  'usage.preparingExport': 'Preparing export',
  'usage.exportSuccess': 'Export success',
  'usage.exportFailed': 'Export failed',
  'common.refresh': 'Refresh',
  'common.reset': 'Reset',
}

vi.mock('@/api', () => ({
  usageAPI: {
    query,
    queryExport: query,
    getStats,
    getDashboardModels,
    getDashboardSnapshotV2,
    listMyErrorRequests,
  },
  keysAPI: {
    list,
  },
  userGroupsAPI: {
    getAvailable,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError, showWarning, showSuccess, showInfo,
    cachedPublicSettings: { allow_user_view_error_requests: true },
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

const simpleStub = { template: '<div><slot /></div>' }
const chartStub = { template: '<div />' }

const usageLog = {
  id: 1,
  request_id: 'req-user-export',
  actual_cost: 0.092883,
  total_cost: 0.092883,
  rate_multiplier: 1,
  service_tier: 'priority',
  input_cost: 0.020285,
  output_cost: 0.00303,
  cache_creation_cost: 0.000001,
  cache_read_cost: 0.069568,
  input_tokens: 4057,
  output_tokens: 101,
  cache_creation_tokens: 4,
  cache_read_tokens: 278272,
  cache_creation_5m_tokens: 0,
  cache_creation_1h_tokens: 0,
  image_count: 0,
  image_size: null,
  first_token_ms: 12,
  duration_ms: 345,
  created_at: '2026-03-08T00:00:00Z',
  model: 'gpt-5.4',
  reasoning_effort: null,
  ip_address: '203.0.113.10',
  api_key: { name: 'demo-key' },
  billing_mode: 'token',
  request_type: 'sync',
  stream: false,
  native_compaction_v2: false,
}

function mountUsageView(attachTo?: HTMLElement) {
  return mount(UsageView, {
    attachTo,
    global: {
      stubs: {
        AppLayout: simpleStub,
        Pagination: true,
        Select: true,
        DateRangePicker: true,
        Icon: true,
        UsageStatsCards: chartStub,
        UsageTable: chartStub,
        UserErrorRequestsTable: chartStub,
        ModelDistributionChart: chartStub,
        GroupDistributionChart: chartStub,
        EndpointDistributionChart: chartStub,
        TokenUsageTrend: chartStub,
      },
    },
  })
}

describe('user UsageView', () => {

  it('shows summary totals before endpoint statistics and never replaces them with the endpoint response', async () => {
    const pending: { scope: string; resolve: (value: unknown) => void }[] = []
    getStats.mockImplementation((params: { scope: string }) => new Promise(resolve => {
      pending.push({ scope: params.scope, resolve })
    }))
    const wrapper = mountUsageView()
    await flushPromises()
    const vm = wrapper.vm as unknown as {
      usageStats: { total_requests: number } | null
      inboundEndpointStats: { endpoint: string }[]
      statsLoading: boolean
      endpointStatsLoading: boolean
    }
    expect(pending.map(request => request.scope).sort()).toEqual(['endpoints', 'summary'])
    pending.find(request => request.scope === 'summary')!.resolve({ total_requests: 7 })
    await flushPromises()
    expect(vm.usageStats?.total_requests).toBe(7)
    expect(vm.statsLoading).toBe(false)
    expect(vm.endpointStatsLoading).toBe(true)
    pending.find(request => request.scope === 'endpoints')!.resolve({ endpoints: [{ endpoint: '/v1/messages' }] })
    await flushPromises()
    expect(vm.usageStats?.total_requests).toBe(7)
    expect(vm.inboundEndpointStats[0].endpoint).toBe('/v1/messages')
    expect(vm.endpointStatsLoading).toBe(false)
    wrapper.unmount()
  })

  it('keeps both latest statistics scopes when old filter responses finish later', async () => {
    const pending: { scope: string; model: string; resolve: (value: unknown) => void }[] = []
    getStats.mockImplementation((params: { scope: string; model: string }) => new Promise(resolve => {
      pending.push({ scope: params.scope, model: params.model, resolve })
    }))
    const wrapper = mountUsageView()
    await flushPromises()
    const vm = wrapper.vm as unknown as {
      filters: { model: string }
      applyFilters: () => void
      usageStats: { total_requests: number } | null
      inboundEndpointStats: { endpoint: string }[]
    }
    vm.filters.model = 'latest'
    vm.applyFilters()
    await flushPromises()
    const complete = (request: typeof pending[number], requests: number, endpoint: string) =>
      request.resolve(request.scope === 'summary' ? { total_requests: requests } : { endpoints: [{ endpoint }] })
    pending.filter(request => request.model === 'latest').forEach(request => complete(request, 11, 'latest'))
    await flushPromises()
    pending.filter(request => request.model !== 'latest').forEach(request => complete(request, 99, 'stale'))
    await flushPromises()
    expect(vm.usageStats?.total_requests).toBe(11)
    expect(vm.inboundEndpointStats.map(endpoint => endpoint.endpoint)).toEqual(['latest'])
    wrapper.unmount()
  })


  it('clears summary totals for a new filter and shows unavailable if that summary fails', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    getStats.mockResolvedValue({ total_requests: 17 })
    const wrapper = mountUsageView()
    await flushPromises()
    let fail!: (error: Error) => void
    getStats.mockImplementation(params => params.scope === 'summary'
      ? new Promise((_, reject) => { fail = reject })
      : Promise.resolve({ endpoints: [] }))
    const vm = wrapper.vm as unknown as { filters: { model: string }; applyFilters: () => void; usageStats: unknown; statsLoading: boolean }
    vm.filters.model = 'new-filter'
    vm.applyFilters()
    await flushPromises()
    expect(vm.usageStats).toBeNull()
    expect(vm.statsLoading).toBe(true)
    expect(wrapper.find('.usage-stats-strip [role="status"]').exists()).toBe(false)
    fail(new Error('fixture summary unavailable'))
    await flushPromises()
    expect(vm.usageStats).toBeNull()
    expect(vm.statsLoading).toBe(false)
    expect(wrapper.get('.usage-stats-strip [role="status"]').text()).toBe('usage.statsUnavailable')
    wrapper.unmount()
    log.mockRestore()
  })

  it('clears old error rows after the latest error query fails', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountUsageView()
    await flushPromises()
    const vm = wrapper.vm as unknown as { loadErrors: () => Promise<void>; errorRows: { request_id: string }[]; errorTotal: number; errorLoading: boolean }
    listMyErrorRequests.mockResolvedValueOnce({ items: [{ request_id: 'previous' }], total: 1 })
    await vm.loadErrors()
    expect(vm.errorRows).toHaveLength(1)
    listMyErrorRequests.mockRejectedValueOnce(new Error('fixture errors unavailable'))
    await vm.loadErrors()
    expect(vm.errorRows).toEqual([])
    expect(vm.errorTotal).toBe(0)
    expect(vm.errorLoading).toBe(false)
    wrapper.unmount()
    log.mockRestore()
  })

  it('prioritizes token counts, billing and latency before secondary columns', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    const vm = wrapper.vm as unknown as { visibleColumns: { key: string }[] }
    expect(vm.visibleColumns.slice(0, 6).map(column => column.key)).toEqual([
      'api_key', 'model', 'reasoning_effort', 'tokens', 'cost', 'latency',
    ])
    wrapper.unmount()
  })

  it('keeps the latest error filters and loading state when requests finish out of order', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    expect(wrapper.find('.usage-analysis-disclosure').exists()).toBe(false)
    expect(wrapper.find('.usage-detail-workspace').exists()).toBe(false)
    expect(wrapper.get('.usage-range-card').find('date-range-picker-stub').exists()).toBe(true)
    expect(wrapper.get('.signal-log-filters').element.nextElementSibling).toBe(wrapper.get('.usage-record-toolbar').element)
    expect(Array.from(wrapper.get('.signal-usage-chart-grid').element.children).map(child => child.getAttribute('model-stats') !== null ? 'model' : child.getAttribute('group-stats') !== null ? 'group' : child.getAttribute('endpoint-stats') !== null ? 'endpoint' : 'trend')).toEqual(['model', 'group', 'endpoint', 'trend'])
    const pending: { resolve: (value: unknown) => void; signal: AbortSignal }[] = []
    listMyErrorRequests.mockImplementation((_params, options) => new Promise(resolve => {
      pending.push({ resolve, signal: options.signal })
    }))
    const errorsTab = wrapper.findAll('button').find(button => button.text() === 'Error records')!
    await errorsTab.trigger('click')
    await flushPromises()
    const selects = wrapper.findAllComponents(Select)
    // Changing an error filter triggers another request while the first is pending.
    const vm = wrapper.vm as unknown as { errorFilter: { model: string }; loadErrors: () => Promise<void>; errorLoading: boolean; errorRows: { request_id: string }[]; errorTotal: number }
    expect(selects.length).toBeGreaterThan(0)
    vm.errorFilter.model = 'latest'
    void vm.loadErrors()
    await flushPromises()
    expect(pending.length).toBeGreaterThanOrEqual(2)
    const latest = pending.at(-1)!
    pending[0].resolve({ items: [{ request_id: 'stale' }], total: 99 })
    await flushPromises()
    expect(pending[0].signal.aborted).toBe(true)
    expect(vm.errorLoading).toBe(true)
    latest.resolve({ items: [{ request_id: 'latest' }], total: 1 })
    await flushPromises()
    expect(vm.errorRows.map(row => row.request_id)).toEqual(['latest'])
    expect(vm.errorTotal).toBe(1)
    expect(vm.errorLoading).toBe(false)
    wrapper.unmount()
  })

  it('aborts an error request on unmount without reporting a stale failure', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    let rejectRequest!: (error: Error) => void
    let signal!: AbortSignal
    listMyErrorRequests.mockImplementationOnce((_params, options) => {
      signal = options.signal
      return new Promise((_, reject) => { rejectRequest = reject })
    })
    await wrapper.findAll('button').find(button => button.text() === 'Error records')!.trigger('click')
    await flushPromises()
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    showError.mockClear()
    rejectRequest(new Error('late failure'))
    await flushPromises()
    expect(showError).not.toHaveBeenCalled()
  })

  it('contains the records toolbar and exposes an inflight failure with a working retry', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    query.mockImplementation(params => params.inflight_only
      ? Promise.reject(new Error('temporary failure'))
      : Promise.resolve({ items: [], total: 0 }))
    const vm = wrapper.vm as any
    vm.toggleInflight()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('usage.inflightLoadFailed')
    expect(wrapper.find('[data-testid="inflight-empty"]').exists()).toBe(false)
    query.mockResolvedValue({ items: [], total: 0 })
    await wrapper.get('[data-testid="inflight-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="inflight-empty"]').exists()).toBe(true)
    expect(wrapper.get('.usage-record-workspace .usage-record-toolbar').exists()).toBe(true)
    expect(wrapper.get('.usage-record-workspace .signal-log-filters').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps latest completed logs when an older silent response arrives', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    let resolveOld!: (value: unknown) => void
    let oldSignal!: AbortSignal
    query.mockImplementation((params, options) => {
      if (params.inflight_only) return Promise.resolve({ items: [], total: 0 })
      if (params.model === 'latest') return Promise.resolve({ items: [{ id: 2, request_id: 'latest' }], total: 1 })
      oldSignal = options.signal
      return new Promise(resolve => { resolveOld = resolve })
    })
    const vm = wrapper.vm as any
    void vm.loadLogs(true)
    vm.filters.model = 'latest'
    vm.applyFilters()
    await flushPromises()
    resolveOld({ items: [{ id: 1, request_id: 'stale' }], total: 99 })
    await flushPromises()
    expect(oldSignal.aborted).toBe(false)
    expect(vm.usageLogs.map((row: { request_id: string }) => row.request_id)).toEqual(['latest'])
    expect(vm.pagination.total).toBe(1)
    wrapper.unmount()
  })

  it('appends the next inflight page for unchanged filters', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    query.mockImplementation(params => {
      if (!params.inflight_only) return Promise.resolve({ items: [], total: 0 })
      return Promise.resolve({ items: [{ id: -params.page, request_id: `page-${params.page}` }], total: 2 })
    })
    const vm = wrapper.vm as any
    vm.toggleInflight()
    await flushPromises()
    vm.loadMoreInflight()
    await flushPromises()
    expect(vm.inflightRows.map((row: { request_id: string }) => row.request_id)).toEqual(['page-1', 'page-2'])
    expect(vm.inflightPage).toBe(2)
    expect(vm.inflightHasMore).toBe(false)
    wrapper.unmount()
  })

  it('discards inflight responses from old filters and aborts their request', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    let resolveOld!: (value: unknown) => void
    let oldSignal!: AbortSignal
    query.mockImplementation((params, options) => {
      if (!params.inflight_only) return Promise.resolve({ items: [], total: 0 })
      if (params.model === 'latest') return Promise.resolve({ items: [{ id: -2, request_id: 'latest' }], total: 1 })
      oldSignal = options.signal
      return new Promise(resolve => { resolveOld = resolve })
    })
    const vm = wrapper.vm as any
    vm.toggleInflight()
    vm.filters.model = 'latest'
    vm.applyFilters()
    await flushPromises()
    resolveOld({ items: [{ id: -1, request_id: 'stale' }], total: 1 })
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    expect(vm.inflightRows.map((row: { request_id: string }) => row.request_id)).toEqual(['latest'])
    wrapper.unmount()
  })

  it('discards an old inflight append after refresh replaces the list', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    let resolveAppend!: (value: unknown) => void
    let latest = false
    query.mockImplementation(params => {
      if (!params.inflight_only) return Promise.resolve({ items: [], total: 0 })
      if (params.page === 2) return new Promise(resolve => { resolveAppend = resolve })
      return Promise.resolve({ items: [{ id: latest ? -3 : -1, request_id: latest ? 'refreshed' : 'first' }], total: 20 })
    })
    const vm = wrapper.vm as any
    vm.toggleInflight()
    await flushPromises()
    vm.loadMoreInflight()
    latest = true
    vm.refreshData()
    await flushPromises()
    resolveAppend({ items: [{ id: -2, request_id: 'stale-append' }], total: 20 })
    await flushPromises()
    expect(vm.inflightRows.map((row: { request_id: string }) => row.request_id)).toEqual(['refreshed'])
    expect(vm.inflightPage).toBe(1)
    wrapper.unmount()
  })
  beforeEach(() => {
    desktopMatches.value = false
    query.mockReset()
    getStats.mockReset()
    getDashboardModels.mockReset()
    getDashboardSnapshotV2.mockReset()
    listMyErrorRequests.mockReset()
    list.mockReset()
    getAvailable.mockReset()
    showError.mockReset()
    showWarning.mockReset()
    showSuccess.mockReset()
    showInfo.mockReset()

    query.mockResolvedValue({ items: [usageLog], total: 1, pages: 1 })
    getStats.mockResolvedValue({
      total_requests: 1,
      total_input_tokens: 10,
      total_output_tokens: 20,
      total_cache_tokens: 0,
      total_tokens: 30,
      total_cost: 0.1,
      total_actual_cost: 0.08,
      average_duration_ms: 12,
      endpoints: [],
      upstream_endpoints: [],
      endpoint_paths: [],
    })
    getDashboardModels.mockResolvedValue({
      models: [{ model: 'gpt-5.4', requests: 1, input_tokens: 10, output_tokens: 20, cache_creation_tokens: 0, cache_read_tokens: 0, total_tokens: 30, cost: 0.1, actual_cost: 0.08 }],
      start_date: '2026-03-08',
      end_date: '2026-03-08',
    })
    getDashboardSnapshotV2.mockResolvedValue({
      generated_at: '2026-03-08T00:00:00Z',
      start_date: '2026-03-08',
      end_date: '2026-03-08',
      granularity: 'hour',
      trend: [],
      groups: [],
    })
    listMyErrorRequests.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    list.mockResolvedValue({ items: [{ id: 1, name: 'demo-key' }], total: 1, page: 1, page_size: 100, pages: 1 })
    getAvailable.mockResolvedValue([{ id: 1, name: 'default' }])
  })


  it('collapses secondary mobile filters, preserves zero/false values and adapts to desktop and tabs', async () => {
    const wrapper = mountUsageView(document.body)
    await flushPromises()
    const vm = wrapper.vm as unknown as {
      filters: { model: string; group_id: number; native_compaction_v2: boolean; billing_type: number }
      errorFilter: { category: string; status_code: number }
    }
    const toggle = () => wrapper.get('[data-testid="usage-secondary-filters-toggle"]')
    const secondary = () => wrapper.get('#usage-secondary-filters')
    expect(toggle().attributes('aria-expanded')).toBe('false')
    expect(toggle().attributes('aria-controls')).toBe('usage-secondary-filters')
    expect(secondary().isVisible()).toBe(false)
    expect(secondary().findAllComponents(Select)).toHaveLength(6)
    expect(wrapper.get('#usage-request-id').isVisible()).toBe(true)
    vm.filters.group_id = 0
    vm.filters.native_compaction_v2 = false
    vm.filters.billing_type = 0
    await wrapper.vm.$nextTick()
    expect(toggle().text()).toContain('(3)')
    await toggle().trigger('click')
    expect(secondary().isVisible()).toBe(true)
    expect(toggle().attributes('aria-expanded')).toBe('true')
    await toggle().trigger('click')
    expect(document.activeElement).toBe(toggle().element)
    expect(vm.filters.native_compaction_v2).toBe(false)
    expect(vm.filters.group_id).toBe(0)
    desktopMatches.value = true
    await wrapper.vm.$nextTick()
    expect(secondary().isVisible()).toBe(true)
    expect(wrapper.find('[data-testid="usage-secondary-filters-toggle"]').exists()).toBe(false)
    desktopMatches.value = false
    await wrapper.vm.$nextTick()
    expect(secondary().isVisible()).toBe(false)
    await wrapper.findAll('button').find(button => button.text() === 'Error records')!.trigger('click')
    await flushPromises()
    expect(secondary().findAllComponents(Select)).toHaveLength(3)
    expect(toggle().text()).toContain('(0)')
    vm.errorFilter.category = 'quota'
    vm.errorFilter.status_code = 0
    await wrapper.vm.$nextTick()
    expect(toggle().text()).toContain('(2)')
    await wrapper.findAll('button').find(button => button.text() === 'Usage records')!.trigger('click')
    expect(toggle().text()).toContain('(3)')
    wrapper.unmount()
  })

  it('preserves named toolbar commands and a semantic page heading', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Usage')
    const columns = wrapper.get('button[aria-label="Columns"]')
    expect(columns.attributes('aria-expanded')).toBe('false')
    await columns.trigger('click')
    expect(columns.attributes('aria-expanded')).toBe('true')
    query.mockClear()
    await wrapper.get('button[aria-label="Refresh"]').trigger('click')
    await flushPromises()
    expect(query).toHaveBeenCalled()
    expect(wrapper.get('button[aria-label="Reset"]').attributes('title')).toBe('Reset')
    expect(wrapper.findAll('button').some(button => button.text().includes('Export CSV'))).toBe(true)
    wrapper.unmount()
  })

  it('loads logs, stats, model stats, and snapshot on first render', async () => {
    mountUsageView()
    await flushPromises()

    expect(query).toHaveBeenCalled()
    expect(getStats).toHaveBeenCalled()
    expect(getDashboardModels).toHaveBeenCalled()
    expect(getDashboardSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
      include_trend: true,
      include_model_stats: false,
      include_group_stats: true,
    }))
    expect(list).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenCalledWith(1, 100)
    expect(getAvailable).toHaveBeenCalled()
  })

  it('includes API keys after the first page in both record filters and queries by the selected key', async () => {
    const firstPageKeys = Array.from({ length: 100 }, (_, index) => ({
      id: index + 1,
      name: `key-${index + 1}`,
    }))
    const laterKey = { id: 101, name: 'key-from-second-page' }
    list
      .mockResolvedValueOnce({ items: firstPageKeys, total: 101, page: 1, page_size: 100, pages: 2 })
      .mockResolvedValueOnce({ items: [laterKey], total: 101, page: 2, page_size: 100, pages: 2 })

    const wrapper = mountUsageView()
    await flushPromises()

    expect(list.mock.calls).toEqual([[1, 100], [2, 100]])
    const usageKeySelect = wrapper.findAllComponents(Select).find((select) =>
      select.props('options').some((option: SelectOption) => option.label === 'All API Keys')
    )!
    expect(usageKeySelect.props('options')).toHaveLength(102)
    expect(usageKeySelect.props('options')).toContainEqual({ value: laterKey.id, label: laterKey.name })

    query.mockClear()
    usageKeySelect.vm.$emit('update:modelValue', laterKey.id)
    usageKeySelect.vm.$emit('change', laterKey.id)
    await flushPromises()

    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({ api_key_id: laterKey.id, page: 1 }),
      expect.anything()
    )

    await wrapper.findAll('button').find((button) => button.text() === 'Error records')!.trigger('click')
    await flushPromises()

    const errorKeySelect = wrapper.findAllComponents(Select).find((select) =>
      select.props('options').some((option: SelectOption) => option.label === 'All API Keys')
    )!
    expect(errorKeySelect.props('options')).toHaveLength(102)
    expect(errorKeySelect.props('options')).toContainEqual({ value: laterKey.id, label: laterKey.name })

    listMyErrorRequests.mockClear()
    errorKeySelect.vm.$emit('update:modelValue', laterKey.id)
    errorKeySelect.vm.$emit('change', laterKey.id)
    await flushPromises()

    expect(listMyErrorRequests).toHaveBeenCalledWith(
      expect.objectContaining({ api_key_id: laterKey.id, page: 1 }), expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
    expect(list).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('does not request another API key page when the user has no keys', async () => {
    list.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 100, pages: 0 })

    const wrapper = mountUsageView()
    await flushPromises()

    expect(list.mock.calls).toEqual([[1, 100]])
    const keySelect = wrapper.findAllComponents(Select).find((select) =>
      select.props('options').some((option: SelectOption) => option.label === 'All API Keys')
    )!
    expect(keySelect.props('options')).toEqual([{ value: null, label: 'All API Keys' }])
    expect(getAvailable).toHaveBeenCalled()
    wrapper.unmount()
  })

  it('stops loading API keys when a later page is empty despite an outdated page count', async () => {
    const firstPageKeys = Array.from({ length: 100 }, (_, index) => ({
      id: index + 1,
      name: `key-${index + 1}`,
    }))
    list
      .mockResolvedValueOnce({ items: firstPageKeys, total: 201, page: 1, page_size: 100, pages: 3 })
      .mockResolvedValueOnce({ items: [], total: 201, page: 2, page_size: 100, pages: 3 })

    const wrapper = mountUsageView()
    await flushPromises()

    expect(list.mock.calls).toEqual([[1, 100], [2, 100]])
    const keySelect = wrapper.findAllComponents(Select).find((select) =>
      select.props('options').some((option: SelectOption) => option.label === 'All API Keys')
    )!
    expect(keySelect.props('options')).toHaveLength(101)
    expect(keySelect.props('options')).toContainEqual({ value: 100, label: 'key-100' })
    wrapper.unmount()
  })

  it('propagates and resets the native compaction filter across page requests', async () => {
    const wrapper = mountUsageView()
    await flushPromises()

    expect((wrapper.vm as any).compactionOptions).toEqual([
      { value: null, label: 'All Requests' },
      { value: true, label: 'Compaction Only' },
    ])

    query.mockClear()
    getStats.mockClear()
    getDashboardModels.mockClear()
    getDashboardSnapshotV2.mockClear()

    ;(wrapper.vm as any).filters.native_compaction_v2 = true
    ;(wrapper.vm as any).applyFilters()
    await flushPromises()

    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({ native_compaction_v2: true }),
      expect.anything()
    )
    expect(getStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))
    expect(getDashboardModels).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))
    expect(getDashboardSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))

    query.mockClear()
    getStats.mockClear()
    getDashboardModels.mockClear()
    getDashboardSnapshotV2.mockClear()

    ;(wrapper.vm as any).resetFilters()
    await flushPromises()

    expect((wrapper.vm as any).filters.native_compaction_v2).toBeNull()
    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({ native_compaction_v2: null }),
      expect.anything()
    )
    expect(getStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
    expect(getDashboardModels).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
    expect(getDashboardSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
  })

  it('exports csv with current filters and without admin-only fields', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    ;(wrapper.vm as any).filters.native_compaction_v2 = true

    let exportedBlob: Blob | null = null
    let csvContent = ''
    const OriginalBlob = globalThis.Blob
    vi.stubGlobal('Blob', vi.fn((parts: BlobPart[], options?: BlobPropertyBag) => {
      csvContent = parts.map((part) => String(part)).join('')
      return new OriginalBlob(parts, options)
    }))
    const originalCreateObjectURL = window.URL.createObjectURL
    const originalRevokeObjectURL = window.URL.revokeObjectURL
    window.URL.createObjectURL = vi.fn((blob: Blob | MediaSource) => {
      exportedBlob = blob as Blob
      return 'blob:usage-export'
    }) as typeof window.URL.createObjectURL
    window.URL.revokeObjectURL = vi.fn(() => {}) as typeof window.URL.revokeObjectURL
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    await (wrapper.vm as any).exportToCSV()

    expect(exportedBlob).not.toBeNull()
    expect(query).toHaveBeenCalledWith(expect.objectContaining({
      page_size: 100,
      sort_by: 'created_at',
      sort_order: 'desc',
      native_compaction_v2: true,
    }), expect.objectContaining({ signal: expect.any(AbortSignal) }))
    expect(clickSpy).toHaveBeenCalled()
    expect(showSuccess).toHaveBeenCalled()
    expect(csvContent.startsWith('\uFEFF')).toBe(true)
    expect(csvContent.slice(1)).toBe([
      'Time,API Key Name,Model,Reasoning Effort,Inbound Endpoint,IP Address,Type,Billing Mode,Input Tokens,Output Tokens,Cache Read Tokens,Cache Creation Tokens,Rate Multiplier,Billed Cost,Original Cost,First Token (ms),Duration (ms)',
      '2026-03-08T00:00:00Z,demo-key,gpt-5.4,"\'-",,203.0.113.10,Sync,Token,4057,101,278272,4,1,0.09288300,0.09288300,12,345',
    ].join('\n'))
    expect(csvContent).toContain('IP Address')
    expect(csvContent).toContain('203.0.113.10')
    expect(csvContent).toContain('Billed Cost')
    expect(csvContent).toContain('Original Cost')
    expect(csvContent).not.toContain('Upstream Endpoint')
    expect(csvContent).not.toContain('account_cost')
    expect(csvContent).not.toContain('account_rate_multiplier')

    window.URL.createObjectURL = originalCreateObjectURL
    window.URL.revokeObjectURL = originalRevokeObjectURL
    vi.unstubAllGlobals()
    clickSpy.mockRestore()
  })

  it('exports cursor pages without private fields or offset pagination', async () => {
    const wrapper = mountUsageView()
    await flushPromises()
    query.mockClear()
    query.mockImplementation(params => params.cursor
      ? Promise.resolve({ items: [{ ...usageLog, id: 1 }], page_size: 1, has_more: false })
      : Promise.resolve({ items: [{ ...usageLog, id: 2 }], page_size: 1, has_more: true, next_cursor: 'snapshot-next' }))
    const originalCreateObjectURL = window.URL.createObjectURL
    const originalRevokeObjectURL = window.URL.revokeObjectURL
    window.URL.createObjectURL = vi.fn(() => 'blob:usage-export')
    window.URL.revokeObjectURL = vi.fn()
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    try {
      await (wrapper.vm as any).exportToCSV()
      expect(query).toHaveBeenCalledTimes(2)
      expect(query.mock.calls[0][0]).toMatchObject({ cursor_mode: true, page: 1, page_size: 100, include_inflight: false })
      expect(query.mock.calls[1][0]).toMatchObject({ cursor_mode: true, cursor: 'snapshot-next', page_size: 1, include_inflight: false })
      expect(query.mock.calls[1][0].page).toBeUndefined()
      expect(clickSpy).toHaveBeenCalledTimes(1)
      expect(showSuccess).toHaveBeenCalledWith('Export success')
      expect(showError).not.toHaveBeenCalled()
    } finally {
      window.URL.createObjectURL = originalCreateObjectURL
      window.URL.revokeObjectURL = originalRevokeObjectURL
      clickSpy.mockRestore()
      wrapper.unmount()
    }
  })

  it('keeps the initial filters, sort, and filename while exporting multiple pages', async () => {
    const pageResponse = {
      items: Array.from({ length: 50 }, (_, id) => ({ ...usageLog, id: id + 1 })),
      total: 101, pages: 3, page_size: 50
    }
    query.mockResolvedValue(pageResponse)
    const wrapper = mountUsageView()
    await flushPromises()

    const datePicker = wrapper.findComponent(DateRangePicker)
    datePicker.vm.$emit('change', { startDate: '2026-03-01', endDate: '2026-03-08', preset: null })
    await flushPromises()

    let resolveFirstPage!: (value: typeof pageResponse) => void
    const firstPage = new Promise<typeof pageResponse>((resolve) => { resolveFirstPage = resolve })
    query.mockClear()
    query.mockImplementation((params) => {
      if (params.include_inflight === false && params.page === 1 && params.start_date === '2026-03-01') return firstPage
      if (params.include_inflight === false && params.page === 2) return Promise.resolve({ ...pageResponse, items: Array.from({ length: 50 }, (_, index) => ({ ...usageLog, id: index + 51 })) })
      if (params.include_inflight === false && params.page === 3) return Promise.resolve({ ...pageResponse, items: [{ ...usageLog, id: 101 }] })
      return Promise.resolve(pageResponse)
    })
    const originalCreateObjectURL = window.URL.createObjectURL
    const originalRevokeObjectURL = window.URL.revokeObjectURL
    window.URL.createObjectURL = vi.fn(() => 'blob:usage-export')
    window.URL.revokeObjectURL = vi.fn()
    let filename = ''
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function () {
      filename = this.download
    })

    try {
      await wrapper.findAll('button').find((button) => button.text() === 'Export CSV')!.trigger('click')
      const initialParams = { ...query.mock.calls[0][0] }
      expect(initialParams).toMatchObject({
        page: 1, page_size: 100, start_date: '2026-03-01', end_date: '2026-03-08',
        sort_by: 'created_at', sort_order: 'desc',
      })

      const keySelect = wrapper.findAllComponents(Select).find((select) =>
        select.props('options').some((option: SelectOption) => option.label === 'All API Keys')
      )!
      keySelect.vm.$emit('update:modelValue', 1)
      keySelect.vm.$emit('change', 1)
      datePicker.vm.$emit('change', { startDate: '2026-04-01', endDate: '2026-04-08', preset: null })
      wrapper.findComponent(UsageTable).vm.$emit('sort', 'actual_cost', 'asc')
      await flushPromises()
      expect(query).toHaveBeenCalledWith(expect.objectContaining({
        api_key_id: 1, start_date: '2026-04-01', end_date: '2026-04-08',
        sort_by: 'actual_cost', sort_order: 'asc',
      }), expect.anything())

      resolveFirstPage(pageResponse)
      await flushPromises()

      const exportCalls = query.mock.calls.filter(([params]) => params.include_inflight === false && params.start_date === '2026-03-01' && params.page_size !== 20).map(([params]) => [params])
      expect.soft(exportCalls).toEqual([
        [initialParams],
        [{ ...initialParams, page: 2, page_size: 50, cursor_mode: undefined }],
        [{ ...initialParams, page: 3, page_size: 50, cursor_mode: undefined }],
      ])
      expect.soft(filename).toBe('usage_2026-03-01_to_2026-03-08.csv')
      expect(showSuccess).toHaveBeenCalledWith('Export success')
      expect(showError).not.toHaveBeenCalled()
    } finally {
      window.URL.createObjectURL = originalCreateObjectURL
      window.URL.revokeObjectURL = originalRevokeObjectURL
      clickSpy.mockRestore()
      wrapper.unmount()
    }
  })

  it('exports historical image rows with image billing mode derived from image_count', async () => {
    query.mockResolvedValue({
      items: [
        {
          ...usageLog,
          request_id: 'req-user-export-legacy-image',
          actual_cost: 0.2,
          total_cost: 0.2,
          input_cost: 0,
          output_cost: 0,
          cache_creation_cost: 0,
          cache_read_cost: 0,
          input_tokens: 0,
          output_tokens: 0,
          cache_creation_tokens: 0,
          cache_read_tokens: 0,
          image_count: 1,
          model: 'gpt-image-2',
          billing_mode: null,
          ip_address: null,
        },
      ],
      total: 1,
      pages: 1,
    })

    const wrapper = mountUsageView()
    await flushPromises()

    let csvContent = ''
    const OriginalBlob = globalThis.Blob
    vi.stubGlobal('Blob', vi.fn((parts: BlobPart[], options?: BlobPropertyBag) => {
      csvContent = parts.map((part) => String(part)).join('')
      return new OriginalBlob(parts, options)
    }))
    const originalCreateObjectURL = window.URL.createObjectURL
    const originalRevokeObjectURL = window.URL.revokeObjectURL
    window.URL.createObjectURL = vi.fn(() => 'blob:usage-export') as typeof window.URL.createObjectURL
    window.URL.revokeObjectURL = vi.fn(() => {}) as typeof window.URL.revokeObjectURL
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    await (wrapper.vm as any).exportToCSV()

    expect(csvContent).toContain('Billing Mode')
    expect(csvContent).toContain('Image')
    expect(csvContent).not.toContain(',Token,0,0,0,0,')

    window.URL.createObjectURL = originalCreateObjectURL
    window.URL.revokeObjectURL = originalRevokeObjectURL
    vi.unstubAllGlobals()
    clickSpy.mockRestore()
  })
})

const sliderDateRangeStub = (range: { startDate: string; endDate: string } | null) =>
  defineComponent({
    name: 'DateRangePicker',
    props: ['startDate', 'endDate', 'includeTime'],
    emits: ['update:startDate', 'update:endDate', 'change'],
    setup(_, { expose }) {
      expose({ refreshActivePreset: () => range })
      return () => null
    },
  })

describe('user UsageView refresh window', () => {
  beforeEach(() => {
    query.mockReset()
    getStats.mockReset()
    getDashboardModels.mockReset()
    getDashboardSnapshotV2.mockReset()
    list.mockReset()
    getAvailable.mockReset()
    query.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({})
    getDashboardModels.mockResolvedValue({ models: [] })
    getDashboardSnapshotV2.mockResolvedValue({ trend: [], groups: [] })
    list.mockResolvedValue({ items: [] })
    getAvailable.mockResolvedValue([])
  })

  const mountWithSlider = (stub: unknown) => mount(UsageView, {
    global: {
      stubs: {
        AppLayout: simpleStub,
        Pagination: true,
        Select: true,
        DateRangePicker: stub,
        Icon: true,
        UsageStatsCards: chartStub,
        UsageTable: chartStub,
        UserErrorRequestsTable: chartStub,
        ModelDistributionChart: chartStub,
        GroupDistributionChart: chartStub,
        EndpointDistributionChart: chartStub,
        TokenUsageTrend: chartStub,
      },
    },
  })

  it('slides an active preset window to now and reloads from page 1', async () => {
    const wrapper = mountWithSlider(sliderDateRangeStub({ startDate: '2026-10-17T10:44:00', endDate: '2026-10-17T10:44:00' }))
    await flushPromises()
    query.mockClear()
    ;(wrapper.vm as any).pagination.page = 3
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    expect(query).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, start_date: '2026-10-17T10:44:00', end_date: '2026-10-17T10:44:00' }),
      expect.anything(),
    )
    wrapper.unmount()
  })

  it('keeps a custom window untouched when refreshing', async () => {
    const wrapper = mountWithSlider(sliderDateRangeStub(null))
    await flushPromises()
    const initial = { ...(query.mock.calls.at(-1)?.[0] ?? {}) }
    query.mockClear()
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    const after = query.mock.calls.at(-1)?.[0] ?? {}
    expect(after.start_date).toBe(initial.start_date)
    expect(after.end_date).toBe(initial.end_date)
    expect(query).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})
