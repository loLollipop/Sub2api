import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import { getLocale, loadLocaleMessages } from '@/i18n'
import type { ApiKey } from '@/types'
import type { MonitorMatrixBucket } from '@/api/channelMonitorV2'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import KeysView from '../KeysView.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import EmptyState from '@/components/common/EmptyState.vue'

// 平台选项直接读取全局翻译，组件的 useI18n 模拟不会为它加载语言包。
beforeAll(() => loadLocaleMessages(getLocale()))

const {
  listKeys,
  createKey,
  updateKey,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getAvailableGroups,
  getUserGroupRates,
  getMatrix,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  createKey: vi.fn(),
  updateKey: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  getMatrix: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
}))

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.name': 'Name',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.title': 'API Keys',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.smartRouting': 'Smart routing',
  'keys.smartRoutingMore': '+{count}',
  'keys.smartRoutingChangeInEditor': 'Edit smart-routing keys in the dialog',
  'keys.clickToChangeGroup': 'Click to change group',
  'keys.id': 'ID',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.lastUsedAt': 'Last Used',
  'keys.lastUsedIP': 'Last Used IP',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.usage': 'Usage',
}

vi.mock('@/api', () => ({
  keysAPI: {
    list: listKeys,
    create: createKey,
    update: updateKey,
    delete: vi.fn(),
    toggleStatus: vi.fn(),
  },
  authAPI: {
    getPublicSettings,
  },
  usageAPI: {
    getDashboardApiKeysUsage,
  },
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
  endpointsAPI: {
    getCustomEndpoints: vi.fn().mockResolvedValue([]),
  },
}))

vi.mock('@/api/channelMonitorV2', () => ({ getMatrix }))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
      locale: { value: 'en' },
    }),
  }
})

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  last_used_ip: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  name: 'DataTable',
  props: ['columns', 'data', 'selectedKeys', 'loading'],
  emits: ['sort', 'update:selectedKeys'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="columns-meta">{{ JSON.stringify(columns.map((col) => ({ key: col.key, sortable: !!col.sortable }))) }}</div>
      <button data-test="sort-current-concurrency" @click="$emit('sort', 'current_concurrency', 'asc')">
        Sort Current Concurrency
      </button>
      <div v-for="row in data" :key="row.id">
        <div
          v-if="columns.some((col) => col.key === 'id')"
          data-test="key-id"
        >
          <slot name="cell-id" :value="row.id" :row="row" />
        </div>
        <slot name="cell-name" :value="row.name" :row="row" />
        <slot name="cell-key" :value="row.key" :row="row" />
        <slot name="cell-actions" :row="row" />
        <slot name="cell-group" :row="row" />
        <div data-test="usage"><slot name="cell-usage" :row="row" /></div>
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <div
          v-if="columns.some((col) => col.key === 'last_used_ip')"
          data-test="last-used-ip"
        >
          <slot name="cell-last_used_ip" :value="row.last_used_ip" :row="row" />
        </div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  name: 'Select',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"></select>',
}

const SearchInputStub = {
  name: 'SearchInput',
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const PaginationStub = {
  name: 'Pagination',
  props: ['page', 'total', 'pageSize'],
  emits: ['update:page', 'update:pageSize'],
  template: `
    <div>
      <button data-test="page-size-50" @click="$emit('update:pageSize', 50)">50</button>
    </div>
  `,
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountView = async (renderSelectSlots = false, realSearch = false) => {
  const wrapper = mount(KeysView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: PaginationStub,
        BaseDialog: {
          props: ['show'],
          template: '<div v-if="show"><slot /><slot name="footer" /></div>',
        },
        ConfirmDialog: true,
        EmptyState: true,
        Select: renderSelectSlots ? {
          ...SelectStub,
          template: '<div><slot name="selected" :option="options?.find(option => option.value === modelValue)" /><slot v-for="option in options" name="option" :option="option" :selected="option.value === modelValue" /></div>',
        } : SelectStub,
        SearchInput: realSearch ? false : SearchInputStub,
        Icon: IconStub,
        UseKeyModal: true,
        BulkEditKeysModal: true,
        EndpointPopover: true,
        GroupBadge: true,
        GroupOptionItem: true,
        Teleport: true,
      },
    },
  })
  await flushPromises()
  await nextTick()
  return wrapper
}

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const visibleColumnMeta = (wrapper: VueWrapper): Array<{ key: string; sortable: boolean }> =>
  JSON.parse(wrapper.get('[data-test="columns-meta"]').text())

