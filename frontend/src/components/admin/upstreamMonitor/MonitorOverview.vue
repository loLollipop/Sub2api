<template>
  <section class="monitor-summary" :aria-label="text('余额与探测概览', 'Balance and probe overview')">
    <div class="summary-grid">
      <section class="summary-panel">
        <div class="panel-heading">
          <div>
            <h2>{{ text('余额汇总', 'Balance totals') }}</h2>
            <p>{{ text('各币种分别汇总，仅计入有效余额', 'Valid balances by currency') }}</p>
          </div>
          <select
            class="input mode-select"
            :aria-label="text('余额汇总口径', 'Balance grouping')"
            :value="mode"
            @change="emit('update:mode', ($event.target as HTMLSelectElement).value as UpstreamBalanceDedupMode)"
          >
            <option value="site">{{ text('按站点去重', 'By upstream site') }}</option>
            <option value="wallet">{{ text('按钱包去重', 'By wallet') }}</option>
            <option value="account">{{ text('按账号汇总', 'Per account') }}</option>
          </select>
        </div>

        <template v-if="overview">
          <div v-if="overview.currencies?.length" class="balance-grid">
            <div v-for="currency in overview.currencies" :key="currency.unit" class="currency">
              <div class="currency-unit">{{ currency.unit || text('未知币种', 'Unknown currency') }}</div>
              <strong>{{ formatBalance(currency.total, '', locale) }}</strong>
              <p>
                {{ text(`${currency.accounts} 个账号`, `${currency.accounts} accounts`) }}
                <template v-if="currency.collapsed_accounts">
                  · {{ text(`合并 ${currency.collapsed_accounts} 个`, `${currency.collapsed_accounts} merged`) }}
                </template>
                <template v-if="currency.dedup_mode === 'partial'">
                  · {{ text('部分去重', 'Partial deduplication') }}
                </template>
              </p>
            </div>
          </div>
          <p v-else class="empty">{{ text('暂无可计入汇总的余额。', 'No balances are available to total.') }}</p>
          <div class="balance-foot">
            <button type="button" class="summary-link" @click="emit('filter', undefined, true)">
              {{ text(`${overview.with_balance} / ${overview.total_accounts} 个账号有余额`, `${overview.with_balance} of ${overview.total_accounts} accounts with a balance`) }}
            </button>
            <span v-if="overview.unique_sites != null">{{ text(`${overview.unique_sites} 个站点`, `${overview.unique_sites} sites`) }}</span>
            <span v-if="overview.unique_wallets != null">{{ text(`${overview.unique_wallets} 个已确认钱包`, `${overview.unique_wallets} verified wallets`) }}</span>
          </div>
          <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-dark-300">
            <template v-if="mode === 'account'">
              {{ text('逐个账号统计可用额度，共享钱包可能重复计入。', 'Per-key availability. Shared wallets may be counted more than once.') }}
            </template>
            <template v-else-if="mode === 'wallet'">
              {{ text('仅合并归属明确的同一钱包。独立的 Key 额度单独计入。', 'Only verified wallets are merged. Independent key quotas count separately.') }}
            </template>
            <template v-else>
              {{ text('同站点按钱包归属合并。无法确认归属的钱包按站点合并，独立 Key 额度单独计入。', 'Group by site and wallet owner. Unverified wallets share a site total. Standalone key quotas count separately.') }}
            </template>
          </p>
        </template>
        <p v-else class="empty">{{ loading ? text('正在读取汇总…', 'Loading totals…') : text('汇总暂不可用', 'Totals unavailable') }}</p>
      </section>

      <section class="summary-panel">
        <div class="panel-heading">
          <div>
            <h2>{{ text('探测健康', 'Probe health') }}</h2>
            <p>{{ text('USD 余额 ≤ 5 或额度归零时提醒，不自动停调。', 'Alerts at USD 5 or less, or zero in any unit. No scheduling changes.') }}</p>
          </div>
          <span v-if="overview" class="alert-count">
            {{ text(`${overview.open_alerts} 条余额提醒`, `${overview.open_alerts} balance alerts`) }}
          </span>
        </div>
        <template v-if="overview">
          <div v-if="overview.total_accounts > 0" class="health-bar" aria-hidden="true">
            <span v-for="item in health" :key="item.key" :class="item.tone" :style="{ flexGrow: item.count }" />
            <span v-if="overview.pending" class="health-unknown" :style="{ flexGrow: overview.pending }" />
          </div>
          <div class="health-grid">
            <button
              v-for="item in health"
              :key="item.key"
              type="button"
              class="health-item"
              @click="emit('filter', item.key)"
            >
              <span class="health-label"><i :class="item.tone" />{{ balanceStatusLabel(item.key, text) }}</span>
              <strong>{{ item.count }}</strong>
            </button>
            <div v-if="overview.pending" class="health-item">
              <span class="health-label"><i class="health-unknown" />{{ balanceStatusLabel('pending', text) }}</span>
              <strong>{{ overview.pending }}</strong>
            </div>
          </div>
          <div v-if="overview.open_alerts_by_kind" class="balance-foot">
            <button type="button" class="summary-link" @click="emit('filter', 'low')">
              {{ text(`${overview.open_alerts_by_kind.balance_low ?? 0} 条低余额`, `${overview.open_alerts_by_kind.balance_low ?? 0} low balance`) }}
              ·
              {{ text(`${overview.open_alerts_by_kind.balance_depleted ?? 0} 条余额归零`, `${overview.open_alerts_by_kind.balance_depleted ?? 0} depleted`) }}
            </button>
          </div>
        </template>
        <p v-else class="empty">{{ loading ? text('正在读取状态…', 'Loading status…') : text('状态暂不可用', 'Status unavailable') }}</p>
      </section>
    </div>

    <section v-if="overview" class="summary-panel attention">
      <div class="panel-heading">
        <div>
          <h2>{{ text('待关注账号', 'Accounts needing attention') }}</h2>
          <p>{{ text('余额提醒与读取异常', 'Balance alerts and read issues') }}</p>
        </div>
        <button
          v-if="attention.length > 4"
          type="button"
          class="btn btn-secondary"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          {{ expanded ? text('收起', 'Show less') : text(`展开 ${attention.length} 个账号`, `Show all ${attention.length} accounts`) }}
        </button>
      </div>
      <ul v-if="attention.length" class="attention-list">
        <li v-for="account in visibleAttention" :key="account.account_id">
          <button type="button" class="attention-account" @click="emit('open', account)">
            <span class="min-w-0">
              <strong class="block truncate">{{ account.name }}</strong>
              <span class="block truncate text-xs text-[var(--signal-muted,#6b7280)]">{{ account.host || account.platform }}</span>
            </span>
            <MonitorBalanceStatus :account="account" :text="text" />
          </button>
        </li>
      </ul>
      <p v-else class="empty">{{ text('当前没有待关注账号。', 'No accounts need attention.') }}</p>
    </section>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type {
  UpstreamBalanceDedupMode, UpstreamBalanceFilter, UpstreamMonitorAccount, UpstreamMonitorOverview,
} from '@/api/admin/upstreamMonitor'
import MonitorBalanceStatus from './MonitorBalanceStatus.vue'
import { balanceStatusLabel, formatBalance } from './presentation'

