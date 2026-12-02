import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'

import UsageView from '../UsageView.vue'

const { list, exportList, getStats, getSnapshotV2, getById, getModelStats, listErrorLogs, routeQuery, aoaToSheet, sheetAddAoa, saveAs, xlsxWrite, sheetToCsv } = vi.hoisted(() => {
  vi.stubGlobal('localStorage', {
    getItem: vi.fn(() => null),
    setItem: vi.fn(),
    removeItem: vi.fn(),
  })

  return {
    list: vi.fn(),
		exportList: vi.fn(),
    getStats: vi.fn(),
    getSnapshotV2: vi.fn(),
    getById: vi.fn(),
    getModelStats: vi.fn(),
    listErrorLogs: vi.fn(),
    routeQuery: {} as Record<string, string>,
		aoaToSheet: vi.fn(() => ({})),
		sheetAddAoa: vi.fn(),
		saveAs: vi.fn(),
		xlsxWrite: vi.fn(() => new Uint8Array([1, 2, 3])),
    sheetToCsv: vi.fn(() => '"列,名","line1\nline2"\r\n'),
  }
})

const messages: Record<string, string> = {
  'admin.dashboard.timeRange': 'Time Range',
  'admin.dashboard.day': 'Day',
  'admin.dashboard.hour': 'Hour',
  'admin.usage.failedToLoadUser': 'Failed to load user',
	'admin.usage.requestId': 'Request ID',
	'admin.usage.upstreamRequestId': 'Upstream ID',
	'usage.requestedModel': 'Requested model',
	'usage.sentUpstreamModel': 'Sent upstream model',
	'usage.upstreamResponseModel': 'Upstream response model',
	'usage.upstreamModelMismatch': 'Upstream model mismatch',
	'common.yes': 'Yes',
	'common.no': 'No',
}

vi.mock('@/api/admin', () => ({
  adminAPI: {
    usage: {
      list,
      getStats,
    },
    dashboard: {
      getSnapshotV2,
      getModelStats,
    },
    users: {
      getById,
    },
  },
}))

vi.mock('@/api/admin/usage', () => ({
  adminUsageAPI: {
		list: exportList,
  },
}))

vi.mock('file-saver', () => ({ saveAs }))

vi.mock('xlsx', () => ({
	utils: {
		aoa_to_sheet: aoaToSheet,
		sheet_add_aoa: sheetAddAoa,
    sheet_to_csv: sheetToCsv,
		book_new: vi.fn(() => ({})),
		book_append_sheet: vi.fn(),
	},
	write: xlsxWrite,
}))

