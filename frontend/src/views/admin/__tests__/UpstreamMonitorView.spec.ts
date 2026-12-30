import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { saveAs } from 'file-saver'
import { useRoute } from 'vue-router'
import * as api from '@/api/admin/upstreamMonitor'
import type { UpstreamMonitorAccount } from '@/api/admin/upstreamMonitor'
import { accountsToCsv, balanceWarning } from '@/components/admin/upstreamMonitor/presentation'
import UpstreamMonitorView from '../UpstreamMonitorView.vue'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  const { ref } = await import('vue')
  return { ...actual, useI18n: () => ({ locale: ref('en') }) }
})
vi.mock('vue-router', () => ({ useRoute: vi.fn() }))
vi.mock('file-saver', () => ({ saveAs: vi.fn() }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/layout/PageHeader.vue', () => ({ default: { template: '<header><slot name="actions" /></header>' } }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/common/BaseDialog.vue', () => ({
  default: {
    props: ['show', 'title'],
    template: '<div v-if="show" role="dialog"><h3>{{ title }}</h3><slot /><slot name="footer" /></div>',
  },
}))
vi.mock('@/api/admin/upstreamMonitor', () => ({
  getOverview: vi.fn(),
  listAccounts: vi.fn(),
  refreshAccount: vi.fn(),
}))

function account(overrides: Partial<UpstreamMonitorAccount> = {}): UpstreamMonitorAccount {
  return {
    account_id: 42,
    name: 'Gateway',
    host: 'gateway.example',
    platform: 'openai',
    upstream_kind: 'newapi',
    balance_status: 'ok',
    balance_scope: 'key_and_wallet',
    balance: 0,
    wallet_balance: 23,
    low_balance: true,
    unlimited: false,
    unit: 'USD',
    balance_read_at: '2026-12-29T00:00:00Z',
    ...overrides,
  }
}

const result = (items = [account()], page = 1, pages = 1) => ({ items, page, pages, total: items.length, page_size: 20 })

beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(useRoute).mockReturnValue({ query: {} } as ReturnType<typeof useRoute>)
  vi.mocked(api.getOverview).mockResolvedValue({
    generated_at: '2026-12-29T00:00:00Z',
    total_accounts: 1,
    with_balance: 1,
    healthy: 1,
    stale: 0,
    failed: 0,
    unsupported: 0,
    currencies: [{ unit: 'USD', total: 23, accounts: 1 }],
    attention: [account()],
    open_alerts: 1,
    open_alerts_by_kind: { balance_depleted: 1 },
  })
  vi.mocked(api.listAccounts).mockResolvedValue(result())
})

