<template>
  <div ref="root" class="min-w-20 text-[11px] leading-4 tabular-nums" :aria-busy="state?.loading || false" data-testid="custom-usage-cell">
    <span v-if="!eligible" class="text-xs text-gray-500 dark:text-gray-400">—</span>
    <template v-else>
      <div class="flex items-start gap-1">
        <div class="min-w-0">
          <CustomUsageResult v-if="state?.result && (state.result.configured || showStandardBalance)" :result="state.result" />
          <span v-else-if="state?.loading" class="text-gray-500 dark:text-gray-400">{{ t('admin.accounts.customUsage.loading') }}</span>
          <button v-else-if="state?.result" type="button" class="text-xs text-gray-500 hover:text-primary-600 dark:text-gray-400" data-testid="custom-usage-configure" @click="emit('configure')">{{ t('admin.accounts.customUsage.configure') }}</button>
          <span v-else class="text-gray-500 dark:text-gray-400">—</span>
          <div v-if="state?.result?.configured && !state.result.enabled" class="text-gray-500 dark:text-gray-400">{{ t('admin.accounts.customUsage.disabled') }}</div>
        </div>
        <button v-if="!state?.result || (state.result.enabled && state.result.configured)" type="button" class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-primary-600 disabled:cursor-wait dark:hover:bg-dark-700" :disabled="state?.loading" :aria-label="t('admin.accounts.customUsage.refresh')" :title="t('admin.accounts.customUsage.refresh')" data-testid="custom-usage-refresh" @click="emit('refresh')">
          <Icon name="refresh" size="xs" :class="{ 'animate-spin motion-reduce:animate-none': state?.loading }" />
        </button>
      </div>
      <div v-if="canRead" class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5">
        <button
          type="button"
          class="text-xs font-medium text-primary-600 hover:underline disabled:cursor-wait disabled:opacity-60 dark:text-primary-400"
          :disabled="state?.loading"
          data-testid="upstream-balance-read"
          @click="emit('refresh')"
        >{{ readLabel }}</button>
        <button
          v-if="state?.loading || showStandardBalance"
          type="button"
          class="text-xs text-gray-500 hover:text-primary-600 dark:text-gray-400"
          data-testid="custom-usage-configure"
          @click="emit('configure')"
        >{{ t('admin.accounts.customUsage.configure') }}</button>
      </div>
      <div v-if="state?.error" class="mt-1 text-xs text-amber-600 dark:text-amber-400" role="status">{{ t('admin.accounts.customUsage.loadFailed') }}</div>
    </template>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AccountListItem } from '@/types'
import { canReadUpstreamBalance, type CustomUsageRowState } from '@/composables/useCustomUsage'
import { supportsCustomUsage } from '@/utils/customUsage'
import CustomUsageResult from './CustomUsageResult.vue'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ account: AccountListItem; state?: CustomUsageRowState }>()
const emit = defineEmits<{ refresh: []; configure: []; visibility: [visible: boolean] }>()
const { t, locale } = useI18n()
const eligible = computed(() => supportsCustomUsage(props.account))
const showStandardBalance = computed(() => Boolean(
  props.state?.result?.source || props.state?.result?.balance_scope || props.state?.result?.updated_at
))
const canRead = computed(() => canReadUpstreamBalance(props.account, props.state?.result))
const readLabel = computed(() => {
  if (locale.value.startsWith('zh')) return '读取上游余额'
  return 'Read upstream balance'
})
const root = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined
let intersecting = false
onMounted(() => {
  if (typeof IntersectionObserver === 'undefined') { intersecting = true; emit('visibility', eligible.value); return }
  observer = new IntersectionObserver(entries => {
    intersecting = entries.some(entry => entry.isIntersecting)
    emit('visibility', intersecting && eligible.value)
  }, { threshold: 0 })
  if (root.value) observer.observe(root.value)
})
watch(eligible, value => emit('visibility', intersecting && value))
onUnmounted(() => { observer?.disconnect(); emit('visibility', false) })
</script>
