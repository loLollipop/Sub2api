import { describe, expect, it } from 'vitest'
import type { AccountListItem } from '@/types'
import { groupAccountsByUpstream, normalizeUpstreamLocatorInput, resolveAccountUpstreamKey } from '../accountUpstreamGroup'

const now = Date.parse('2026-12-30T00:00:00Z')
const account = (id: number, overrides: Partial<AccountListItem> = {}) =>
  ({ id, status: 'active', schedulable: true, ...overrides }) as AccountListItem

describe('account upstream grouping', () => {
  it('normalizes host names and preserves backend precedence', () => {
    expect(resolveAccountUpstreamKey(account(1, {
      credentials: {
        base_url: 'https://EXAMPLE.test.:443/path',
        api_base_urls: { chat_completions: 'https://other.test' }
      },
      extra: { upstream_billing_site: 'https://billing.test' }
    }))).toBe('example.test')
    expect(resolveAccountUpstreamKey(account(2, {
      credentials: {
        base_url: 'javascript:alert(1)',
        api_base_urls: { chat_completions: 'https://[::1]:8443/v1', responses: 'https://other.test' }
      }
    }))).toBe('[::1]:8443')
    expect(resolveAccountUpstreamKey(account(3, {
      extra: { upstream_billing_site: 'http://billing.test:80/api' }
    }))).toBe('billing.test')
    expect(resolveAccountUpstreamKey(account(4, {
      credentials: { api_key: 'https://ignored.test' }
    }))).toBe('__default__')
    expect(normalizeUpstreamLocatorInput(' https://EXAMPLE.test:8443/path ')).toBe('example.test:8443')
  })

  it('groups the page in count order and tallies health without reordering rows within a group', () => {
    const rows = [
      account(3, { credentials: { base_url: 'https://b.test' }, status: 'error' }),
      account(1, { credentials: { base_url: 'https://a.test' } }),
      account(2, { credentials: { base_url: 'http://a.test:80/v1' }, rate_limit_reset_at: '2026-12-30T01:00:00Z' }),
      account(4, { schedulable: false }),
      account(5)
    ]
    const groups = groupAccountsByUpstream(rows, now)
    expect(groups.map(group => [group.key, group.accounts.map(item => item.id), group.activeCount, group.issueCount]))
      .toEqual([
        ['a.test', [1, 2], 1, 1],
        ['b.test', [3], 0, 1],
        ['__default__', [4, 5], 1, 0]
      ])
  })
})
