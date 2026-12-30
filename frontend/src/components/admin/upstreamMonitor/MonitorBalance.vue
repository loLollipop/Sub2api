<template>
  <div class="space-y-1">
    <p class="font-semibold tabular-nums text-[var(--signal-text,inherit)]">
      {{ primaryValue }}
    </p>
    <p class="text-xs text-[var(--signal-muted,#6b7280)]">
      {{ balanceScopeLabel(account.balance_scope, text) }}
      <span v-if="account.unit_assumed"> · {{ text('推定币种', 'Inferred unit') }}</span>
    </p>
    <p v-if="hasSeparateWallet" class="text-xs tabular-nums text-[var(--signal-muted,#6b7280)]">
      {{ text('账号钱包', 'Account wallet') }} {{ walletValue }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { UpstreamMonitorAccount } from '@/api/admin/upstreamMonitor'
import { balanceScopeLabel, formatBalance } from './presentation'

const props = defineProps<{
  account: UpstreamMonitorAccount
  locale: string
  text: (zh: string, en: string) => string
}>()

const isWallet = computed(() => props.account.balance_scope === 'wallet')
const hasSeparateWallet = computed(() => !isWallet.value && (
  props.account.balance_scope === 'key_and_wallet' || props.account.wallet_balance != null || !!props.account.wallet_status
))
const primaryValue = computed(() => {
  const { balance, unit, unlimited, wallet_balance: wallet, wallet_status: walletStatus } = props.account
  if (isWallet.value && (walletStatus === 'unlimited' || (wallet == null && balance == null && unlimited))) {
    return props.text('不限额', 'Unlimited')
  }
  if (!isWallet.value && unlimited) return props.text('不限额', 'Unlimited')
  return formatBalance(isWallet.value ? wallet ?? balance : balance, unit, props.locale)
})
const walletValue = computed(() => {
  const { wallet_balance: wallet, wallet_status: status, unit } = props.account
  if (status === 'unlimited') return props.text('不限额', 'Unlimited')
  if (status === 'forbidden') return props.text('未授权', 'Unauthorized')
  return formatBalance(wallet, unit, props.locale)
})
</script>
