<template>
  <nav class="signal-actions" :aria-label="t('dashboard.quickActions')">
    <div class="signal-actions-list dashboard-links">
      <RouterLink class="signal-action dashboard-link" to="/keys">
        <Icon class="signal-action-icon" name="key" size="sm" />
        <span class="signal-action-label">{{ t('dashboard.createApiKey') }}</span>
      </RouterLink>
      <RouterLink class="signal-action dashboard-link" data-primary="true" to="/usage">
        <Icon class="signal-action-icon" name="chart" size="sm" />
        <span class="signal-action-label">{{ t('dashboard.viewUsage') }}</span>
      </RouterLink>
      <RouterLink v-if="showAffiliate" class="signal-action dashboard-link" to="/affiliate">
        <Icon class="signal-action-icon" name="users" size="sm" />
        <span class="signal-action-label">{{ t('dashboard.inviteRecords') }}</span>
      </RouterLink>
      <RouterLink class="signal-action dashboard-link" to="/redeem">
        <Icon class="signal-action-icon" name="gift" size="sm" />
        <span class="signal-action-label">{{ t('dashboard.redeemCode') }}</span>
      </RouterLink>
      <RouterLink v-if="canUseBatchImage" class="signal-action dashboard-link" to="/batch-image">
        <Icon class="signal-action-icon" name="sparkles" size="sm" />
        <span class="signal-action-label">{{ t('dashboard.batchImageAgent') }}</span>
      </RouterLink>
    </div>
  </nav>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
const { t } = useI18n()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const authStore = useAuthStore()
const appStore = useAppStore()
const showAffiliate = computed(() => !authStore.isSimpleMode && !appStore.backendModeEnabled && isFeatureFlagEnabled(FeatureFlags.affiliate))

onMounted(() => {
  void refreshBatchImageAccess()
})
</script>

<style scoped>
.signal-actions { min-width: 0; }
.signal-action-label { min-width: 0; overflow-wrap: anywhere; }
@container dashboard (max-width: 799px) {
  .signal-actions .signal-actions-list { grid-auto-flow: row; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .signal-actions-list > :last-child:nth-child(odd) { grid-column: 1 / -1; }
}
</style>