vi.mock('@/api/admin/ops', () => ({
  listErrorLogs,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showWarning: vi.fn(),
    showSuccess: vi.fn(),
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/utils/format', () => ({
  formatReasoningEffort: (value: string | null | undefined) => value ?? '-',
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

vi.mock('vue-router', () => ({
  useRoute: () => ({
    query: routeQuery
  })
}))

const AppLayoutStub = { template: '<div><slot /></div>' }
const UsageFiltersStub = defineComponent({
  setup(_, { expose }) {
    const userKeyword = ref('')
    let userSearchRevision = 0
    const setUserKeyword = (email: string) => {
      userSearchRevision += 1
      userKeyword.value = email
    }
    expose({
      getUserSearchRevision: () => userSearchRevision,
      setUserKeyword,
      simulateUserInput: setUserKeyword,
    })
    return { userKeyword }
  },
  template: '<div><span data-test="user-filter-label">{{ userKeyword }}</span><slot name="after-reset" /></div>',
})
const UsageTableStub = {
  props: ['columns'],
  emits: ['userClick'],
  template: '<div data-test="usage-table"><button class="user-click" @click="$emit(\'userClick\', 2)">user</button></div>',
}
const UserTokenRankingStub = {
  emits: ['select-user'],
  template: '<div data-test="ranking"><button class="pick-user" @click="$emit(\'select-user\', 5, \'rank@test.com\')">pick</button></div>',
}
const ModelDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="model-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}
const GroupDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="group-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}

const mountRouteFilteredUsageView = () => mount(UsageView, {
  global: { stubs: {
    AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
    UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
    UserBalanceHistoryModal: true, Pagination: true, Select: true,
    DateRangePicker: true, Icon: true, TokenUsageTrend: true,
    ModelDistributionChart: true, GroupDistributionChart: true,
    EndpointDistributionChart: true, UserTokenRanking: true,
  } },
})

describe('admin UsageView route filters', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getById.mockReset()
    listErrorLogs.mockReset().mockResolvedValue({ items: [], total: 0 })
  })

  afterEach(() => {
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    vi.useRealTimers()
  })

  it('prioritizes token counts, billing and latency before secondary columns', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const vm = wrapper.vm as unknown as { visibleColumns: { key: string }[] }
    expect(vm.visibleColumns.slice(0, 8).map(column => column.key)).toEqual([
      'user', 'api_key', 'account', 'model', 'reasoning_effort', 'tokens', 'cost', 'latency',
    ])
    wrapper.unmount()
  })

  it('keeps only the latest error page and its loading state when requests finish out of order', async () => {
    let finishOld!: (value: { items: { id: number }[]; total: number }) => void
    let finishLatest!: (value: { items: { id: number }[]; total: number }) => void
    listErrorLogs.mockReset()
      .mockReturnValueOnce(new Promise(resolve => { finishOld = resolve }))
      .mockReturnValueOnce(new Promise(resolve => { finishLatest = resolve }))
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const vm = wrapper.vm as any
    vm.switchTab('errors')
    vm.onErrPage(2)
    finishOld({ items: [{ id: 1 }], total: 99 })
    await flushPromises()
    expect(vm.errLoading).toBe(true)
    expect(vm.errRows).toEqual([])
    finishLatest({ items: [{ id: 2 }], total: 2 })
    await flushPromises()
    expect(vm.errRows).toEqual([{ id: 2 }])
    expect(vm.errTotal).toBe(2)
    expect(vm.errLoading).toBe(false)
    wrapper.unmount()
  })

  it('discards pending errors when filters change on another tab and on unmount', async () => {
    let finishOld!: (value: { items: { id: number }[]; total: number }) => void
    listErrorLogs.mockReset().mockReturnValueOnce(new Promise(resolve => { finishOld = resolve }))
      .mockResolvedValueOnce({ items: [{ id: 2 }], total: 1 })
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const vm = wrapper.vm as any
    vm.switchTab('errors')
    vm.switchTab('usage')
    vm.filters.model = 'new-model'
    vm.applyFilters()
    finishOld({ items: [{ id: 1 }], total: 99 })
    await flushPromises()
    expect(vm.errRows).toEqual([])
    expect(vm.errTotal).toBe(0)
    vm.switchTab('errors')
    await flushPromises()
    expect(listErrorLogs).toHaveBeenLastCalledWith(expect.objectContaining({ model: 'new-model' }))
    expect(vm.errRows).toEqual([{ id: 2 }])

    let finishUnmounted!: (value: { items: { id: number }[]; total: number }) => void
    listErrorLogs.mockReturnValueOnce(new Promise(resolve => { finishUnmounted = resolve }))
    vm.onErrPage(2)
    wrapper.unmount()
    finishUnmounted({ items: [{ id: 3 }], total: 3 })
    await flushPromises()
    expect(vm.errRows).toEqual([{ id: 2 }])
  })

  it('contains the records toolbar and exposes an inflight failure with a working retry', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    list.mockImplementation(params => params.inflight_only
      ? Promise.reject(new Error('temporary failure'))
      : Promise.resolve({ items: [], total: 0 }))
    const vm = wrapper.vm as any
    vm.toggleInflight()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('usage.inflightLoadFailed')
    expect(wrapper.find('[data-testid="inflight-empty"]').exists()).toBe(false)
    list.mockResolvedValue({ items: [], total: 0 })
    await wrapper.get('[data-testid="inflight-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="inflight-empty"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps latest completed logs when an older silent response arrives', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    expect(wrapper.find('.usage-analysis-disclosure').exists()).toBe(false)
    expect(wrapper.get('.usage-range-card').find('date-range-picker-stub').exists()).toBe(true)
    expect(Array.from(wrapper.get('.usage-chart-grid').element.children).map(child => child.tagName.toLowerCase())).toEqual(['model-distribution-chart-stub', 'group-distribution-chart-stub', 'endpoint-distribution-chart-stub', 'token-usage-trend-stub'])
    let resolveOld!: (value: unknown) => void
    let oldSignal!: AbortSignal
    list.mockImplementation((params, options) => {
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
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    list.mockImplementation(params => {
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
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    let resolveOld!: (value: unknown) => void
    let oldSignal!: AbortSignal
    list.mockImplementation((params, options) => {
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
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    let resolveAppend!: (value: unknown) => void
    let latest = false
    list.mockImplementation(params => {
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

  it('searches clicked IDs exactly and keeps the filter across pages', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    ;(wrapper.vm as any).pagination.page = 4
    wrapper.findAllComponents({ name: 'UsageTable' }).at(-1)!.vm.$emit('requestIdClick', 'up%_stream')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, request_id: '=up%_stream' }), expect.anything())
    ;(wrapper.vm as any).handlePageChange(2)
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2, request_id: '=up%_stream' }), expect.anything())
    wrapper.unmount()
  })

  it.each([
    ['  550e8400-e29b-41d4-a716-446655440000  ', '550e8400-e29b-41d4-a716-446655440000'],
    ['  client:abc  ', 'client:abc'],
    ['  fragment%_  ', 'fragment%_'],
    ['  =client:abc%_  ', '=client:abc%_'],
    ['  ^local:abc%_  ', '^local:abc%_'],
    ['   ', undefined],
  ])('trims ID search %s without changing the raw ID', async (input, expected) => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    ;(wrapper.vm as any).filters.request_id = input
    ;(wrapper.vm as any).applyFilters()
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, request_id: expected }), expect.anything())
    wrapper.unmount()
  })

  it('shows the routed user while applying user_id to usage requests', async () => {
    routeQuery.user_id = '42'
    getById.mockResolvedValue({ id: 42, email: 'route-user@test.com' })

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(getById).toHaveBeenCalledWith(42, true)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 42 }), expect.anything())
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('route-user@test.com')
  })

  it('applies the detail filter range to logs, statistics and charts and resets pagination', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    ;(wrapper.vm as any).pagination.page = 4
    const range = { startDate: '2026-10-03T04:43:28', endDate: '2026-10-03T05:02:08', preset: null }
    wrapper.findComponent(UsageFiltersStub).vm.$emit('date-range-change', range)
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({
      page: 1, start_date: range.startDate, end_date: range.endDate,
    }), expect.anything())
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining({
      start_date: range.startDate, end_date: range.endDate,
    }))
    expect(getSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({
      start_date: range.startDate, end_date: range.endDate,
    }))
    expect(wrapper.findComponent({ name: 'DateRangePicker' }).attributes()).toMatchObject({
      startdate: range.startDate, enddate: range.endDate,
    })
    wrapper.unmount()
  })

  it('does not apply a stale routed user label after user_id changes', async () => {
    routeQuery.user_id = '42'
    let resolveLookup!: (user: { id: number; email: string }) => void
    getById.mockReturnValue(new Promise((resolve) => { resolveLookup = resolve }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.vm as any).filters.user_id = 84
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).setUserKeyword('current-user@test.com')

    resolveLookup({ id: 42, email: 'stale-user@test.com' })
    await flushPromises()

    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('current-user@test.com')
  })

  it('does not overwrite newer user input when the routed user lookup succeeds', async () => {
    routeQuery.user_id = '42'
    let resolveLookup!: (user: { id: number; email: string }) => void
    getById.mockReturnValue(new Promise((resolve) => { resolveLookup = resolve }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).simulateUserInput('new-search@test.com')

    resolveLookup({ id: 42, email: 'route-user@test.com' })
    await flushPromises()

    expect((wrapper.vm as any).filters.user_id).toBe(42)
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('new-search@test.com')
  })

  it('does not overwrite newer user input when the routed user lookup fails', async () => {
    routeQuery.user_id = '42'
    let rejectLookup!: (error: Error) => void
    getById.mockReturnValue(new Promise((_, reject) => { rejectLookup = reject }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).simulateUserInput('new-search@test.com')

    rejectLookup(new Error('lookup failed'))
    await flushPromises()

    expect((wrapper.vm as any).filters.user_id).toBe(42)
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('new-search@test.com')
  })

  it('shows the routed user ID when its label lookup fails', async () => {
    routeQuery.user_id = '42'
    getById.mockRejectedValue(new Error('lookup failed'))

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 42 }), expect.anything())
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('42')
  })
})

