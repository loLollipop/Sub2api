import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

import UserTokenRanking from '../UserTokenRanking.vue'

const getUserBreakdown = vi.fn()

vi.mock('@/api/admin/dashboard', () => ({
  getUserBreakdown: (...args: unknown[]) => getUserBreakdown(...args),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

const item = (id: number, tokens: number) => ({
  user_id: id,
  email: `u${id}@test.com`,
  requests: 1,
  input_tokens: tokens,
  output_tokens: 0,
  cache_tokens: 0,
  total_tokens: tokens,
  actual_cost: 0.5,
})

const mountRanking = (props: Record<string, unknown> = {}) =>
  mount(UserTokenRanking, {
    props: {
      startDate: '2026-07-01',
      endDate: '2026-07-08',
      filters: {},
      ...props,
    },
    global: { stubs: { Select: true, LoadingSpinner: true } },
  })

describe('UserTokenRanking', () => {
  beforeEach(() => {
    getUserBreakdown.mockReset()
    getUserBreakdown.mockResolvedValue({ users: [item(1, 100), item(2, 50)] })
  })

  it('loads on mount with shared filters and emits select-user with id + email on row click', async () => {
    const wrapper = mountRanking({ filters: { group_id: 3 }, model: 'claude-fable-5' })
    await flushPromises()

    expect(getUserBreakdown).toHaveBeenCalledWith(expect.objectContaining({
      group_id: 3,
      model: 'claude-fable-5',
      start_date: '2026-07-01',
      end_date: '2026-07-08',
      sort_by: 'total_tokens',
      limit: 50,
    }))

    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(2)

    await rows[0].trigger('click')
    expect(wrapper.emitted('select-user')![0]).toEqual([1, 'u1@test.com'])
  })

  it('reloads when shared filters change', async () => {
    const wrapper = mountRanking()
    await flushPromises()
    expect(getUserBreakdown).toHaveBeenCalledTimes(1)

    await wrapper.setProps({ filters: { user_id: 9, request_id: '=upstream-123' } })
    await flushPromises()

    expect(getUserBreakdown).toHaveBeenCalledTimes(2)
    expect(getUserBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({
      user_id: 9,
      request_id: '=upstream-123',
    }))
  })

  it('ranks by the chosen metric when token usage and actual cost differ', async () => {
    const highTokens = { ...item(1, 196_000_000), actual_cost: 0.8631 }
    const highCost = { ...item(2, 191_900_000), actual_cost: 17.8047 }
    getUserBreakdown.mockImplementation(({ sort_by }) => Promise.resolve({
      users: sort_by === 'actual_cost' ? [highCost, highTokens] : [highTokens, highCost],
    }))
    const wrapper = mountRanking()
    await flushPromises()

    expect(wrapper.get('tbody tr').text()).toContain(highTokens.email)
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('columns.totalTokens')

    const costHeader = wrapper.findAll('th button').find(button => button.text().endsWith('columns.cost'))!
    await costHeader.trigger('click')
    await flushPromises()

    expect(getUserBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ sort_by: 'actual_cost', limit: 50 }))
    expect(wrapper.get('tbody tr').text()).toContain(highCost.email)
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('columns.cost')
  })

  it('shows a request validation error instead of an empty ranking', async () => {
    getUserBreakdown.mockRejectedValueOnce({ message: 'Request ID must not be empty' })
    const wrapper = mountRanking({ filters: { request_id: '=' } })
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toBe('Request ID must not be empty')
  })
})
