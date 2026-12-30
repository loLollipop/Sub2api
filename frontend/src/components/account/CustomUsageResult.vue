<template>
  <div class="space-y-0.5 text-[11px] leading-4 tabular-nums" aria-live="polite">
    <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
      <span v-if="scopeLabel" class="text-gray-500 dark:text-gray-400">{{ scopeLabel }}</span>
      <span v-if="showUnlimited" class="font-semibold text-gray-900 dark:text-gray-100" data-testid="upstream-balance-unlimited">{{ labels.unlimited }}</span>
      <span v-else-if="remaining != null" class="whitespace-nowrap font-mono text-[13px] font-semibold leading-[18px] text-gray-900 dark:text-gray-100" data-testid="custom-usage-remaining">{{ number(remaining) }} <span class="font-sans text-[10px] font-normal text-gray-500 dark:text-gray-400">{{ result.unit }}</span></span>
      <span v-else class="text-gray-400">{{ result.configured ? '—' : labels.unavailable }}</span>
      <span v-if="result.stale" class="text-[11px] text-amber-600 dark:text-amber-400">{{ t('admin.accounts.customUsage.stale') }}</span>
    </div>
    <div v-if="showWallet" class="flex flex-wrap items-baseline gap-x-2" data-testid="upstream-wallet-balance">
      <span class="text-gray-500 dark:text-gray-400">{{ labels.wallet }}</span>
      <span class="whitespace-nowrap font-mono text-gray-900 dark:text-gray-100">{{ walletAmount }}</span>
    </div>
    <div v-if="result.used != null || result.total != null" class="font-mono text-[11px] text-gray-500 dark:text-gray-400">
      <span v-if="result.used != null">{{ number(result.used) }}</span>
      <span v-if="result.used != null && result.total != null" class="mx-1 text-gray-300 dark:text-dark-500">/</span>
      <span v-if="result.total != null">{{ number(result.total) }}</span>
      <span class="ml-1 font-sans">{{ result.unit }}</span>
    </div>
    <div v-if="result.updated_at" class="whitespace-nowrap text-[10px] leading-4 text-gray-500 dark:text-dark-400">
      <span v-if="!result.configured">{{ labels.updated }} </span><time :datetime="result.updated_at" :title="formatDateTime(result.updated_at)">{{ formatDateTime(result.updated_at) }}</time>
    </div>
    <div v-if="result.expires_at" class="text-[10px] text-gray-500 dark:text-gray-400">
      {{ labels.expires }} <time :datetime="result.expires_at">{{ formatDateTime(result.expires_at) }}</time>
    </div>
    <div v-if="result.error" class="text-amber-600 dark:text-amber-400" role="status">{{ t('admin.accounts.customUsage.queryFailed') }}</div>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CustomUsageResult } from '@/api/admin/customUsage'
import { formatDateTime } from '@/utils/format'
const props = defineProps<{ result: CustomUsageResult }>()
const { t, locale } = useI18n()
const number = (value: number) => Number.isFinite(value) ? new Intl.NumberFormat(locale.value, { maximumFractionDigits: 4 }).format(value) : '—'
const labels = computed(() => locale.value.startsWith('zh')
  ? { key: 'Key 剩余额度', wallet: '钱包余额', subscription: '订阅额度', unlimited: '无限', unavailable: '不可用', updated: '更新', expires: '到期' }
  : { key: 'Key quota left', wallet: 'Wallet balance', subscription: 'Subscription quota', unlimited: 'Unlimited', unavailable: 'Unavailable', updated: 'Updated', expires: 'Expires' }
)
const scopeLabel = computed(() => {
  switch (props.result.balance_scope) {
    case 'key_quota':
    case 'key_and_wallet':
      return labels.value.key
    case 'wallet':
      return labels.value.wallet
    case 'subscription':
      return labels.value.subscription
    default:
      return ''
  }
})
const remaining = computed(() => props.result.balance_scope === 'wallet'
  ? props.result.wallet_balance ?? props.result.remaining
  : props.result.remaining
)
// An unlimited Key can still be backed by a finite shared wallet.
const showUnlimited = computed(() => Boolean(props.result.unlimited) &&
  (props.result.balance_scope !== 'wallet' || remaining.value == null)
)
const showWallet = computed(() => props.result.balance_scope !== 'wallet' &&
  (props.result.wallet_balance != null || props.result.balance_scope === 'key_and_wallet')
)
const walletAmount = computed(() => props.result.wallet_balance == null
  ? labels.value.unavailable
  : [number(props.result.wallet_balance), props.result.unit].filter(Boolean).join(' ')
)
</script>