describe('admin UsageView native compaction filter', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('propagates the filter to list/stats/model/snapshot requests and clears it on reset', async () => {
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()

    list.mockClear()
    getStats.mockClear()
    getModelStats.mockClear()
    getSnapshotV2.mockClear()

    ;(wrapper.vm as any).filters.native_compaction_v2 = true
    ;(wrapper.vm as any).applyFilters()
    await flushPromises()

    expect((wrapper.vm as any).breakdownFilters.native_compaction_v2).toBe(true)
    expect(list).toHaveBeenCalledWith(
      expect.objectContaining({ native_compaction_v2: true }),
      expect.anything()
    )
    expect(getStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))
    expect(getModelStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: true }))

    list.mockClear()
    getStats.mockClear()
    getModelStats.mockClear()
    getSnapshotV2.mockClear()

    ;(wrapper.vm as any).resetFilters()
    await flushPromises()

    expect((wrapper.vm as any).filters.native_compaction_v2).toBeNull()
    expect((wrapper.vm as any).breakdownFilters).not.toHaveProperty('native_compaction_v2')
    expect(list).toHaveBeenCalledWith(
      expect.objectContaining({ native_compaction_v2: null }),
      expect.anything()
    )
    expect(getStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
    expect(getModelStats).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ native_compaction_v2: null }))
  })
})

