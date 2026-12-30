import { describe, expect, it, vi } from 'vitest'
import { groupsAPI } from '@/api/admin/groups'

const { put } = vi.hoisted(() => ({ put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { put } }))

describe('account group default rate requests', () => {
  it('sends only the account identity, expected cost and explicit price changes', async () => {
    const changes = [{ group_id: 9, expected_rate: 0.25, rate_multiplier: 0.3 }]
    put.mockResolvedValueOnce({ data: { updated: 1 } })
    await groupsAPI.updateAccountGroupRates(2, 0, changes)
    expect(put).toHaveBeenCalledTimes(1)
    expect(put).toHaveBeenCalledWith('/admin/groups/default-rates', {
      account_id: 2, expected_account_rate: 0, changes
    })
  })
})
