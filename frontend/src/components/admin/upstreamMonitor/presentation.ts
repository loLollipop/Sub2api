import type { UpstreamMonitorAccount } from '@/api/admin/upstreamMonitor'

type Text = (zh: string, en: string) => string

export function formatBalance(value: number | null | undefined, unit: string, locale: string): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return [new Intl.NumberFormat(locale, { maximumFractionDigits: 8 }).format(value), unit].filter(Boolean).join(' ')
}

export function formatMonitorTime(value: string | null | undefined, locale: string): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

export function balanceScopeLabel(scope: string, text: Text): string {
  switch (scope) {
    case 'key_quota':
    case 'key_and_wallet':
      return text('Key 剩余', 'Key remaining')
    case 'wallet':
      return text('账号钱包', 'Account wallet')
    case 'subscription':
      return text('套餐剩余', 'Subscription remaining')
    default:
      return text('余额', 'Balance')
  }
}

export function balanceStatusLabel(status: string, text: Text): string {
  switch (status) {
    case 'ok':
      return text('正常', 'Healthy')
    case 'pending':
      return text('待查询', 'Pending')
    case 'stale':
      return text('已过期', 'Stale')
    case 'failed':
      return text('读取失败', 'Read failed')
    case 'unsupported':
      return text('暂不支持', 'Unsupported')
    case 'low':
      return text('低余额', 'Low balance')
    default:
      return text('未知', 'Unknown')
  }
}

export function balanceWarning(account: UpstreamMonitorAccount): 'depleted' | 'low' | null {
  if (account.balance_status !== 'ok') return null
  const amount = account.balance_scope === 'wallet'
    ? account.wallet_balance ?? account.balance
    : account.unlimited ? account.wallet_balance : account.balance
  if (amount != null && amount <= 0) return 'depleted'
  return account.low_balance ? 'low' : null
}

function csvCell(value: string | number | boolean | null | undefined): string {
  if (value == null) return '""'
  const raw = String(value)
  // Spreadsheet applications can evaluate formula prefixes even inside quoted cells.
  const safe = typeof value === 'string' && /^(?:[\t\r\n]|\s*[=+@-])/.test(raw) ? "'" + raw : raw
  return '"' + safe.replace(/"/g, '""') + '"'
}

export function accountsToCsv(accounts: UpstreamMonitorAccount[]): string {
  const headers = [
    'account_id', 'name', 'platform', 'host', 'source', 'balance_scope', 'balance', 'wallet_balance',
    'unit', 'unlimited', 'balance_status', 'low_balance', 'balance_read_at', 'balance_fresh_until',
  ]
  const rows = accounts.map(account => [
    account.account_id, account.name, account.platform, account.host, account.balance_source || account.upstream_kind,
    account.balance_scope, account.balance, account.wallet_balance, account.unit, account.unlimited, account.balance_status,
    account.low_balance, account.balance_read_at, account.balance_fresh_until,
  ])
  return '\uFEFF' + [headers, ...rows].map(row => row.map(csvCell).join(',')).join('\r\n') + '\r\n'
}