describe('admin UsageView distribution metric toggles', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getById.mockReset()
    getModelStats.mockReset()

    list.mockResolvedValue({
      items: [],
      total: 0,
      pages: 0,
    })
    getStats.mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({
      trend: [],
      models: [],
      groups: [],
    })
    getModelStats.mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('keeps previous model stats visible during refresh until new data arrives', async () => {
    // 首次加载返回 A
    getModelStats.mockResolvedValueOnce({ models: [{ model: 'A', total_tokens: 10 }] })

    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, AuditLogModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: ModelDistributionChartStub, GroupDistributionChart: GroupDistributionChartStub,
        EndpointDistributionChart: true, UserTokenRanking: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'A', total_tokens: 10 }])

    // 刷新:让第二次 getModelStats 处于 pending,断言旧数据 A 仍在(不被清空成 [])
    let resolveSecond: (v: any) => void = () => {}
    getModelStats.mockReturnValueOnce(new Promise((res) => { resolveSecond = res }))
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'A', total_tokens: 10 }])

    // 新数据到达后替换为 B
    resolveSecond({ models: [{ model: 'B', total_tokens: 20 }] })
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'B', total_tokens: 20 }])
  })

  it('keeps model and group metric toggles independent without refetching chart data', async () => {
    // Keep the mount-time range and the assertion in the same formatted
    // second. Advancing the fake clock by 120 ms near a real second boundary
    // otherwise makes this deterministic behavior look one second different.
    vi.setSystemTime(new Date('2026-10-04T12:00:00'))

    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: true,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: ModelDistributionChartStub,
          GroupDistributionChart: GroupDistributionChartStub,
          UserTokenRanking: true,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
    const snapshotArgs = getSnapshotV2.mock.calls[0][0] as { start_date: string; end_date: string; granularity: string }
    expect(snapshotArgs.granularity).toBe('hour')
    expect(new Date(snapshotArgs.end_date).getTime() - new Date(snapshotArgs.start_date).getTime()).toBe(24 * 60 * 60 * 1000)

    const modelChart = wrapper.find('[data-test="model-chart"]')
    const groupChart = wrapper.find('[data-test="group-chart"]')

    expect(modelChart.find('.metric').text()).toBe('tokens')
    expect(groupChart.find('.metric').text()).toBe('tokens')

    await modelChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('tokens')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)

    await groupChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('actual_cost')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
  })
})

