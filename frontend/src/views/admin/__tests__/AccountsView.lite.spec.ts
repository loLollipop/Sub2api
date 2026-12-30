import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'

import AccountsView from '../AccountsView.vue'
import AccountActionMenu from '@/components/admin/account/AccountActionMenu.vue'
import AccountTableFilters from '@/components/admin/account/AccountTableFilters.vue'

const {
  listAccounts,
  listWithEtag,
  getById,
  refreshCredentials,
  getBatchTodayStats,
  getUpstreamBillingProbeSettings,
  getAllProxies,
  getAllGroups,
  showError,
  showWarning
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getById: vi.fn(),
  refreshCredentials: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      getById,
      refreshCredentials,
      listWithEtag,
      getBatchTodayStats,
      getUpstreamBillingProbeSettings,
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn()
    },
    proxies: { getAll: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showWarning, showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token', isSimpleMode: false })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] }, loading: Boolean },
  template: `
    <div>
      <div v-for="row in data" :key="row.id">
        <span data-test="account-name">{{ row.name }}</span>
        <slot name="cell-groups" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `
})

const AccountGroupsCellStub = defineComponent({
  props: { groups: { type: Array, default: () => [] } },
  template: '<span data-test="account-groups">{{ groups.map(group => group.name).join(",") }}</span>'
})

const EditAccountModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null } },
  template: '<div data-test="edit-account">{{ show ? account?.name : "" }}</div>'
})

const AccountTestModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null } },
  template: '<div data-test="test-account">{{ show ? account?.name : "" }}</div>'
})

const AccountStatsModalStub = defineComponent({
  props: { show: Boolean, account: { type: Object, default: null } },
  template: '<div data-test="stats-account">{{ show ? account?.name : "" }}</div>'
})

function mountView(stubActionMenu = true) {
  return mount(AccountsView, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
        DataTable: DataTableStub,
        AccountTableActions: { template: '<div><slot name="after" /></div>' },
        AccountTableFilters: true,
        AccountBulkActionsBar: true,
        Pagination: true,
        ConfirmDialog: true,
        AccountActionMenu: stubActionMenu,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: AccountTestModalStub,
        AccountBatchTestModal: true,
        AccountStatsModal: AccountStatsModalStub,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountModal: true,
        EditAccountModal: EditAccountModalStub,
        BulkEditAccountModal: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: true,
        AccountTodayStatsCell: true,
        AccountGroupsCell: AccountGroupsCellStub,
        AccountUsageCell: true,
        UpstreamBillingRateCell: true,
        HelpTooltip: true,
        Icon: true,
        Teleport: stubActionMenu
      }
    }
  })
}

const listRow = {
  id: 42,
  name: 'compact row',
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  concurrency: 2,
  priority: 1,
  group_ids: [7],
  extra: {},
  credentials: {}
}

const fullAccount = {
  ...listRow,
  groups: [{ id: 7, name: 'codex', platform: 'openai' }],
  account_groups: [{ account_id: 42, group_id: 7 }],
  credentials: { api_key: 'redacted' },
  extra: { detail_only: true }
}

