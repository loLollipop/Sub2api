import { apiClient } from '../client'

export type UpstreamBalanceStatus = 'ok' | 'pending' | 'stale' | 'failed' | 'unsupported' | 'unknown'
export type UpstreamBalanceFilter = Exclude<UpstreamBalanceStatus, 'pending'> | 'low'
export type UpstreamBalanceDedupMode = 'site' | 'wallet' | 'account'
export type UpstreamBalanceSort = 'balance_asc' | 'balance_desc'
export type UpstreamBalanceScope = 'key_quota' | 'wallet' | 'key_and_wallet' | 'subscription' | 'unknown'

export interface UpstreamMonitorAccount {
  account_id: number
  name: string
  platform: string
  type?: string
  status?: string
  host: string
  upstream_kind?: string
  balance_source?: string
  balance_scope: UpstreamBalanceScope
  balance: number | null
  wallet_balance?: number | null
  wallet_status?: string
  unlimited: boolean
  unit: string
  unit_assumed?: boolean
  balance_status: UpstreamBalanceStatus
  balance_read_at: string | null
  balance_fresh_until?: string | null
  balance_error?: string
  last_sampled_at?: string | null
  low_balance: boolean
  alert_threshold?: number | null
  alert_enabled?: boolean
  auto_refresh_enabled?: boolean
}

export interface UpstreamCurrencyTotal {
  unit: string
  total: number
  accounts: number
  unique_wallets?: number
  unique_sites?: number
  collapsed_accounts?: number
  dedup_mode?: string
}

export interface UpstreamMonitorOverview {
  generated_at: string
  total_accounts: number
  with_balance: number
  healthy: number
  pending?: number
  stale: number
  failed: number
  unsupported: number
  unknown?: number
  currencies: UpstreamCurrencyTotal[]
  attention: UpstreamMonitorAccount[]
  last_sample_at?: string | null
  open_alerts: number
  unique_wallets?: number
  unique_sites?: number
  dedup_mode?: string
  open_alerts_by_kind?: Record<string, number>
}

export interface PageResult<T> {
  items: T[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface AccountQuery {
  page: number
  pageSize: number
  search?: string
  balanceStatus?: UpstreamBalanceFilter
  platform?: string
  sort?: UpstreamBalanceSort
  accountId?: number
  hasBalance?: boolean
}

export async function getOverview(mode: UpstreamBalanceDedupMode, signal?: AbortSignal): Promise<UpstreamMonitorOverview> {
  const { data } = await apiClient.get<UpstreamMonitorOverview>('/admin/upstream-monitor/overview', {
    params: { dedup_mode: mode },
    signal,
  })
  return data
}

export async function listAccounts(query: AccountQuery, signal?: AbortSignal): Promise<PageResult<UpstreamMonitorAccount>> {
  const { data } = await apiClient.get<PageResult<UpstreamMonitorAccount>>('/admin/upstream-monitor/accounts', {
    params: {
      page: query.page,
      page_size: query.pageSize,
      search: query.search || undefined,
      balance_status: query.balanceStatus || undefined,
      platform: query.platform || undefined,
      sort: query.sort || undefined,
      account_id: query.accountId || undefined,
      has_balance: query.hasBalance ? 'true' : undefined,
    },
    signal,
  })
  return data
}

export async function refreshAccount(accountId: number): Promise<UpstreamMonitorAccount> {
  const { data } = await apiClient.post<UpstreamMonitorAccount>(
    `/admin/upstream-monitor/accounts/${accountId}/refresh`,
  )
  return data
}