describe('admin UsageView request ID column visibility', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.mocked(localStorage.getItem).mockReset().mockReturnValue(null)
    vi.mocked(localStorage.setItem).mockReset()
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('keeps request ID hidden by default and allows enabling it from column settings', async () => {
    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          AuditLogModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: true,
          GroupDistributionChart: true,
          EndpointDistributionChart: true,
          UserTokenRanking: true,
        },
      },
    })
    await wrapper.vm.$nextTick()

    const usageTable = wrapper.findComponent(UsageTableStub)
    expect(usageTable.props('columns')).not.toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'request_id' })]),
    )

    await wrapper.get('button[title="admin.users.columnSettings"]').trigger('click')
    const requestIdToggle = wrapper.findAll('button').find((button) => button.text() === 'Request ID')
    expect(requestIdToggle).toBeDefined()
    await requestIdToggle!.trigger('click')

    expect(usageTable.props('columns')).toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'request_id', label: 'Request ID' })]),
    )
    expect(localStorage.setItem).toHaveBeenCalledWith(
      'usage-hidden-columns-version',
      'upstream-request-id-hidden-by-default',
    )
  })

  it('keeps upstream ID hidden by default and allows enabling it from column settings', async () => {
    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          AuditLogModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: true,
          GroupDistributionChart: true,
          EndpointDistributionChart: true,
          UserTokenRanking: true,
        },
      },
    })
    await wrapper.vm.$nextTick()

    const usageTable = wrapper.findComponent(UsageTableStub)
    expect(usageTable.props('columns')).not.toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'upstream_request_id' })]),
    )

    await wrapper.get('button[title="admin.users.columnSettings"]').trigger('click')
    const upstreamToggle = wrapper.findAll('button').find((button) => button.text() === 'Upstream ID')
    expect(upstreamToggle).toBeDefined()
    await upstreamToggle!.trigger('click')

    expect(usageTable.props('columns')).toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'upstream_request_id', label: 'Upstream ID' })]),
    )
  })
})

describe('admin UsageView handleUserClick', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getById.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('opens user via include_deleted when clicking a usage row user', async () => {
    getById.mockResolvedValue({ id: 2, email: 'd@test.com', deleted_at: '2026-05-28T00:00:00Z' })

    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          AuditLogModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: true,
          GroupDistributionChart: true,
          EndpointDistributionChart: true,
          UserTokenRanking: true,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    await wrapper.find('[data-test="usage-table"] .user-click').trigger('click')
    await flushPromises()

    expect(getById).toHaveBeenCalledWith(2, true)
  })
})

describe('admin UsageView errors tab filter forwarding', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getModelStats.mockReset()
    listErrorLogs.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockResolvedValue({ models: [] })
    listErrorLogs.mockResolvedValue({ items: [], total: 0, pages: 0 })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('forwards model/account_id/group_id to listErrorLogs on the errors tab', async () => {
    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, AuditLogModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: true, GroupDistributionChart: true, EndpointDistributionChart: true,
        UserTokenRanking: true, OpsErrorLogTable: true, OpsErrorDetailModal: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()

    // 模拟用户在过滤器里选择了模型/账户/分组
    const vm = wrapper.vm as any
    vm.filters.model = 'gpt-5.3-codex'
    vm.filters.account_id = 7
    vm.filters.group_id = 3
    vm.filters.start_date = '2026-10-03T04:43:28'
    vm.filters.end_date = '2026-10-03T05:02:08'
    await flushPromises()

    // 切换到「错误请求」标签（第二个 tab 按钮）触发 loadAdminErrors
    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    await tabs[1].trigger('click')
    await flushPromises()

    expect(listErrorLogs).toHaveBeenCalledWith(expect.objectContaining({
      view: 'all',
      model: 'gpt-5.3-codex',
      account_id: 7,
      group_id: 3,
      start_time: new Date('2026-10-03T04:43:28').toISOString(),
      end_time: new Date(new Date('2026-10-03T05:02:08').getTime() + 1000).toISOString(),
    }))
  })
})