const getButtonByText = (wrapper: VueWrapper, text: string) => {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('user KeysView column settings', () => {
  beforeEach(() => {
    localStorage.clear()

    listKeys.mockReset()
    createKey.mockReset()
    updateKey.mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    getMatrix.mockReset()
    getMatrix.mockResolvedValue({ items: [] })
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it('keeps key text masked and caps the visible quota bar without changing usage', async () => {
    const key = { ...createApiKey(), key: 'sk-demo-keep-this-private-1234', quota: 10, quota_used: 12 }
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = await mountView()
    const cell = wrapper.get('[data-test="key-cell-content"]')
    expect(cell.html()).not.toContain('keep-this-private')
    expect(cell.get('code').text()).toContain('1234')
    expect(cell.get('button').attributes('aria-label')).toBeTruthy()
    const bar = wrapper.get('[data-test="key-quota-inline"] [role="progressbar"]')
    expect(bar.attributes('aria-valuenow')).toBe('100')
    expect(wrapper.getComponent({ name: 'DataTable' }).props('data')[0].quota_used).toBe(12)
    wrapper.unmount()
  })

  it('dismisses the group picker with Escape without submitting a change', async () => {
    const wrapper = await mountView()
    const button = wrapper.get('button[title="Click to change group"]')
    await button.trigger('click')
    expect(button.attributes('aria-controls')).toBe('key-group-picker')
    expect(button.attributes('aria-expanded')).toBe('true')
    await wrapper.get('#key-group-picker input').trigger('keydown.esc')
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('#key-group-picker').exists()).toBe(false)
    expect(updateKey).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('renders keys while usage loads independently and then fills the cells', async () => {
    let finish!: (value: unknown) => void
    getDashboardApiKeysUsage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = await mountView()
    expect(wrapper.getComponent({ name: 'DataTable' }).props('loading')).toBe(false)
    expect(wrapper.getComponent({ name: 'DataTable' }).props('data')).toHaveLength(1)
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)
    finish({ stats: { 1: { api_key_id: 1, today_actual_cost: .5, total_actual_cost: 12.25 } } })
    await flushPromises()
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="usage"]').text()).toContain('$12.2500')
    wrapper.unmount()
  })

  it('ignores obsolete usage results and keeps a newer loading state', async () => {
    let finishOld!: (value: unknown) => void
    let finishNew!: (value: unknown) => void
    getDashboardApiKeysUsage.mockImplementationOnce(() => new Promise(resolve => { finishOld = resolve }))
      .mockImplementationOnce(() => new Promise(resolve => { finishNew = resolve }))
    const wrapper = await mountView()
    const oldSignal = getDashboardApiKeysUsage.mock.calls[0][1].signal as AbortSignal
    const pending = (wrapper.vm as any).loadApiKeys()
    await pending
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    finishOld({ stats: { 1: { api_key_id: 1, total_actual_cost: 99 } } })
    await flushPromises()
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('99.0000')
    finishNew({ stats: { 1: { api_key_id: 1, today_actual_cost: 0, total_actual_cost: 0 } } })
    await flushPromises()
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="usage"]').text()).toContain('$0.0000')
    wrapper.unmount()
  })

  it('finishes usage placeholders after failure and cancels a pending request on unmount', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    getDashboardApiKeysUsage.mockRejectedValueOnce(new Error('local test timeout'))
      .mockReturnValueOnce(new Promise(() => {}))
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="usage"]').text()).toContain('—')
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('$0.0000')
    await (wrapper.vm as any).loadApiKeys()
    await flushPromises()
    const signal = getDashboardApiKeysUsage.mock.calls[1][1].signal as AbortSignal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    log.mockRestore()
  })

  it('clears previous usage while refreshing and shows unavailable after the new request fails', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    getDashboardApiKeysUsage.mockResolvedValueOnce({ stats: { 1: { api_key_id: 1, today_actual_cost: 0.5, total_actual_cost: 12.25 } } })
    const wrapper = await mountView()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('$12.2500')
    let fail!: (error: Error) => void
    getDashboardApiKeysUsage.mockImplementationOnce(() => new Promise((_, reject) => { fail = reject }))
    await wrapper.get('[aria-label="Refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('$12.2500')
    fail(new Error('fixture usage unavailable'))
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('—')
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('$0.0000')
    wrapper.unmount()
    log.mockRestore()
  })

  it('limits bulk targets to visible rows and clears selection when reloading', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    const id = createApiKey().id
    table.vm.$emit('update:selectedKeys', [id, 999999, id])
    await nextTick()
    expect(table.props('selectedKeys')).toEqual([id])
    await wrapper.get('[data-test="keys-bulk-edit"]').trigger('click')
    const modal = wrapper.findComponent({ name: 'BulkEditKeysModal' })
    expect(modal.props('selectedIds')).toEqual([id])
    modal.vm.$emit('close')
    await nextTick()
    await wrapper.get('[aria-label="Refresh"]').trigger('click')
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    expect(wrapper.find('[data-test="keys-bulk-edit"]').exists()).toBe(false)
    wrapper.unmount()
  })


  it.each(['click', 'keyboard', 'edit'])('loads status on the first %s group-picker interaction and shares it with inline changes', async interaction => {
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Healthy', platform: 'anthropic', rate_multiplier: 1 },
      { id: 2, name: 'Unknown', platform: 'anthropic', rate_multiplier: 1 },
      { id: 3, name: 'No buckets', platform: 'anthropic', rate_multiplier: 1 },
      { id: 4, name: 'Subscription', platform: 'anthropic', rate_multiplier: 1, subscription_type: 'subscription' },
    ])
    const makeBucket = (overall: string, errorRate: number) => ({
      bucket_start: '2026-11-14T12:00:00Z', health: { overall }, metrics: { error_rate: errorRate },
    } as MonitorMatrixBucket)
    getMatrix.mockResolvedValue({ items: [
      { group_id: 1, buckets: [makeBucket('healthy', 0)] },
      { group_id: 2, buckets: [makeBucket('unknown', 1)] },
      { group_id: 3, buckets: [] },
      { group_id: 4, buckets: [makeBucket('critical', 0.8)] },
    ] })
    const wrapper = await mountView(true)
    expect(getMatrix).not.toHaveBeenCalled()
    if (interaction === 'edit') await getButtonByText(wrapper, 'common.edit').trigger('click')
    else await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    expect(getMatrix).not.toHaveBeenCalled()
    const picker = wrapper.get('[data-tour="key-form-group"]')
    if (interaction === 'keyboard') await picker.trigger('keydown', { key: 'ArrowDown' })
    else await picker.trigger('click')
    await flushPromises()
    expect(getMatrix).toHaveBeenCalledTimes(1)
    const options = wrapper.findAllComponents(GroupOptionItem)
    expect(options.map(option => option.props('statusClass'))).toEqual([
      'bg-emerald-600 dark:bg-emerald-400', 'bg-gray-300 dark:bg-dark-600', null, 'bg-gray-950 dark:bg-black',
    ])
    expect(options[0].props('statusTitle')).toBe('channelMonitorV3.successRate 100.0%')
    expect(options[1].props('statusTitle')).toBe('channelMonitorV3.unknown')
    expect(options[2].props('statusTitle')).toBeNull()
    await picker.trigger('click')
    await wrapper.get('button[title="Click to change group"]').trigger('click')
    await flushPromises()
    expect(getMatrix).toHaveBeenCalledTimes(1)
    expect(wrapper.findAllComponents(GroupOptionItem).slice(-4).map(option => option.props('statusClass')))
      .toEqual(options.map(option => option.props('statusClass')))
    wrapper.unmount()

    const nextSession = await mountView(true)
    await nextSession.get('[data-tour="keys-create-btn"]').trigger('click')
    await nextSession.get('[data-tour="key-form-group"]').trigger('click')
    await flushPromises()
    expect(getMatrix).toHaveBeenCalledTimes(2)
    nextSession.unmount()
  })

  it('adds labelled status decoration to the smart-route group picker', async () => {
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'First', platform: 'anthropic', rate_multiplier: 1 },
      { id: 2, name: 'Second', platform: 'anthropic', rate_multiplier: 1 },
      { id: 3, name: 'Third', platform: 'anthropic', rate_multiplier: 1 },
    ])
    listKeys.mockResolvedValue({ items: [{ ...createApiKey(), group_id: 1, group_ids: [1, 2] }], total: 1 })
    getMatrix.mockResolvedValue({ items: [{ group_id: 3, buckets: [{
      bucket_start: '2026-11-14T12:00:00Z', health: { overall: 'healthy' }, metrics: { error_rate: 0.15 },
    }] }] })
    const wrapper = await mountView(true)
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    expect(getMatrix).not.toHaveBeenCalled()
    const picker = wrapper.findAllComponents({ name: 'Select' }).find(select => select.attributes('placeholder') === 'keys.smartRoutingAdd')!
    await picker.trigger('click')
    await flushPromises()
    const option = picker.getComponent(GroupOptionItem)
    expect(option.props('name')).toBe('Third')
    expect(option.props('statusClass')).toBe('bg-emerald-400 dark:bg-emerald-300')
    expect(option.props('statusTitle')).toBe('channelMonitorV3.successRate 85.0%')
    expect(getMatrix).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('discards an old healthy colour after a failed refresh and backs off without blocking the picker', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 1, name: 'Claude', platform: 'anthropic', rate_multiplier: 1 }])
    getMatrix.mockResolvedValueOnce({ items: [{ group_id: 1, buckets: [{
      bucket_start: '2026-11-14T12:00:00Z', health: { overall: 'healthy' }, metrics: { error_rate: 0 },
    }] }] })
    const wrapper = await mountView(true)
    const now = Date.now()
    const dateNow = vi.spyOn(Date, 'now').mockReturnValue(now)
    try {
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      const picker = wrapper.get('[data-tour="key-form-group"]')
      await picker.trigger('click')
      await flushPromises()
      expect(wrapper.getComponent(GroupOptionItem).props('statusClass')).toContain('bg-emerald-600')
      dateNow.mockReturnValue(now + 60_000)
      getMatrix.mockRejectedValueOnce(new Error('monitor unavailable'))
      await picker.trigger('click')
      await flushPromises()
      expect(wrapper.getComponent(GroupOptionItem).props('statusClass')).toBeNull()
      await picker.trigger('click')
      await flushPromises()
      expect(getMatrix).toHaveBeenCalledTimes(2)
      expect(showError).not.toHaveBeenCalled()
      expect(wrapper.get('#key-form').exists()).toBe(true)
    } finally {
      dateNow.mockRestore()
      wrapper.unmount()
    }
  })

  it('distinguishes an empty library from filtered results and resets every filter including group zero', async () => {
    listKeys.mockResolvedValue({ items: [], total: 0, pages: 0 })
    const wrapper = await mountView()
    const empty = () => wrapper.findComponent(EmptyState)
    expect(empty().props('title')).toBe('keys.noKeysYet')
    empty().vm.$emit('action')
    await nextTick()
    expect((wrapper.vm as unknown as { showCreateModal: boolean }).showCreateModal).toBe(true)
    await wrapper.findComponent(SearchInput).vm.$emit('update:modelValue', 'missing')
    await wrapper.findAllComponents({ name: 'Select' })[0].vm.$emit('update:modelValue', 0)
    await wrapper.findAllComponents({ name: 'Select' })[1].vm.$emit('update:modelValue', 'inactive')
    await flushPromises()
    expect(empty().props('title')).toBe('keys.noMatchingKeys')
    expect(empty().props('actionText')).toBe('keys.clearFilters')
    expect(wrapper.find('[data-testid="keys-clear-filters"]').exists()).toBe(true)
    listKeys.mockClear()
    empty().vm.$emit('action')
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(1)
    expect(listKeys.mock.calls[0][0]).toBe(1)
    expect(listKeys.mock.calls[0][2]).toEqual({ sort_by: 'created_at', sort_order: 'desc' })
    expect(empty().props('title')).toBe('keys.noKeysYet')
    expect(wrapper.find('[data-testid="keys-clear-filters"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('ignores queued debounced search after clearing without duplicate reloads', async () => {
    const wrapper = await mountView(false, true)
    vi.useFakeTimers()
    try {
      await wrapper.findComponent(SearchInput).get('input').setValue('stale word')
      listKeys.mockClear()
      await wrapper.get('[data-testid="keys-clear-filters"]').trigger('click')
      await flushPromises()
      expect(listKeys).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(350)
      await flushPromises()
      expect(listKeys).toHaveBeenCalledTimes(1)
      expect(listKeys.mock.calls[0][2].search).toBeUndefined()
      // Returning to an empty input can also leave an empty search queued.
      await wrapper.findComponent(SearchInput).get('input').setValue('new word')
      await wrapper.findComponent(SearchInput).get('input').setValue('')
      await wrapper.findAllComponents({ name: 'Select' })[1].vm.$emit('update:modelValue', 'active')
      await flushPromises()
      listKeys.mockClear()
      await wrapper.get('[data-testid="keys-clear-filters"]').trigger('click')
      await vi.advanceTimersByTimeAsync(350)
      await flushPromises()
      expect(listKeys).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('resets a pending search to page one even if pagination loads it before debounce finishes', async () => {
    listKeys.mockImplementation((page: number, _pageSize: number, filters: { search?: string }) =>
      Promise.resolve({
        items: filters.search && page > 1 ? [] : [createApiKey()],
        total: filters.search ? 1 : 60,
        page,
        page_size: 20,
        pages: filters.search ? 1 : 3,
      }))
    const wrapper = await mountView(false, true)
    vi.useFakeTimers()
    try {
      await wrapper.findComponent(SearchInput).get('input').setValue('target')
      await wrapper.findComponent({ name: 'Pagination' }).vm.$emit('update:page', 3)
      await flushPromises()
      expect(listKeys.mock.lastCall?.[0]).toBe(3)
      await vi.advanceTimersByTimeAsync(350)
      await flushPromises()
      expect(listKeys.mock.lastCall?.[0]).toBe(1)
      expect(listKeys.mock.lastCall?.[2].search).toBe('target')
      expect(wrapper.findComponent({ name: 'Pagination' }).props('page')).toBe(1)
      expect(wrapper.findComponent({ name: 'DataTable' }).props('data')).toHaveLength(1)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('keeps named icon tools and the key count in the workspace heading', async () => {
    const wrapper = await mountView()
    expect(wrapper.get('h1').text()).toContain('API Keys')
    expect(wrapper.get('.workspace-page-count').text()).toBe('1')
    const columns = wrapper.get('button[aria-label="Column Settings"]')
    expect(columns.attributes('title')).toBe('Column Settings')
    expect(columns.attributes('aria-expanded')).toBe('false')
    await columns.trigger('click')
    expect(columns.attributes('aria-expanded')).toBe('true')
    listKeys.mockClear()
    await wrapper.get('button[aria-label="Refresh"]').trigger('click')
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('filters groups by provider and never submits a stale group after switching', async () => {
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Claude', platform: 'anthropic' },
      { id: 2, name: 'GPT', platform: 'openai' },
      { id: 3, name: 'Grok', platform: 'grok' },
      { id: 4, name: 'Combined', platform: 'composite' },
    ])
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Provider key')
    const groupSelect = wrapper.getComponent('[data-tour="key-form-group"]')
    expect(groupSelect.props('options').map((option: { value: number }) => option.value)).toEqual([1])
    expect(wrapper.get('input[name="key-provider"][value="deepseek"]').attributes('disabled')).toBeDefined()
    groupSelect.vm.$emit('update:modelValue', 1)
    await nextTick()
    await wrapper.get('input[name="key-provider"][value="openai"]').setValue()
    expect(groupSelect.props('modelValue')).toBeNull()
    expect(groupSelect.props('options').map((option: { value: number }) => option.value)).toEqual([2])
    await wrapper.get('#key-form').trigger('submit')
    expect(createKey).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('keys.groupRequired')
    await wrapper.get('input[name="key-provider"][value="grok"]').setValue()
    expect(groupSelect.props('options').map((option: { value: number }) => option.value)).toEqual([3])
    groupSelect.vm.$emit('update:modelValue', 3)
    await nextTick()
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(createKey).toHaveBeenCalledWith('Provider key', 3, undefined, [], [], 0, undefined,
      { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }, undefined, 'inherit', undefined, undefined)
    wrapper.unmount()
  })

  it('creates a key with the selected half-hour expiration without rounding to days', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 1, name: 'Claude', platform: 'anthropic' }])
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Short lived')
    wrapper.getComponent('[data-tour="key-form-group"]').vm.$emit('update:modelValue', 1)
    await wrapper.get('[data-testid="key-expiration-toggle"]').trigger('click')
    const expiry = new Date(Date.now() + 30 * 60 * 1000)
    expiry.setSeconds(0, 0)
    const localDate = `${expiry.getFullYear()}-${String(expiry.getMonth() + 1).padStart(2, '0')}-${String(expiry.getDate()).padStart(2, '0')}T${String(expiry.getHours()).padStart(2, '0')}:${String(expiry.getMinutes()).padStart(2, '0')}`
    await wrapper.get('input[type="datetime-local"]').setValue(localDate)
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(createKey).toHaveBeenCalledTimes(1)
    expect(createKey.mock.calls[0][6]).toBeUndefined()
    expect(createKey.mock.calls[0][11]).toBe(expiry.toISOString())
    expect(updateKey).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it.each(['2000-01-01T00:00', ''])('rejects a past or missing create expiration (%s)', async (date) => {
    getAvailableGroups.mockResolvedValue([{ id: 1, name: 'Claude', platform: 'anthropic' }])
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    wrapper.getComponent('[data-tour="key-form-group"]').vm.$emit('update:modelValue', 1)
    await wrapper.get('[data-testid="key-expiration-toggle"]').trigger('click')
    await wrapper.get('input[type="datetime-local"]').setValue(date)
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(createKey).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('Choose a valid future expiration time.')
    wrapper.unmount()
  })

  it.each([false, true])('preserves existing expired-key update semantics (clear=%s)', async (clear) => {
    const key = { ...createApiKey(), group_id: 1, expires_at: '2000-01-01T00:00:00Z' }
    listKeys.mockResolvedValue({ items: [key], total: 1 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    if (clear) await wrapper.get('[data-testid="key-expiration-toggle"]').trigger('click')
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenCalledWith(1, expect.objectContaining({ expires_at: clear ? '' : key.expires_at.replace('Z', '.000Z') }))
    expect(showError).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('selects an available provider when groups arrive after the dialog opens', async () => {
    let resolveGroups!: (groups: unknown[]) => void
    getAvailableGroups.mockReturnValue(new Promise((resolve) => { resolveGroups = resolve }))
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    resolveGroups([{ id: 2, name: 'GPT', platform: 'openai' }])
    await flushPromises()
    expect((wrapper.get('input[name="key-provider"][value="openai"]').element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.getComponent('[data-tour="key-form-group"]').props('options')).toMatchObject([{ value: 2 }])
    wrapper.unmount()
  })







  it('does not inherit a stale key provider after cancelling deletion', async () => {
    listKeys.mockResolvedValue({
      items: [{ ...createApiKey(), group_id: 3, group: { id: 3, name: 'DeepSeek', platform: 'deepseek' } }],
      total: 1,
    })
    getAvailableGroups.mockResolvedValue([{ id: 2, name: 'GPT', platform: 'openai' }])
    const wrapper = await mountView()
    expect(wrapper.getComponent({ name: 'GroupBadge' }).props('name')).toBe('DeepSeek')
    await getButtonByText(wrapper, 'common.delete').trigger('click')
    wrapper.findAllComponents({ name: 'ConfirmDialog' }).find((dialog) => dialog.props('title') === 'keys.deleteKey')!.vm.$emit('cancel')
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    expect((wrapper.get('input[name="key-provider"][value="openai"]').element as HTMLInputElement).checked).toBe(true)
    wrapper.unmount()
  })

  it('opens an existing key in its own provider and selects its individual native provider', async () => {
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'GPT', platform: 'openai' },
      { id: 2, name: 'Kimi', platform: 'kimi' },
      { id: 3, name: 'DeepSeek', platform: 'deepseek' },
      { id: 4, name: 'GLM', platform: 'zhipu' },
      { id: 5, name: 'MiniMax', platform: 'minimax' },
    ])
    listKeys.mockResolvedValue({ items: [{ ...createApiKey(), group_id: 3 }], total: 1 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    expect((wrapper.get('input[name="key-provider"][value="deepseek"]').element as HTMLInputElement).checked).toBe(true)
    const groupSelect = wrapper.getComponent('[data-tour="key-form-group"]')
    expect(groupSelect.props('modelValue')).toBe(3)
    expect(groupSelect.props('options').map((option: { value: number }) => option.value)).toEqual([3])
    wrapper.unmount()
  })

  it('keeps ordered cross-provider smart routes while changing the provider filter', async () => {
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Claude', platform: 'anthropic' },
      { id: 2, name: 'GPT', platform: 'openai' },
      { id: 3, name: 'Grok', platform: 'grok' },
    ])
    listKeys.mockResolvedValue({ items: [{ ...createApiKey(), group_id: 2, group_ids: [2, 1] }], total: 1 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    await wrapper.get('input[name="key-provider"][value="grok"]').setValue()
    const addSelect = wrapper.findAllComponents({ name: 'Select' }).find((select) => select.attributes('placeholder') === 'keys.smartRoutingAdd')!
    expect(addSelect.props('options')).toMatchObject([{ value: 3 }])
    addSelect.vm.$emit('update:modelValue', 3)
    await nextTick()
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenCalledWith(1, expect.objectContaining({ group_id: 2, group_ids: [2, 1, 3] }))
    wrapper.unmount()
  })

  it.each([
    { initialStatus: 'quota_exhausted', status: 'active', formStatus: 'active' },
    { initialStatus: 'inactive', status: 'inactive', formStatus: 'inactive' },
    { initialStatus: 'active', status: 'active', formStatus: 'inactive' },
  ] as const)('syncs quota reset from $initialStatus to $status with form status $formStatus', async ({ initialStatus, status, formStatus }) => {
    const key: ApiKey = {
      ...createApiKey(), group_id: 1, quota: 10, quota_used: 10,
      status: initialStatus,
    }
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockResolvedValue({ ...key, status, quota_used: 0 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Unsaved name')
    const statusSelect = wrapper.findAllComponents({ name: 'Select' })
      .find((select) => select.props('options').length === 2 &&
        select.props('options')[0].value === 'active')!
    statusSelect.vm.$emit('update:modelValue', 'inactive')
    await wrapper.get('button[title="keys.resetQuotaUsed"]').trigger('click')
    const confirmation = wrapper.findAllComponents({ name: 'ConfirmDialog' })
      .find((dialog) => dialog.props('title') === 'keys.resetQuotaTitle')!
    confirmation.vm.$emit('confirm')
    await flushPromises()

    expect(updateKey).toHaveBeenNthCalledWith(1, key.id, { reset_quota: true })
    expect(wrapper.findComponent({ name: 'DataTable' }).props('data')[0])
      .toMatchObject({ status, quota_used: 0 })
    expect(statusSelect.props('modelValue')).toBe(formStatus)
    expect((wrapper.get('[data-tour="key-form-name"]').element as HTMLInputElement).value)
      .toBe('Unsaved name')

    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenNthCalledWith(2, key.id, expect.objectContaining({ name: 'Unsaved name', status: formStatus }))
    wrapper.unmount()
  })

  function assignPlatforms(platforms: string[]) {
    const groups = platforms.map((platform, index) => ({ id: index + 1, name: platform, platform, status: 'active' }))
    getAvailableGroups.mockResolvedValue(groups)
    listKeys.mockResolvedValue({
      items: [{ ...createApiKey(), group_id: 1, group_ids: groups.map(group => group.id) }], total: 1
    })
  }

  it('waits for site settings and respects a hidden importer', async () => {
    assignPlatforms(['openai'])
    let finish!: (value: unknown) => void
    getPublicSettings.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = await mountView()
    const button = wrapper.get('[data-testid="quick-connect"]')
    expect(button.attributes('disabled')).toBeDefined()
    await button.trigger('click')
    expect(wrapper.find('[data-testid="quick-magpie"]').exists()).toBe(false)
    finish({ api_base_url: 'https://api.example.test/prefix/v1/', hide_ccs_import_button: true })
    await flushPromises()
    await button.trigger('click')
    expect(wrapper.find('[data-testid="quick-magpie"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="quick-ccswitch"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('https://api.example.test/prefix/v1')
    wrapper.unmount()
  })

  it.each(['groups', 'settings'])('retries only failed %s without exporting guessed settings', async failed => {
    assignPlatforms(['openai'])
    const source = failed === 'groups' ? getAvailableGroups : getPublicSettings
    source.mockRejectedValueOnce(new Error('offline')).mockRejectedValueOnce(new Error('offline'))
    const wrapper = await mountView()
    const button = wrapper.get('[data-testid="quick-connect"]')
    expect(button.text()).toContain('common.tryAgain')
    await button.trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('keys.failedToLoad')
    expect(wrapper.find('[data-testid="quick-ccswitch"]').exists()).toBe(false)
    await button.trigger('click')
    await flushPromises()
    expect(getAvailableGroups).toHaveBeenCalledTimes(failed === 'groups' ? 3 : 1)
    expect(getPublicSettings).toHaveBeenCalledTimes(failed === 'settings' ? 3 : 1)
    expect(wrapper.find('[data-testid="quick-ccswitch"]').exists()).toBe(true)
    expect(updateKey).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('uses the selected client gateway and ignores stale models from the primary route', async () => {
    assignPlatforms(['openai', 'antigravity'])
    getPublicSettings.mockResolvedValue({ api_base_url: 'https://api.example.test/gw/v1/?region=eu#ignore' })
    let finish!: (value: unknown) => void
    const fetchMock = vi.fn().mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockResolvedValue({ ok: true, json: async () => ({ data: ['claude-new'] }) })
    vi.stubGlobal('fetch', fetchMock)
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const wrapper = await mountView()
    try {
      await wrapper.get('[data-testid="quick-connect"]').trigger('click')
      await wrapper.get('[data-testid="quick-ccswitch"]').trigger('click')
      const select = wrapper.getComponent('#ccs-import-platform')
      expect(select.props('modelValue')).toBe('codex')
      expect(fetchMock.mock.calls[0][0]).toBe('https://api.example.test/gw/v1/models?region=eu')
      select.vm.$emit('update:modelValue', 'claude')
      await flushPromises()
      expect(fetchMock.mock.calls[0][1].signal.aborted).toBe(true)
      expect(fetchMock.mock.calls[1][0]).toBe('https://api.example.test/gw/antigravity/v1/models?region=eu')
      finish({ ok: true, json: async () => ({ data: ['stale-model'] }) })
      await flushPromises()
      expect(wrapper.getComponent('#ccs-import-model').props('modelValue')).toBe('claude-new')
      await getButtonByText(wrapper, 'common.import').trigger('click')
      const params = new URL(String(open.mock.calls[0][0])).searchParams
      expect(params.get('endpoint')).toBe('https://api.example.test/gw/antigravity?region=eu')
      expect(params.get('apiFormat')).toBe('anthropic')
      expect(params.get('enabled')).toBe('false')
      expect(params.get('model')).toBe('claude-new')
      expect(updateKey).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      open.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it.each([
    ['mcode', 'gpt-5.6-sol'],
    ['kimi', 'gpt-5.6-sol'],
    ['dsh', 'gpt-5.6-sol'],
    ['agy', 'gemini-2.5-pro'],
    ['omp', 'gpt-5.6-sol'],
    ['pi', 'claude-sonnet-4-6'],
    ['claude-desktop', 'claude-sonnet-4-6'],
  ])('imports supported app=%s from the key dialog with its available default model', async (app, model) => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'other' }, { id: model }] }) })
    vi.stubGlobal('fetch', fetchMock)
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    getPublicSettings.mockResolvedValue({ api_base_url: 'https://api.example.test' })
    assignPlatforms(['openai', 'anthropic', 'gemini', 'grok'])
    const wrapper = await mountView()
    try {
      await wrapper.get('[data-testid="quick-connect"]').trigger('click')
      await wrapper.get('[data-testid="quick-ccswitch"]').trigger('click')
      await flushPromises()
      expect(fetchMock).toHaveBeenCalledWith('https://api.example.test/v1/models',
        expect.objectContaining({ headers: { Authorization: 'Bearer sk-test-key' } }))
      const appSelect = wrapper.getComponent('#ccs-import-platform')
      expect(appSelect.props('options').map((option: { value: string }) => option.value))
        .toEqual(['claude', 'claude-desktop', 'codex', 'gemini', 'grokbuild', 'opencode',
          'openclaw', 'hermes', 'pi', 'mcode', 'kimi', 'dsh', 'agy', 'omp'])
      appSelect.vm.$emit('update:modelValue', app)
      await nextTick()
      expect(wrapper.getComponent('#ccs-import-model').props('modelValue')).toBe(model)
      const confirm = getButtonByText(wrapper, 'common.import')
      expect(confirm.attributes('disabled')).toBeUndefined()
      await confirm.trigger('click')
      expect(open).toHaveBeenCalledTimes(1)
      const params = new URL(String(open.mock.calls[0][0])).searchParams
      expect(params.get('app')).toBe(app)
      expect(params.get('model')).toBe(model)
      const suffix = ['agy', 'claude-desktop'].includes(app) ? '' : '/v1'
      expect(params.get('endpoint')).toBe('https://api.example.test' + suffix)
    } finally {
      wrapper.unmount()
      open.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it.each([
    ['https://api.example.test', 'https://api.example.test/v1/usage'],
    ['https://api.example.test/v1/', 'https://api.example.test/v1/usage'],
    ['https://api.example.test/proxy/v1///', 'https://api.example.test/proxy/v1/usage'],
    ['https://api.example.test/proxy/v1/?region=eu#ignored', 'https://api.example.test/proxy/v1/usage?region=eu'],
  ])('generates an executable balance script for %s', async (baseUrl, expectedUrl) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [] }) }))
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    getPublicSettings.mockResolvedValue({ api_base_url: baseUrl })
    assignPlatforms(['openai'])
    const wrapper = await mountView()
    try {
      await wrapper.get('[data-testid="quick-connect"]').trigger('click')
      await wrapper.get('[data-testid="quick-ccswitch"]').trigger('click')
      await flushPromises()
      await getButtonByText(wrapper, 'common.import').trigger('click')
      const params = new URL(String(open.mock.calls[0][0])).searchParams
      const script = atob(params.get('usageScript')!)
        .replaceAll('{{baseUrl}}', baseUrl).replaceAll('{{apiKey}}', 'sk-test-key')
      // The external script runtime need not expose browser URL globals.
      const config = new Function('URL', `return ${script}`)(undefined) as {
        request: { url: string; headers: Record<string, string> }
        extractor: (response: unknown) => { isValid: boolean; remaining: number; unit: string }
      }
      expect(config.request.url).toBe(expectedUrl)
      expect(config.request.headers.Authorization).toBe('Bearer sk-test-key')
      expect(config.extractor({ is_active: false, balance: 0, unit: 'USD' }))
        .toEqual({ isValid: false, remaining: 0, unit: 'USD' })
    } finally {
      wrapper.unmount()
      open.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it('requires a Pi-family model while preserving discovered models and optional-model imports', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true, json: async () => ({ data: [{ id: 'key-only-model' }, { id: 'gpt-5.6-sol' }] }),
    }))
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    assignPlatforms(['openai', 'gemini'])
    const wrapper = await mountView()
    try {
      await wrapper.get('[data-testid="quick-connect"]').trigger('click')
      await wrapper.get('[data-testid="quick-ccswitch"]').trigger('click')
      await flushPromises()
      const appSelect = wrapper.getComponent('#ccs-import-platform')
      const modelSelect = wrapper.getComponent('#ccs-import-model')
      appSelect.vm.$emit('update:modelValue', 'mcode')
      await nextTick()
      expect(modelSelect.props('modelValue')).toBe('gpt-5.6-sol')
      expect(modelSelect.props('options')).toEqual([
        { value: 'key-only-model', label: 'key-only-model' },
        { value: 'gpt-5.6-sol', label: 'gpt-5.6-sol' },
      ])
      modelSelect.vm.$emit('update:modelValue', null)
      await nextTick()
      const confirm = getButtonByText(wrapper, 'common.import')
      expect(confirm.attributes('disabled')).toBeDefined()
      expect(wrapper.get('#ccs-import-model-error').text()).toBe('keys.ccsImport.modelRequired')
      await confirm.trigger('click')
      expect(open).not.toHaveBeenCalled()
      appSelect.vm.$emit('update:modelValue', 'agy')
      await nextTick()
      expect(modelSelect.props('modelValue')).toBe('key-only-model')
      modelSelect.vm.$emit('update:modelValue', '')
      await nextTick()
      expect(confirm.attributes('disabled')).toBeUndefined()
      await confirm.trigger('click')
      const params = new URL(String(open.mock.calls[0][0])).searchParams
      expect(params.get('app')).toBe('agy')
      expect(params.has('model')).toBe(false)
    } finally {
      wrapper.unmount()
      open.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it('uses the default API key columns with low-frequency columns hidden', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'group',
      'current_concurrency',
      'usage',
      'expires_at',
      'status',
      'created_at',
      'actions',
    ])
    expect(visibleColumnKeys(wrapper)).not.toContain('rate_limit')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_at')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_ip')
    expect(visibleColumnKeys(wrapper)).not.toContain('id')
  })

  it('shows a hidden column when toggled and persists the preference', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Rate Limit').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('rate_limit')
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['id', 'last_used_at', 'last_used_ip'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('shows the API key ID column when toggled', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'ID').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('id')
    expect(wrapper.get('[data-test="key-id"]').text()).toBe('#1')
    expect(visibleColumnMeta(wrapper).find((column) => column.key === 'id')?.sortable).toBe(true)
  })

  it('shows the last used IP column when toggled', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), last_used_ip: '203.0.113.10' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Last Used IP').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('last_used_ip')
    expect(wrapper.get('[data-test="last-used-ip"]').text()).toBe('203.0.113.10')
  })

  it('restores column preferences from localStorage on mount', async () => {
    localStorage.setItem('api-key-hidden-columns', JSON.stringify(['group', 'created_at']))
    localStorage.setItem('api-key-column-settings-version', '1')

    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'current_concurrency',
      'usage',
      'rate_limit',
      'expires_at',
      'status',
      'last_used_at',
      'actions',
    ])
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['group', 'created_at', 'last_used_ip', 'id'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('does not include always-visible columns in the toggleable menu', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await nextTick()

    const columnMenuText = wrapper.text()
    expect(columnMenuText).toContain('API Key')
    expect(columnMenuText).toContain('ID')
    expect(columnMenuText).toContain('Current Concurrency')
    expect(columnMenuText).toContain('Rate Limit')
    expect(columnMenuText).toContain('Last Used IP')
    expect(columnMenuText).not.toContain('Name')
    expect(columnMenuText).not.toContain('Actions')
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })

  it('marks current concurrency as sortable', async () => {
    const wrapper = await mountView()

    const currentConcurrencyColumn = visibleColumnMeta(wrapper).find(
      (column) => column.key === 'current_concurrency'
    )
    expect(currentConcurrencyColumn?.sortable).toBe(true)
  })

  it('keeps filters and selected page size when sorting by current concurrency', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'OpenAI' }])
    const wrapper = await mountView()

    await wrapper.get('[data-test="page-size-50"]').trigger('click')
    await flushPromises()

    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('update:modelValue', 'target')
    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'Select' })
    await selects[0].vm.$emit('update:modelValue', 42)
    await flushPromises()
    await selects[1].vm.$emit('update:modelValue', 'active')
    await flushPromises()

    listKeys.mockClear()

    await wrapper.get('[data-test="sort-current-concurrency"]').trigger('click')
    await flushPromises()

    expect(listKeys).toHaveBeenLastCalledWith(
      1,
      50,
      {
        search: 'target',
        status: 'active',
        group_id: 42,
        sort_by: 'current_concurrency',
        sort_order: 'asc',
      },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })
})
