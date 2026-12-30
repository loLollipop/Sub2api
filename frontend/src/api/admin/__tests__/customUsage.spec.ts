import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getCachedUsage, getConfig, queryUsage, refreshUpstreamBalance, saveConfig } from '../customUsage'
import { createUsageDraft } from '@/utils/customUsage'
const client = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: client }))
describe('custom usage API contract', () => {
  beforeEach(() => { vi.resetAllMocks(); Object.values(client).forEach(fn => fn.mockResolvedValue({ data: {} })) })
  it('reads and saves configuration using the shared API client', async () => {
    const signal = new AbortController().signal
    const config = createUsageDraft('https://example.test')
    await getConfig(8, signal); await saveConfig(8, config, signal)
    expect(client.get).toHaveBeenCalledWith('/admin/accounts/8/custom-usage-config', { signal })
    expect(client.put).toHaveBeenCalledWith('/admin/accounts/8/custom-usage-config', config, { signal })
  })
  it('tests draft without PUT and preserves force / abort signal', async () => {
    const signal = new AbortController().signal
    const body = { force: true, config: createUsageDraft('https://example.test') }
    await queryUsage(8, body, signal)
    expect(client.post).toHaveBeenCalledWith('/admin/accounts/8/custom-usage-query', body, { signal, timeout: 35000 })
    expect(client.put).not.toHaveBeenCalled()
  })
  it('reads a relay balance through the balance-only endpoint and normalizes monitor data', async () => {
    const signal = new AbortController().signal
    client.post.mockResolvedValue({
      data: {
        balance: 0, wallet_balance: 4, balance_scope: 'key_and_wallet', unlimited: false,
        unit: 'USD', balance_status: 'failed', balance_error: 'private-token',
        balance_read_at: '2026-09-24T00:00:00Z', upstream_kind: 'sub2api',
        usage: { used: 10, limit: 10, expires_at: '2026-10-24T00:00:00Z' }
      }
    })
    const result = await refreshUpstreamBalance(8, signal)
    expect(client.post).toHaveBeenCalledWith('/admin/upstream-monitor/accounts/8/refresh', {}, { signal, timeout: 35000 })
    expect(result).toMatchObject({
      enabled: false, configured: false, remaining: 0, wallet_balance: 4,
      balance_scope: 'key_and_wallet', source: 'sub2api', error: 'upstream_balance_failed',
      expires_at: '2026-10-24T00:00:00Z', used: 10, total: 10
    })
    expect(JSON.stringify(result)).not.toContain('private-token')
  })
  it('only reads the batch cache and enforces 50 distinct positive IDs', async () => {
    await getCachedUsage([1, 1, 2])
    expect(client.post).toHaveBeenCalledWith('/admin/accounts/custom-usage-batch', { account_ids: [1, 2] }, { signal: undefined })
    await expect(getCachedUsage(Array.from({ length: 51 }, (_, i) => i + 1))).rejects.toThrow()
    await expect(getCachedUsage([-1])).rejects.toThrow()
    expect(await getCachedUsage([])).toEqual({ items: {} })
    expect(client.post).toHaveBeenCalledTimes(1)
  })
})