describe('admin UsageView ranking tab', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getModelStats.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('mounts ranking lazily and drill-down sets user filter then jumps back to usage tab', async () => {
    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: true, GroupDistributionChart: true, EndpointDistributionChart: true,
        UserTokenRanking: UserTokenRankingStub, OpsErrorLogTable: true, OpsErrorDetailModal: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()

    // 懒挂载:切到排行 tab 前不渲染
    expect(wrapper.find('[data-test="ranking"]').exists()).toBe(false)

    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    expect(tabs).toHaveLength(3)
    await tabs[2].trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="ranking"]').exists()).toBe(true)

    // 下钻:设置 user_id、切回用量明细 tab 并按新筛选重新拉取列表
    list.mockClear()
    await wrapper.find('[data-test="ranking"] .pick-user').trigger('click')
    await flushPromises()

    expect((wrapper.vm as any).activeTab).toBe('usage')
    expect((wrapper.vm as any).filters.user_id).toBe(5)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 5 }), expect.anything())
  })
})

describe('admin UsageView model audit export', () => {
	beforeEach(() => {
		vi.useFakeTimers()
		list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
		exportList.mockReset().mockResolvedValue({
			items: [{
				id: 1,
				created_at: '2026-08-04T00:00:00Z',
				model: 'gpt-5.6-sol',
				upstream_model: 'gpt-5.5',
				upstream_response_model: 'gpt-5.4',
				upstream_model_mismatch: true,
				request_type: 'sync',
				input_tokens: 1,
				output_tokens: 1,
				cache_read_tokens: 0,
				cache_creation_tokens: 0,
				duration_ms: 10,
			}],
			total: 1,
			pages: 1,
		})
		getStats.mockReset().mockResolvedValue({
			total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
			total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
		})
		getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
		getModelStats.mockReset().mockResolvedValue({ models: [] })
		aoaToSheet.mockClear()
		sheetAddAoa.mockClear()
		saveAs.mockClear()
		xlsxWrite.mockClear()
		sheetToCsv.mockClear()
	})

	afterEach(() => {
		vi.useRealTimers()
	})

  it.each(['csv', 'xlsx'] as const)('keeps user formula text safe in %s', async format => {
    exportList.mockResolvedValue({ items: [{ id: 1, created_at: '2026-11-18T00:00:00Z', model: 'gpt-6.2-sol', request_type: 'sync', api_key_summary: { id: 2, name: '=1+1' }, actual_cost: -0.15 }], total: 1, pages: 1 })
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()
    await (wrapper.vm as any).exportToExcel(format)
    const row = sheetAddAoa.mock.calls[0][1][0]
    expect(row[2]).toBe(format === 'csv' ? "'=1+1" : '=1+1')
    const headers = aoaToSheet.mock.calls[0][0][0] as string[]
    expect(row[headers.indexOf('usage.userBilled')]).toBe('-0.150000')
    wrapper.unmount()
  })

  it.each(['csv', 'xlsx'] as const)('exports compact association names to %s', async format => {
    exportList.mockResolvedValue({ items: [{ id: 1, created_at: '2026-11-18T00:00:00Z', model: 'gpt-6.2-sol', request_type: 'sync', user_summary: { id: 1, email: 'compact@example.test' }, api_key_summary: { id: 2, name: 'Compact key' }, account_summary: { id: 3, name: 'Compact account' }, group_summary: { id: 4, name: 'Compact group' } }], total: 1, pages: 1 })
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()
    await (wrapper.vm as any).exportToExcel(format)
    const row = sheetAddAoa.mock.calls[0][1][0]
    expect(row.slice(1, 4)).toEqual(['compact@example.test', 'Compact key', 'Compact account'])
    expect(row[10]).toBe('Compact group')
    wrapper.unmount()
  })

  it.each(['csv', 'xlsx'] as const)('exports numeric image and token costs to %s with zero defaults', async format => {
    const costs = { input_cost: 0.123456789, output_cost: 0.2, image_input_cost: 0.003, image_output_cost: 1.25, cache_read_cost: 0, cache_creation_cost: -0.01 }
    exportList.mockResolvedValue({ items: [
      { id: 1, created_at: '2026-12-02T00:00:00Z', model: 'image-model', ...costs },
      { id: 2, created_at: '2026-12-02T00:00:00Z', model: 'missing-costs' },
    ], total: 2, pages: 1 })
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()
    await (wrapper.vm as unknown as { exportToExcel: (format: 'csv' | 'xlsx') => Promise<void> }).exportToExcel(format)
    const headers = aoaToSheet.mock.calls[0][0][0] as string[]
    const rows = sheetAddAoa.mock.calls[0][1] as unknown[][]
    const columns = ['admin.usage.inputCost', 'admin.usage.outputCost', 'usage.imageInputCost', 'usage.imageOutputCost', 'admin.usage.cacheReadCost', 'admin.usage.cacheCreationCost']
    expect(columns.map(column => rows[0][headers.indexOf(column)])).toEqual(Object.values(costs))
    expect(columns.map(column => rows[1][headers.indexOf(column)])).toEqual([0, 0, 0, 0, 0, 0])
    expect(rows.every(row => row.length === headers.length)).toBe(true)
    wrapper.unmount()
  })

	it('exports requested, sent, response, and mismatch as separate admin columns', async () => {
		const wrapper = mountRouteFilteredUsageView()
		vi.advanceTimersByTime(120)
		await flushPromises()
		;(wrapper.vm as any).filters.native_compaction_v2 = true

		await (wrapper.vm as any).exportToExcel()
		await flushPromises()

		expect(exportList).toHaveBeenCalledWith(
			expect.objectContaining({ native_compaction_v2: true }),
			expect.anything()
		)

		const headers = aoaToSheet.mock.calls[0][0][0]
		expect(headers.slice(4, 8)).toEqual([
			'Requested model',
			'Sent upstream model',
			'Upstream response model',
			'Upstream model mismatch',
		])
		const row = sheetAddAoa.mock.calls[0][1][0]
		expect(row.slice(4, 8)).toEqual(['gpt-5.6-sol', 'gpt-5.5', 'gpt-5.4', 'Yes'])
		expect(saveAs).toHaveBeenCalledTimes(1)
	})

  it('exports CSV through the same collector with UTF-8 BOM and serializer escaping', async () => {
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()
    await (wrapper.vm as any).exportToExcel('csv')
    expect(sheetToCsv).toHaveBeenCalledTimes(1)
    expect(xlsxWrite).not.toHaveBeenCalled()
    expect(saveAs).toHaveBeenCalledWith(expect.any(Blob), expect.stringMatching(/\.csv$/))
    const blob = saveAs.mock.calls[0][0] as Blob
    expect(blob.type).toBe('text/csv;charset=utf-8')
    vi.useRealTimers()
    const text = await new Promise<string>(done => { const reader = new FileReader(); reader.onload = () => done(reader.result as string); reader.readAsText(blob) })
    // FileReader decodes and removes the BOM; the remaining CSV is unmodified.
    expect(text).toBe(sheetToCsv.mock.results.at(-1)?.value)
    wrapper.unmount()
  })

	it('exports later pages when the backend caps each page at 50', async () => {
		const wrapper = mountRouteFilteredUsageView()
		vi.advanceTimersByTime(120)
		await flushPromises()
		exportList.mockImplementation(async ({ page }) => ({
			items: Array.from({ length: page === 3 ? 1 : 50 }, (_, index) => ({
				id: (page - 1) * 50 + index + 1, model: 'example', created_at: '2026-08-04T00:00:00Z'
			})),
			total: 101, pages: 3, page_size: 50,
		}))
		await (wrapper.vm as any).exportToExcel()
		expect(exportList.mock.calls.map(([params]) => [params.page, params.page_size])).toEqual([
			[1, 1000], [2, 50], [3, 50],
		])
		expect(sheetAddAoa.mock.calls.reduce((total, [, rows]) => total + rows.length, 0)).toBe(101)
		expect(saveAs).toHaveBeenCalledTimes(1)
		wrapper.unmount()
	})

  it('retries a transient export page without duplicating rows', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    exportList.mockRejectedValueOnce({ status: 502, message: 'Bad gateway' })
    const done = (wrapper.vm as unknown as { exportToExcel: () => Promise<void> }).exportToExcel()
    await flushPromises()
    expect(exportList).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(400)
    await done
    expect(exportList).toHaveBeenCalledTimes(2)
    expect(exportList.mock.calls[0][0]).toEqual(exportList.mock.calls[1][0])
    expect(sheetAddAoa).toHaveBeenCalledTimes(1)
    expect(saveAs).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it.each([400, 401, 403])('does not retry permanent HTTP %s export errors', async status => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const warning = vi.spyOn(console, 'error').mockImplementation(() => {})
    exportList.mockRejectedValue({ status, message: 'Request rejected' })
    await (wrapper.vm as unknown as { exportToExcel: () => Promise<void> }).exportToExcel()
    expect(exportList).toHaveBeenCalledTimes(1)
    expect(saveAs).not.toHaveBeenCalled()
    warning.mockRestore()
    wrapper.unmount()
  })

  it('bounds retries and skips a queued retry after cancellation', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const warning = vi.spyOn(console, 'error').mockImplementation(() => {})
    exportList.mockRejectedValue({ status: 503, message: 'Unavailable' })
    const vm = wrapper.vm as unknown as { exportToExcel: () => Promise<void>; cancelExport: () => void }
    const failed = vm.exportToExcel()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1200)
    await failed
    expect(exportList).toHaveBeenCalledTimes(3)
    exportList.mockClear()
    const canceled = vm.exportToExcel()
    await flushPromises()
    vm.cancelExport()
    await vi.advanceTimersByTimeAsync(1200)
    await canceled
    expect(exportList).toHaveBeenCalledTimes(1)
    expect(saveAs).not.toHaveBeenCalled()
    warning.mockRestore()
    wrapper.unmount()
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

describe('admin UsageView refresh window', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getById.mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  const mountWithSlider = (stub: unknown) => mount(UsageView, {
    global: { stubs: {
      AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
      UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
      UserBalanceHistoryModal: true, Pagination: true, Select: true,
      DateRangePicker: stub, Icon: true, TokenUsageTrend: true,
      ModelDistributionChart: true, GroupDistributionChart: true,
      EndpointDistributionChart: true, UserTokenRanking: true,
    } },
  })

  it('slides an active preset window to now and reloads from page 1', async () => {
    const wrapper = mountWithSlider(sliderDateRangeStub({ startDate: '2026-10-17T10:44:00', endDate: '2026-10-17T10:44:00' }))
    vi.advanceTimersByTime(120)
    await flushPromises()
    list.mockClear()
    ;(wrapper.vm as any).pagination.page = 3
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, start_date: '2026-10-17T10:44:00', end_date: '2026-10-17T10:44:00' }),
      expect.anything(),
    )
    wrapper.unmount()
  })

  it('keeps a custom window untouched when refreshing', async () => {
    const wrapper = mountWithSlider(sliderDateRangeStub(null))
    vi.advanceTimersByTime(120)
    await flushPromises()
    const initial = { ...(list.mock.calls.at(-1)?.[0] ?? {}) }
    list.mockClear()
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    const after = list.mock.calls.at(-1)?.[0] ?? {}
    expect(after.start_date).toBe(initial.start_date)
    expect(after.end_date).toBe(initial.end_date)
    expect(list).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('includes both error request identifiers in the column selector and table props', async () => {
    const wrapper = mountWithSlider(sliderDateRangeStub(null))
    vi.advanceTimersByTime(120)
    await flushPromises()
    const vm = wrapper.vm as unknown as { errAllColumns: { key: string }[]; errVisibleColumnKeys: string[] }
    const keys = vm.errAllColumns.map(column => column.key)
    const message = keys.indexOf('message')
    expect(keys.slice(message, message + 4)).toEqual(['message', 'request_id', 'upstream_request_id', 'created_at'])
    expect(vm.errVisibleColumnKeys).toContain('request_id')
    expect(vm.errVisibleColumnKeys).toContain('upstream_request_id')
    wrapper.unmount()
  })

})