const props = defineProps<{
  overview: UpstreamMonitorOverview | null
  mode: UpstreamBalanceDedupMode
  loading: boolean
  locale: string
  text: (zh: string, en: string) => string
}>()

const emit = defineEmits<{
  'update:mode': [value: UpstreamBalanceDedupMode]
  filter: [status?: UpstreamBalanceFilter, hasBalance?: boolean]
  open: [account: UpstreamMonitorAccount]
}>()

const health = computed<{ key: UpstreamBalanceFilter; count: number; tone: string }[]>(() => {
  const snapshot = props.overview
  if (!snapshot) return []
  return [
    { key: 'ok', count: snapshot.healthy, tone: 'health-ok' },
    { key: 'failed', count: snapshot.failed, tone: 'health-failed' },
    { key: 'stale', count: snapshot.stale, tone: 'health-stale' },
    { key: 'unknown', count: snapshot.unknown ?? 0, tone: 'health-unknown' },
    { key: 'unsupported', count: snapshot.unsupported, tone: 'health-unsupported' },
  ]
})
const expanded = ref(false)
const attention = computed(() => Array.from(
  new Map((props.overview?.attention ?? []).map(account => [account.account_id, account])).values(),
))
const visibleAttention = computed(() => expanded.value ? attention.value : attention.value.slice(0, 4))
</script>

