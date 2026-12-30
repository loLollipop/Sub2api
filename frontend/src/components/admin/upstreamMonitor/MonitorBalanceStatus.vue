<template>
  <div class="flex flex-wrap items-center gap-1.5">
    <span class="badge" :class="statusTone">{{ balanceStatusLabel(account.balance_status, text) }}</span>
    <span v-if="warning" class="badge" :class="warning === 'depleted' ? 'danger' : 'warn'">
      {{ warning === 'depleted' ? text('余额归零', 'Depleted') : text('低余额', 'Low balance') }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { UpstreamMonitorAccount } from '@/api/admin/upstreamMonitor'
import { balanceStatusLabel, balanceWarning } from './presentation'

const props = defineProps<{
  account: UpstreamMonitorAccount
  text: (zh: string, en: string) => string
}>()

const warning = computed(() => balanceWarning(props.account))
const statusTone = computed(() => {
  switch (props.account.balance_status) {
    case 'ok':
      return 'good'
    case 'failed':
      return 'danger'
    case 'stale':
    case 'pending':
      return 'warn'
    default:
      return 'neutral'
  }
})
</script>

<style scoped>
.badge {
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.5;
  padding: 2px 7px;
}
.good { @apply bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300; }
.danger { @apply bg-rose-50 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300; }
.warn { @apply bg-amber-50 text-amber-900 dark:bg-amber-950/60 dark:text-amber-300; }
.neutral { @apply bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300; }
</style>
