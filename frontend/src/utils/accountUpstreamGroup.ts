import type { AccountListItem } from '@/types'
import { sanitizeUrl } from './url'

export const UPSTREAM_DEFAULT_GROUP_KEY = '__default__'

export interface AccountUpstreamGroup {
  key: string
  accounts: AccountListItem[]
  activeCount: number
  issueCount: number
}

function upstreamHostFromUrl(value: unknown): string {
  if (typeof value !== 'string') return ''
  const safe = sanitizeUrl(value.trim())
  if (!safe) return ''
  const url = new URL(safe)
  const hostname = url.hostname.toLowerCase().replace(/\.+$/, '')
  return hostname && (url.port ? hostname + ':' + url.port : hostname)
}

// Keep this precedence aligned with the account list's upstream_host filter.
export function resolveAccountUpstreamKey(
  account: Pick<AccountListItem, 'credentials' | 'extra'> & { upstream_host?: string }
): string {
  if (account.upstream_host) return account.upstream_host
  const credentials = account.credentials
  const baseUrls = credentials?.api_base_urls as Record<string, unknown> | undefined
  for (const candidate of [
    credentials?.base_url,
    baseUrls?.chat_completions,
    baseUrls?.responses,
    account.extra?.upstream_billing_site
  ]) {
    const host = upstreamHostFromUrl(candidate)
    if (host) return host
  }
  return UPSTREAM_DEFAULT_GROUP_KEY
}

export function groupAccountsByUpstream(accounts: readonly AccountListItem[], now: number): AccountUpstreamGroup[] {
  const groups = new Map<string, AccountUpstreamGroup>()
  for (const account of accounts) {
    const key = resolveAccountUpstreamKey(account)
    let group = groups.get(key)
    if (!group) {
      group = { key, accounts: [], activeCount: 0, issueCount: 0 }
      groups.set(key, group)
    }
    group.accounts.push(account)
    const hasIssue = account.status === 'error'
      || Date.parse(account.rate_limit_reset_at ?? '') > now
      || Date.parse(account.temp_unschedulable_until ?? '') > now
    if (hasIssue) group.issueCount++
    else if (account.status === 'active' && account.schedulable) group.activeCount++
  }
  const defaultGroup = groups.get(UPSTREAM_DEFAULT_GROUP_KEY)
  groups.delete(UPSTREAM_DEFAULT_GROUP_KEY)
  const ordered = [...groups.values()].sort(
    (left, right) => right.accounts.length - left.accounts.length || left.key.localeCompare(right.key)
  )
  if (defaultGroup) ordered.push(defaultGroup)
  return ordered
}

export function normalizeUpstreamLocatorInput(value: string): string {
  const trimmed = value.trim()
  if (trimmed.toLowerCase() === UPSTREAM_DEFAULT_GROUP_KEY) return UPSTREAM_DEFAULT_GROUP_KEY
  if (trimmed.includes('://')) return upstreamHostFromUrl(trimmed)
  if (!trimmed || /[\s/?#@\\]/.test(trimmed)) return ''
  return upstreamHostFromUrl('https://' + trimmed)
}