describe('UpstreamMonitorView', () => {
  it('checks only eligible accounts when explicitly refreshing the page', async () => {
    const rows = [account({ account_id: 71 }), account({ account_id: 72, balance_status: 'unsupported' })]
    vi.mocked(api.listAccounts).mockResolvedValue({ ...result(), items: rows, total: rows.length })
    vi.mocked(api.refreshAccount).mockResolvedValue(rows[0])
    const wrapper = mount(UpstreamMonitorView)
    await flushPromises()
    expect(api.refreshAccount).not.toHaveBeenCalled()
    expect((wrapper.get('[data-test="monitor-auto"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.get('[data-test="monitor-check-page"]').trigger('click')
    await flushPromises()
    expect(api.refreshAccount).toHaveBeenCalledTimes(1)
    expect(api.refreshAccount).toHaveBeenCalledWith(71)
    wrapper.unmount()
  })

  it('loads saved snapshots and queries only the selected account on explicit refresh', async () => {
    const wrapper = mount(UpstreamMonitorView)
    await flushPromises()
    expect(api.getOverview).toHaveBeenCalledWith('site', expect.any(AbortSignal))
    expect(wrapper.get('table').text()).toContain('Key remaining')
    expect(wrapper.get('table').text()).toContain('Account wallet 23 USD')
    expect(wrapper.get('table').text()).toContain('Depleted')
    expect(api.refreshAccount).not.toHaveBeenCalled()

    await wrapper.get('table .account-link').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('gateway.example')
    expect(api.refreshAccount).not.toHaveBeenCalled()
    vi.mocked(api.refreshAccount).mockResolvedValue(account({ balance: 9, low_balance: false }))
    vi.mocked(api.listAccounts).mockResolvedValue(result([account({ balance: 9, low_balance: false })]))
    await wrapper.get('[role="dialog"] button.btn-primary').trigger('click')
    await flushPromises()
    expect(api.refreshAccount).toHaveBeenCalledOnce()
    expect(api.refreshAccount).toHaveBeenCalledWith(42)
    expect(api.getOverview).toHaveBeenCalledTimes(2)
    expect(api.listAccounts).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[role="dialog"]').text()).toContain('9 USD')
    wrapper.unmount()
  })

  it('uses the deep-linked account and sends independent grouping, filtering, paging, and export requests', async () => {
    vi.mocked(useRoute).mockReturnValue({ query: { account_id: '42' } } as ReturnType<typeof useRoute>)
    vi.mocked(api.listAccounts).mockResolvedValue(result([account()], 1, 2))
    const wrapper = mount(UpstreamMonitorView)
    await flushPromises()
    expect(api.listAccounts).toHaveBeenLastCalledWith(expect.objectContaining({ accountId: 42, page: 1 }), expect.any(AbortSignal))

    await wrapper.get('select[aria-label="Balance grouping"]').setValue('wallet')
    await flushPromises()
    expect(api.getOverview).toHaveBeenLastCalledWith('wallet', expect.any(AbortSignal))
    expect(api.listAccounts).toHaveBeenCalledTimes(1)

    const form = wrapper.get('form')
    await form.get('[type="search"]').setValue('gateway')
    await form.get('[type="checkbox"]').setValue(true)
    await form.findAll('select')[1].setValue('low')
    await form.findAll('select')[2].setValue('balance_asc')
    await form.trigger('submit')
    await flushPromises()
    const filters = { accountId: 42, search: 'gateway', hasBalance: true, balanceStatus: 'low', sort: 'balance_asc' }
    expect(api.listAccounts).toHaveBeenLastCalledWith(expect.objectContaining({ ...filters, page: 1 }), expect.any(AbortSignal))

    vi.mocked(api.listAccounts).mockResolvedValueOnce(result([account()], 2, 2))
    await wrapper.get('nav[aria-label="Account pages"] button:last-child').trigger('click')
    await flushPromises()
    expect(api.listAccounts).toHaveBeenLastCalledWith(expect.objectContaining({ ...filters, page: 2 }), expect.any(AbortSignal))

    vi.mocked(api.listAccounts)
      .mockResolvedValueOnce(result([account()], 1, 2))
      .mockResolvedValueOnce(result([account({ account_id: 43 })], 2, 2))
    await wrapper.get('header button:last-child').trigger('click')
    await flushPromises()
    expect(api.listAccounts).toHaveBeenNthCalledWith(4, expect.objectContaining({ ...filters, page: 1, pageSize: 100 }), expect.any(AbortSignal))
    expect(api.listAccounts).toHaveBeenNthCalledWith(5, expect.objectContaining({ ...filters, page: 2, pageSize: 100 }), expect.any(AbortSignal))
    expect(saveAs).toHaveBeenCalledOnce()
    expect(api.refreshAccount).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('Upstream monitor presentation', () => {
  it('keeps failed snapshots distinct from depleted balances and writes spreadsheet-safe CSV', () => {
    expect(balanceWarning(account({ balance_status: 'failed' }))).toBeNull()
    expect(balanceWarning(account({ balance: null, unlimited: true, wallet_balance: null, low_balance: false }))).toBeNull()
    expect(balanceWarning(account({ balance: 2 }))).toBe('low')
    const csv = accountsToCsv([account({ name: '=SUM(A1:A2)', host: 'host,"quoted"', balance: 0 })])
    expect(csv.charCodeAt(0)).toBe(0xfeff)
    expect(csv).toContain(`"'=SUM(A1:A2)"`)
    expect(csv).toContain('"host,""quoted"""')
    expect(csv).toContain('"key_and_wallet","0","23"')
  })
})