describe('admin AccountsView lite account list', () => {
  beforeEach(() => {
    localStorage.clear()
    listAccounts.mockReset().mockResolvedValue({ items: [listRow], total: 1, page: 1, page_size: 20, pages: 1 })
    listWithEtag.mockReset().mockResolvedValue({ notModified: true, etag: 'compact-etag', data: null })
    getById.mockReset().mockResolvedValue(fullAccount)
    refreshCredentials.mockReset().mockResolvedValue(fullAccount)
    getBatchTodayStats.mockReset().mockResolvedValue({ stats: {} })
    getUpstreamBillingProbeSettings.mockReset().mockResolvedValue({ enabled: true })
    getAllProxies.mockReset().mockResolvedValue([])
    getAllGroups.mockReset().mockResolvedValue([{ id: 7, name: 'codex', platform: 'openai' }])
    showError.mockReset()
    showWarning.mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('retains existing rows while refreshing and blocks actions until the replacement arrives', async () => {
    const wrapper = mountView()
    await flushPromises()
    let finish!: (value: unknown) => void
    listAccounts.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const pending = (wrapper.vm as any).load()
    await flushPromises()
    expect(wrapper.get('[data-test="account-name"]').text()).toBe(listRow.name)
    expect(wrapper.getComponent(DataTableStub).props('loading')).toBe(false)
    expect(wrapper.get('.accounts-table-stage').attributes('aria-busy')).toBe('true')
    expect(wrapper.get('.accounts-table-stage').attributes('inert')).toBeDefined()
    finish({ items: [{ ...listRow, name: 'updated row' }], total: 1, page: 1, page_size: 20, pages: 1 })
    await pending
    await flushPromises()
    expect(wrapper.get('[data-test="account-name"]').text()).toBe('updated row')
    expect(wrapper.get('.accounts-table-stage').attributes('aria-busy')).toBe('false')
    expect(wrapper.get('.accounts-table-stage').attributes('inert')).toBeUndefined()
    wrapper.unmount()
  })

  it('patches the refreshed account and displays the temporary warning after clicking refresh', async () => {
    refreshCredentials.mockResolvedValue({
      ...fullAccount,
      name: 'refreshed account',
      warning: 'missing_project_id_temporary',
      message: 'Token refreshed; project ID will be retried automatically',
    })
    const wrapper = mountView(false)
    await flushPromises()
    await wrapper.get('button[aria-label="common.more"]').trigger('click')
    const menu = new DOMWrapper(document.body.querySelector('.action-menu-content')!)
    await menu.findAll('button').find(button => button.text() === 'admin.accounts.refreshToken')!.trigger('click')
    await flushPromises()
    expect(refreshCredentials).toHaveBeenCalledWith(42)
    expect(wrapper.get('[data-test="account-name"]').text()).toBe('refreshed account')
    expect(showWarning).toHaveBeenCalledWith('Token refreshed; project ID will be retried automatically')
    expect(listAccounts).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('keeps lite=1 on the initial list request', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(listAccounts).toHaveBeenCalledWith(
      1,
      20,
      expect.objectContaining({ lite: '1' }),
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
    wrapper.unmount()
  })

  it('shows the edit skeleton immediately and ignores a response after close', async () => {
    let resolve!: (value: typeof fullAccount) => void
    getById.mockReturnValueOnce(new Promise(done => { resolve = done }))
    const wrapper = mountView()
    await flushPromises()
    const vm = wrapper.vm as any
    const pending = vm.handleEdit(listRow)
    await flushPromises()
    expect(wrapper.find('[data-testid="edit-account-shell"]').exists()).toBe(true)
    vm.closeEdit()
    resolve(fullAccount)
    await pending
    await flushPromises()
    expect(wrapper.find('[data-test="edit-account"]').exists()).toBe(false)
    expect(vm.edAcc).toBeNull()
    wrapper.unmount()
  })

  it('keeps the newest account when detail responses arrive out of order', async () => {
    let resolve!: (value: typeof fullAccount) => void
    getById.mockReturnValueOnce(new Promise(done => { resolve = done }))
    getById.mockResolvedValueOnce({ ...fullAccount, id: 43, name: 'new account' })
    const wrapper = mountView()
    await flushPromises()
    const vm = wrapper.vm as any
    const first = vm.handleEdit(listRow)
    await vm.handleEdit({ ...listRow, id: 43 })
    resolve(fullAccount)
    await first
    await flushPromises()
    expect(wrapper.get('[data-test="edit-account"]').text()).toContain('new account')
    wrapper.unmount()
  })

  it('restores valid platform and status filters on the first request', async () => {
    localStorage.setItem('account-filter-values', JSON.stringify({ platform: 'gemini', status: 'rate_limited' }))
    const wrapper = mountView()
    await flushPromises()
    expect(listAccounts.mock.calls[0][2]).toMatchObject({ platform: 'gemini', status: 'rate_limited', lite: '1' })
    wrapper.unmount()
  })

  it.each(['null', '[]', 'invalid', '{"platform":"mixed","status":"retired"}'])(
    'ignores malformed or retired persisted filters: %s', async (stored) => {
      localStorage.setItem('account-filter-values', stored)
      const wrapper = mountView()
      await flushPromises()
      expect(listAccounts.mock.calls[0][2]).toMatchObject({ platform: '', status: '' })
      wrapper.unmount()
    }
  )

  it('persists filter changes and resetting without storing search text', async () => {
    const wrapper = mountView()
    await flushPromises()
    const filters = wrapper.findComponent(AccountTableFilters)
    filters.vm.$emit('update:filters', { ...filters.props('filters'), platform: 'openai', status: 'active', search: 'private-search' })
    filters.vm.$emit('change')
    expect(JSON.parse(localStorage.getItem('account-filter-values')!)).toEqual({ platform: 'openai', status: 'active' })
    filters.vm.$emit('update:filters', { ...filters.props('filters'), platform: '', status: '' })
    filters.vm.$emit('change')
    expect(JSON.parse(localStorage.getItem('account-filter-values')!)).toEqual({ platform: '', status: '' })
    wrapper.unmount()
  })

  it('keeps filters usable when browser storage is unavailable', async () => {
    const failure = new Error('storage blocked')
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw failure })
    const wrapper = mountView()
    await flushPromises()
    const filters = wrapper.findComponent(AccountTableFilters)
    filters.vm.$emit('update:filters', { ...filters.props('filters'), platform: 'openai', status: 'active' })
    expect(() => filters.vm.$emit('change')).not.toThrow()
    expect(consoleError.mock.calls).toEqual([['Failed to load saved columns:', failure]])
    expect(filters.props('filters')).toMatchObject({ platform: 'openai', status: 'active' })
    wrapper.unmount()
  })

  it('maps group_ids through the group catalog for the table cell', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-test="account-groups"]').text()).toBe('codex')
    wrapper.unmount()
  })

  it('keeps the action menu open during internal scrolling but closes it on table scrolling', async () => {
    const wrapper = mountView(false)
    await flushPromises()

    const trigger = wrapper.get('button[aria-label="common.more"]')
    await trigger.trigger('click')
    const menu = new DOMWrapper(document.body.querySelector('.action-menu-content')!)
    menu.element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(true)

    menu.get('button').element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(true)

    wrapper.getComponent(DataTableStub).element.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(wrapper.findComponent(AccountActionMenu).props('show')).toBe(false)
    wrapper.unmount()
  })

  it('keeps lite=1 on automatic ETag refreshes', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    localStorage.setItem('account-auto-refresh', JSON.stringify({ enabled: true, interval_seconds: 5 }))
    const wrapper = mountView()
    await flushPromises()

    await vi.advanceTimersByTimeAsync(6000)
    await flushPromises()

    expect(listWithEtag).toHaveBeenCalledWith(
      1,
      20,
      expect.objectContaining({ lite: '1' }),
      expect.objectContaining({ etag: null })
    )
    wrapper.unmount()
  })

  it('loads the full account by id before opening edit, test, and stats actions', async () => {
    const wrapper = mountView()
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    expect(editButton).toBeTruthy()
    await editButton!.trigger('click')
    await flushPromises()
    expect(getById).toHaveBeenCalledWith(42)
    expect(wrapper.get('[data-test="edit-account"]').text()).toBe('compact row')

    const menu = wrapper.findComponent(AccountActionMenu)
    menu.vm.$emit('test', listRow)
    await flushPromises()
    expect(getById).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-test="test-account"]').text()).toBe('compact row')

    menu.vm.$emit('stats', listRow)
    await flushPromises()
    expect(getById).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-test="stats-account"]').text()).toBe('compact row')
    wrapper.unmount()
  })

  it('shows an error and keeps the modal closed when detail loading fails', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    getById.mockRejectedValueOnce(new Error('detail failed'))
    const wrapper = mountView()
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    await editButton!.trigger('click')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('detail failed')
    expect(wrapper.find('[data-test="edit-account"]').exists()).toBe(false)
    consoleError.mockRestore()
    wrapper.unmount()
  })
})