<style scoped>
.monitor-summary { display: grid; gap: 16px; }
.summary-grid { display: grid; grid-template-columns: minmax(0, 1.12fr) minmax(0, 1fr); gap: 16px; }
.summary-panel {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--signal-line, #e5e7eb);
  border-radius: 12px;
  background: var(--signal-surface, #fff);
}
:global(.dark) .summary-panel {
  border-color: var(--signal-line, #334155);
  background: var(--signal-surface, #141b27);
}
.panel-heading { display: flex; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; }
.panel-heading h2 { margin: 0; font-size: 15px; font-weight: 650; }
.panel-heading p, .currency p, .balance-foot, .empty {
  margin: 4px 0 0;
  color: var(--signal-muted, #6b7280);
  font-size: 12px;
  line-height: 1.55;
}
.mode-select { width: auto; min-width: 8.5rem; font-size: 12px; }
.balance-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(130px, 100%), 1fr)); gap: 8px; margin-top: 14px; }
.currency {
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid var(--signal-line, #e5e7eb);
  border-radius: 8px;
  background: var(--signal-bg, transparent);
  overflow-wrap: anywhere;
}
.currency-unit { color: var(--signal-muted, #6b7280); font-size: 11px; font-weight: 600; }
.currency strong { display: block; margin-top: 3px; font-size: clamp(1.15rem, 2vw, 1.65rem); line-height: 1.1; font-variant-numeric: tabular-nums; }
.balance-foot { display: flex; align-items: center; flex-wrap: wrap; gap: 5px 14px; margin-top: 12px; }
.summary-link { font: inherit; color: var(--signal-accent, #2563eb); text-align: start; }
.summary-link:hover { text-decoration: underline; }
.alert-count { font-size: 12px; font-weight: 600; color: var(--signal-muted, #6b7280); }
.health-bar { display: flex; overflow: hidden; height: 5px; border-radius: 6px; margin: 17px 0 10px; }
.health-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(105px, 1fr)); gap: 3px 8px; margin-top: 8px; }
.health-item { display: flex; align-items: center; justify-content: space-between; gap: 6px; border-radius: 5px; text-align: start; padding: 6px; font-size: 12px; }
.health-item:hover, .attention-account:hover { background: var(--signal-bg, rgb(148 163 184 / 12%)); }
.health-label { display: inline-flex; align-items: center; gap: 5px; }
.health-label i { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; }
.health-ok { background: #1b9c75; }
.health-failed { background: #d95366; }
.health-stale { background: #e2a33e; }
.health-unknown { background: #7c8db7; }
.health-unsupported { background: #a1a1aa; }
.empty { margin-top: 12px; }
.attention-list { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(218px, 100%), 1fr)); gap: 8px; margin-top: 12px; }
.attention-account {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 10px;
  border: 1px solid var(--signal-line, #e5e7eb);
  border-radius: 7px;
  text-align: start;
  font-size: 13px;
}
@media (max-width: 820px) {
  .summary-grid { grid-template-columns: minmax(0, 1fr); }
  .health-item { min-height: 40px; }
}
</style>
