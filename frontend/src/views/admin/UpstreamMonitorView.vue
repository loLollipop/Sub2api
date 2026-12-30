<template>
  <AppLayout>
    <div class="upstream-workspace">
      <PageHeader
        :title="text('上游余额监控', 'Upstream Balance Monitor')"
        :description="text('查看上游账号余额、Key 额度与最近探测结果。', 'Check upstream balances, Key quotas, and recent probe results.')"
      >
        <template #actions>
          <button type="button" class="btn btn-primary" data-test="monitor-check-page"
            :disabled="pageChecking || loadingAccounts || !!accountsError || !accounts.length || refreshingIds.size > 0"
            @click="checkPage()">
            {{ pageChecking ? text('正在查询…', 'Checking…') : text('刷新本页余额', 'Check page balances') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="loadingOverview || loadingAccounts" @click="reloadSnapshots">
            <Icon name="refresh" size="sm" class="mr-1.5" />
            {{ text('重载快照', 'Reload snapshots') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="exporting || loadingAccounts || !!accountsError || total === 0" @click="exportCsv">
            <Icon name="download" size="sm" class="mr-1.5" />
            {{ exporting ? text('正在导出…', 'Exporting…') : text('导出 CSV', 'Export CSV') }}
          </button>
        </template>
      </PageHeader>

      <div class="snapshot-time flex flex-wrap items-center gap-x-4 gap-y-2">
        <label class="inline-flex items-center gap-2 cursor-pointer">
          <input v-model="autoCheck" type="checkbox" data-test="monitor-auto" />
          {{ text('当前页每 10 分钟查询到期余额', 'Check due balances on this page every 10 min') }}
        </label>
        <span v-if="overview?.generated_at">
        {{ text('快照生成于', 'Snapshot generated') }} {{ time(overview.generated_at) }}</span>
      </div>
      <p v-if="overviewError" class="feedback error" role="alert">{{ overviewError }}</p>
      <p v-if="actionError" class="feedback error" role="alert">{{ actionError }}</p>
      <p v-if="notice" class="feedback notice" role="status">{{ notice }}</p>

      <MonitorOverview
        v-model:mode="mode"
        :overview="overview"
        :loading="loadingOverview"
        :locale="locale"
        :text="text"
        @filter="openFilteredAccounts"
        @open="openDetails"
      />

      <section class="accounts-panel" aria-labelledby="upstream-accounts-title">
        <div class="accounts-heading">
          <div>
            <h2 id="upstream-accounts-title" ref="accountsHeading" tabindex="-1">{{ text('账号明细', 'Account details') }}</h2>
            <p>{{ text('查看保存的余额与读取时间，或单独查询指定账号的余额。', 'View saved balances and read times, or request a fresh balance for a specific account.') }}</p>
          </div>
          <span v-if="!loadingAccounts && !accountsError" class="results-count">{{ text(`${total} 个账号`, `${total} accounts`) }}</span>
        </div>

        <form class="account-filters" @submit.prevent="applyFilters">
          <label class="filter-search">
            <span>{{ text('搜索', 'Search') }}</span>
            <input v-model.trim="draft.search" class="input" type="search" :placeholder="text('账号名称或站点', 'Account name or site')" />
          </label>
          <label>
            <span>{{ text('账号 ID', 'Account ID') }}</span>
            <input v-model.trim="draft.accountId" class="input" inputmode="numeric" pattern="[0-9]+" placeholder="ID" />
          </label>
          <label>
            <span>{{ text('平台', 'Platform') }}</span>
            <select v-model="draft.platform" class="input">
              <option value="">{{ text('全部平台', 'All platforms') }}</option>
              <option v-for="item in platformOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>
          <label>
            <span>{{ text('余额状态', 'Balance status') }}</span>
            <select v-model="draft.status" class="input">
              <option value="">{{ text('全部状态', 'All statuses') }}</option>
              <option v-for="status in statuses" :key="status" :value="status">{{ balanceStatusLabel(status, text) }}</option>
            </select>
          </label>
          <label>
            <span>{{ text('排序', 'Sort') }}</span>
            <select v-model="draft.sort" class="input">
              <option value="">{{ text('默认顺序', 'Default order') }}</option>
              <option value="balance_asc">{{ text('余额从低到高', 'Balance low to high') }}</option>
              <option value="balance_desc">{{ text('余额从高到低', 'Balance high to low') }}</option>
            </select>
          </label>
          <div class="filter-actions">
            <label class="balance-check"><input v-model="draft.hasBalance" type="checkbox" /> {{ text('仅有余额', 'With balance only') }}</label>
            <button type="submit" class="btn btn-primary">{{ text('筛选', 'Apply filters') }}</button>
            <button type="button" class="btn btn-secondary" @click="resetFilters">{{ text('重置', 'Reset') }}</button>
          </div>
        </form>

        <p v-if="filterError" class="feedback error table-message" role="alert">{{ filterError }}</p>
        <p v-if="accountsError" class="feedback error table-message" role="alert">{{ accountsError }}</p>
        <div :aria-busy="loadingAccounts">
          <p v-if="loadingAccounts && !accounts.length" class="table-message" role="status">{{ text('正在读取账号…', 'Loading accounts…') }}</p>
          <p v-else-if="!accounts.length && !accountsError" class="table-message">{{ text('没有符合筛选条件的账号。', 'No accounts match the filters.') }}</p>
          <div v-if="accounts.length" class="table-wrap">
            <table class="account-table" role="table" :aria-label="text('上游账号余额', 'Upstream account balances')">
              <thead role="rowgroup">
                <tr role="row">
                  <th role="columnheader" scope="col">{{ text('账号', 'Account') }}</th>
                  <th role="columnheader" scope="col">{{ text('余额', 'Balance') }}</th>
                  <th role="columnheader" scope="col">{{ text('探测状态', 'Probe status') }}</th>
                  <th role="columnheader" scope="col">{{ text('来源 / 读取时间', 'Source / read at') }}</th>
                  <th role="columnheader" scope="col">{{ text('操作', 'Actions') }}</th>
                </tr>
              </thead>
              <tbody role="rowgroup">
                <tr v-for="account in accounts" :key="account.account_id" role="row">
                  <td role="cell">
                    <button type="button" class="account-link" @click="openDetails(account)">{{ account.name }}</button>
                    <p class="cell-subtle">#{{ account.account_id }} · {{ account.platform }}</p>
                    <p v-if="account.host" class="cell-subtle">{{ account.host }}</p>
                  </td>
                  <td role="cell">
                    <span class="mobile-field" aria-hidden="true">{{ text('余额', 'Balance') }}</span>
                    <MonitorBalance :account="account" :text="text" :locale="locale" />
                  </td>
                  <td role="cell">
                    <span class="mobile-field" aria-hidden="true">{{ text('探测状态', 'Probe status') }}</span>
                    <MonitorBalanceStatus :account="account" :text="text" />
                  </td>
                  <td role="cell">
                    <span class="mobile-field" aria-hidden="true">{{ text('来源 / 读取时间', 'Source / read at') }}</span>
                    <p class="source-label">{{ source(account) }}</p>
                    <p class="cell-subtle">{{ time(account.balance_read_at) }}</p>
                  </td>
                  <td role="cell" class="action-cell">
                    <button
                      type="button"
                      class="btn btn-secondary"
                      :disabled="pageChecking || refreshingIds.has(account.account_id) || account.balance_status === 'unsupported'"
                      :aria-label="text(`刷新 ${account.name} 的余额`, `Refresh balance for ${account.name}`)"
                      @click="refreshBalance(account)"
                    >
                      {{ refreshingIds.has(account.account_id) ? text('查询中…', 'Checking…') : text('刷新余额', 'Refresh balance') }}
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <nav v-if="pages > 1" class="paging" :aria-label="text('账号分页', 'Account pages')">
          <button type="button" class="btn btn-secondary" :disabled="page <= 1 || loadingAccounts" @click="loadAccounts(page - 1)">{{ text('上一页', 'Previous') }}</button>
          <span>{{ page }} / {{ pages }}</span>
          <button type="button" class="btn btn-secondary" :disabled="page >= pages || loadingAccounts" @click="loadAccounts(page + 1)">{{ text('下一页', 'Next') }}</button>
        </nav>
      </section>
    </div>

    <BaseDialog :show="selected !== null" :title="selected?.name ?? ''" placement="right" @close="selected = null">
      <div v-if="selected" class="detail">
        <div class="detail-snapshot">
          <MonitorBalance :account="selected" :text="text" :locale="locale" />
          <MonitorBalanceStatus :account="selected" :text="text" />
        </div>
        <dl class="detail-fields">
          <dt>{{ text('账号 ID', 'Account ID') }}</dt><dd>#{{ selected.account_id }}</dd>
          <dt>{{ text('平台', 'Platform') }}</dt><dd>{{ selected.platform }}</dd>
          <dt>{{ text('上游站点', 'Upstream site') }}</dt><dd>{{ selected.host || '—' }}</dd>
          <dt>{{ text('余额来源', 'Balance source') }}</dt><dd>{{ source(selected) }}</dd>
          <dt>{{ text('读取时间', 'Read at') }}</dt><dd>{{ time(selected.balance_read_at) }}</dd>
          <template v-if="selected.balance_fresh_until">
            <dt>{{ text('有效至', 'Fresh until') }}</dt><dd>{{ time(selected.balance_fresh_until) }}</dd>
          </template>
          <template v-if="selected.last_sampled_at">
            <dt>{{ text('最近保存', 'Last sampled') }}</dt><dd>{{ time(selected.last_sampled_at) }}</dd>
          </template>
          <template v-if="selected.alert_enabled && selected.alert_threshold != null">
            <dt>{{ text('提醒阈值', 'Alert threshold') }}</dt><dd>{{ formatBalance(selected.alert_threshold, selected.unit, locale) }}</dd>
          </template>
        </dl>
        <p v-if="selected.balance_error" class="feedback error">{{ selected.balance_error }}</p>
        <p v-if="detailError" class="feedback error" role="alert">{{ detailError }}</p>
      </div>
      <template #footer>
        <button type="button" class="btn btn-secondary" @click="selected = null">{{ text('关闭', 'Close') }}</button>
        <button
          v-if="selected"
          type="button"
          class="btn btn-primary"
          :disabled="pageChecking || refreshingIds.has(selected.account_id) || selected.balance_status === 'unsupported'"
          @click="refreshBalance(selected)"
        >
          {{ refreshingIds.has(selected.account_id) ? text('查询中…', 'Checking…') : text('刷新余额', 'Refresh balance') }}
        </button>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { saveAs } from 'file-saver'
import { CONCRETE_PLATFORM_OPTIONS as platformOptions } from '@/constants/platforms'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/layout/PageHeader.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import MonitorOverview from '@/components/admin/upstreamMonitor/MonitorOverview.vue'
import MonitorBalance from '@/components/admin/upstreamMonitor/MonitorBalance.vue'
import MonitorBalanceStatus from '@/components/admin/upstreamMonitor/MonitorBalanceStatus.vue'
import { accountsToCsv, balanceStatusLabel, formatBalance, formatMonitorTime } from '@/components/admin/upstreamMonitor/presentation'
import { getOverview, listAccounts, refreshAccount } from '@/api/admin/upstreamMonitor'
import type {
  AccountQuery, UpstreamBalanceDedupMode, UpstreamBalanceFilter, UpstreamBalanceSort,
  UpstreamMonitorAccount, UpstreamMonitorOverview,
} from '@/api/admin/upstreamMonitor'

const { locale } = useI18n()
const route = useRoute()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const time = (value?: string | null) => formatMonitorTime(value, locale.value)
const source = (account: UpstreamMonitorAccount) => account.balance_source || account.upstream_kind || '—'
const statuses: UpstreamBalanceFilter[] = ['ok', 'failed', 'stale', 'unknown', 'unsupported', 'low']
function accountIdFromRoute(): string {
  const value = route.query.account_id ?? route.query.accountId
  return typeof value === 'string' && /^[1-9][0-9]*$/.test(value) && Number.isSafeInteger(Number(value)) ? value : ''
}

const mode = ref<UpstreamBalanceDedupMode>('site')
const overview = ref<UpstreamMonitorOverview | null>(null)
const accounts = ref<UpstreamMonitorAccount[]>([])
const selected = ref<UpstreamMonitorAccount | null>(null)
const accountsHeading = ref<HTMLHeadingElement | null>(null)
const loadingOverview = ref(false)
const loadingAccounts = ref(false)
const refreshingIds = reactive(new Set<number>())
const autoCheck = ref(false)
const pageChecking = ref(false)
let checkTimer: ReturnType<typeof setInterval> | undefined

// Bound upstream reads to the current page. Navigation cancels queued reads.
async function checkPage(automatic = false) {
  if (!active || pageChecking.value || loadingAccounts.value || accountsError.value || refreshingIds.size) return
  const request = accountsRequest
  const pending = accounts.value.filter(a => a.balance_status !== 'unsupported' &&
    (!automatic || a.auto_refresh_enabled === true && a.balance_status !== 'pending' &&
      (!a.balance_fresh_until || Date.parse(a.balance_fresh_until) <= Date.now())))
  if (!pending.length) {
    if (!automatic) notice.value = text('本页暂无可查询的账号。', 'No eligible accounts on this page.')
    return
  }
  pageChecking.value = true
  notice.value = actionError.value = ''
  let done = 0
  let failed = 0
  const worker = async () => {
    while (active && request === accountsRequest && (!automatic || (autoCheck.value && !document.hidden))) {
      const account = pending.shift()
      if (!account) return
      const id = account.account_id
      refreshingIds.add(id)
      try {
        const updated = await refreshAccount(id)
        if (updated.balance_status === 'ok') done++
        else failed++
        if (active && selected.value?.account_id === id) selected.value = updated
      } catch {
        failed++
      } finally {
        refreshingIds.delete(id)
      }
    }
  }
  try {
    await Promise.all([worker(), worker()])
    if (!active || request !== accountsRequest) return
    notice.value = text('成功读取 ' + done + ' 个，未成功 ' + failed + ' 个。', done + ' checked, ' + failed + ' unsuccessful.')
    await reloadSnapshots()
  } finally {
    pageChecking.value = false
  }
}

watch(autoCheck, enabled => {
  clearInterval(checkTimer)
  if (enabled) checkTimer = setInterval(() => {
    if (!document.hidden) void checkPage(true)
  }, 600000)
})
const exporting = ref(false)
const overviewError = ref('')
const accountsError = ref('')
const actionError = ref('')
const detailError = ref('')
const filterError = ref('')
const notice = ref('')
const page = ref(1)
const pages = ref(1)
const total = ref(0)
const pageSize = 20
const draft = reactive({
  search: '', platform: '', status: '' as UpstreamBalanceFilter | '', sort: '' as UpstreamBalanceSort | '',
  hasBalance: false, accountId: accountIdFromRoute(),
})
const applied = ref<Omit<AccountQuery, 'page' | 'pageSize'>>({
  accountId: Number(draft.accountId) || undefined,
})
let overviewRequest: AbortController | undefined
let accountsRequest: AbortController | undefined
let exportRequest: AbortController | undefined
let active = true

async function loadOverview() {
  overviewRequest?.abort()
  const request = overviewRequest = new AbortController()
  const requestedMode = mode.value
  loadingOverview.value = true
  overviewError.value = ''
  try {
    const snapshot = await getOverview(requestedMode, request.signal)
    if (!request.signal.aborted) overview.value = snapshot
  } catch {
    if (!request.signal.aborted) overviewError.value = text('汇总读取失败，请重载快照。', 'Could not load the overview. Reload snapshots to retry.')
  } finally {
    if (!request.signal.aborted) loadingOverview.value = false
  }
}

async function loadAccounts(target: number, reset = false) {
  accountsRequest?.abort()
  const request = accountsRequest = new AbortController()
  loadingAccounts.value = true
  accountsError.value = ''
  if (reset) {
    accounts.value = []
    page.value = 1
    pages.value = 1
    total.value = 0
  }
  const query = { ...applied.value, page: target, pageSize }
  try {
    let result = await listAccounts(query, request.signal)
    if (request.signal.aborted) return
    const lastPage = Math.max(1, result.pages)
    if (target > lastPage) result = await listAccounts({ ...query, page: lastPage }, request.signal)
    if (request.signal.aborted) return
    accounts.value = result.items ?? []
    total.value = result.total
    page.value = result.page
    pages.value = Math.max(1, result.pages)
  } catch {
    if (!request.signal.aborted) accountsError.value = text('账号读取失败，请重载快照。', 'Could not load accounts. Reload snapshots to retry.')
  } finally {
    if (!request.signal.aborted) loadingAccounts.value = false
  }
}

function reloadSnapshots() {
  return Promise.all([loadOverview(), loadAccounts(page.value)])
}

function applyFilters() {
  const id = draft.accountId ? Number(draft.accountId) : undefined
  if (id !== undefined && (!Number.isSafeInteger(id) || id <= 0)) {
    filterError.value = text('请输入有效的正整数账号 ID。', 'Enter a valid positive account ID.')
    return
  }
  filterError.value = ''
  applied.value = {
    search: draft.search,
    accountId: id,
    platform: draft.platform,
    balanceStatus: draft.status || undefined,
    sort: draft.sort || undefined,
    hasBalance: draft.hasBalance,
  }
  void loadAccounts(1, true)
}

function resetFilters() {
  Object.assign(draft, { search: '', platform: '', status: '', sort: '', hasBalance: false, accountId: '' })
  applyFilters()
}

async function openFilteredAccounts(status?: UpstreamBalanceFilter, hasBalance = false) {
  Object.assign(draft, { search: '', platform: '', status: status ?? '', sort: '', hasBalance, accountId: '' })
  applyFilters()
  await nextTick()
  accountsHeading.value?.focus({ preventScroll: true })
  accountsHeading.value?.scrollIntoView?.({ block: 'start' })
}

function openDetails(account: UpstreamMonitorAccount) {
  detailError.value = ''
  selected.value = account
}

async function refreshBalance(account: UpstreamMonitorAccount) {
  const id = account.account_id
  if (pageChecking.value || refreshingIds.has(id) || account.balance_status === 'unsupported') return
  refreshingIds.add(id)
  actionError.value = ''
  detailError.value = ''
  notice.value = ''
  try {
    const updated = await refreshAccount(id)
    if (!active) return
    accounts.value = accounts.value.map(row => row.account_id === id ? updated : row)
    if (selected.value?.account_id === id) selected.value = updated
    if (updated.balance_status === 'ok') {
      notice.value = text(`已更新「${account.name}」的余额。`, `Balance updated for ${account.name}.`)
    } else {
      const message = text(`「${account.name}」余额查询结果：`, `Balance check for ${account.name}: `) + balanceStatusLabel(updated.balance_status, text)
      if (selected.value?.account_id === id) detailError.value = message
      else actionError.value = message
    }
    await reloadSnapshots()
  } catch {
    if (!active) return
    const message = text(`「${account.name}」的余额查询未完成。`, `Could not complete the balance check for ${account.name}.`)
    if (selected.value?.account_id === id) detailError.value = message
    else actionError.value = message
  } finally {
    refreshingIds.delete(id)
  }
}

async function exportCsv() {
  if (exporting.value) return
  exporting.value = true
  actionError.value = ''
  const request = exportRequest = new AbortController()
  const query = { ...applied.value, pageSize: 100 }
  const rows = new Map<number, UpstreamMonitorAccount>()
  try {
    let target = 1
    let lastPage = 1
    while (target <= lastPage && !request.signal.aborted) {
      const result = await listAccounts({ ...query, page: target }, request.signal)
      for (const row of result.items ?? []) rows.set(row.account_id, row)
      lastPage = result.pages
      target += 1
    }
    if (!request.signal.aborted) {
      const contents = accountsToCsv(Array.from(rows.values()))
      saveAs(new Blob([contents], { type: 'text/csv;charset=utf-8' }), `upstream-monitor-${new Date().toISOString().slice(0, 10)}.csv`)
    }
  } catch {
    if (!request.signal.aborted) actionError.value = text('CSV 导出失败，请重试。', 'Could not export CSV. Try again.')
  } finally {
    if (!request.signal.aborted) exporting.value = false
  }
}

watch(mode, () => {
  overview.value = null
  void loadOverview()
})
watch(() => route.query.account_id ?? route.query.accountId, () => {
  draft.accountId = accountIdFromRoute()
  applyFilters()
})
onMounted(reloadSnapshots)
onBeforeUnmount(() => {
  active = false
  clearInterval(checkTimer)
  overviewRequest?.abort()
  accountsRequest?.abort()
  exportRequest?.abort()
})
</script>

<style scoped>
.upstream-workspace { display: grid; gap: 16px; min-width: 0; color: var(--signal-text, inherit); }
.snapshot-time { margin-top: -6px; color: var(--signal-muted, #6b7280); font-size: 12px; }
.accounts-panel {
  min-width: 0;
  border: 1px solid var(--signal-line, #e5e7eb);
  border-radius: 12px;
  background: var(--signal-surface, #fff);
  overflow: hidden;
}
:global(.dark) .accounts-panel { border-color: var(--signal-line, #334155); background: var(--signal-surface, #141b27); }
.accounts-heading { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 8px; padding: 16px; }
.accounts-heading h2 { margin: 0; font-size: 15px; font-weight: 650; scroll-margin-top: 6rem; }
.accounts-heading p, .results-count, .cell-subtle { color: var(--signal-muted, #6b7280); font-size: 12px; }
.accounts-heading p { margin: 4px 0 0; }
.results-count { font-variant-numeric: tabular-nums; }
.account-filters {
  display: grid;
  grid-template-columns: minmax(11rem, 1.5fr) repeat(4, minmax(6rem, 1fr));
  gap: 10px;
  padding: 0 16px 14px;
}
.account-filters label > span { display: block; margin-bottom: 4px; color: var(--signal-muted, #6b7280); font-size: 12px; }
.account-filters .input { min-width: 0; font-size: 13px; }
.filter-actions { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.balance-check { display: inline-flex; min-height: 36px; align-items: center; gap: 7px; margin-right: auto; font-size: 13px; }
.balance-check input { accent-color: var(--signal-accent, #2563eb); }
.account-table { width: 100%; border-collapse: collapse; }
.account-table th, .account-table td { padding: 11px 12px; text-align: start; vertical-align: top; border-top: 1px solid var(--signal-line, #e5e7eb); }
.account-table th { color: var(--signal-muted, #6b7280); background: var(--signal-bg, rgb(148 163 184 / 9%)); font-size: 12px; font-weight: 600; }
.account-table td { overflow-wrap: anywhere; font-size: 13px; }
.account-table :is(th, td):first-child { padding-left: 16px; }
.account-table :is(th, td):last-child { padding-right: 16px; }
.account-link { color: var(--signal-accent, #2563eb); font-weight: 650; text-align: start; }
.account-link:hover { text-decoration: underline; }
.cell-subtle { margin-top: 2px; }
.action-cell .btn { white-space: nowrap; }
.paging { display: flex; align-items: center; justify-content: flex-end; gap: 10px; padding: 12px 16px; border-top: 1px solid var(--signal-line, #e5e7eb); font-size: 13px; font-variant-numeric: tabular-nums; }
.mobile-field { display: none; }
.table-message { padding: 16px; font-size: 13px; }
.feedback { border-radius: 8px; padding: 9px 12px; font-size: 13px; overflow-wrap: anywhere; }
.feedback.error { @apply bg-rose-50 text-rose-800 dark:bg-rose-950/50 dark:text-rose-200; }
.feedback.notice { @apply bg-emerald-50 text-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-200; }
.accounts-panel .feedback { margin: 0 16px 12px; }
.detail { display: grid; gap: 14px; }
.detail-snapshot { display: flex; align-items: flex-start; flex-wrap: wrap; justify-content: space-between; gap: 12px; }
.detail-fields { display: grid; grid-template-columns: minmax(5rem, 0.7fr) minmax(0, 1fr); gap: 8px 12px; font-size: 13px; }
.detail-fields dt { color: var(--signal-muted, #6b7280); }
.detail-fields dd { overflow-wrap: anywhere; }
@media (max-width: 720px) {
  .account-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .filter-search { grid-column: 1 / -1; }
  .account-table, .account-table tbody { display: block; }
  .account-table thead { position: absolute; width: 1px; height: 1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .account-table tbody tr {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding: 12px 16px;
    gap: 10px 14px;
    border-top: 1px solid var(--signal-line, #e5e7eb);
  }
  .account-table tbody td { display: block; padding: 0; border: 0; }
  .account-table tbody td:first-child { grid-column: 1 / -1; padding-left: 0; }
  .account-table tbody td:last-child { align-self: end; justify-self: end; padding-right: 0; }
  .mobile-field { display: block; margin-bottom: 2px; color: var(--signal-muted, #6b7280); font-size: 11px; }
  .paging { justify-content: space-between; }
  .btn { min-height: 40px; }
}
</style>
