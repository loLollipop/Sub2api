<template>
  <AppLayout>
    <div class="affiliate-records">
      <PageHeader :title="t('admin.affiliates.title')" :description="t('admin.affiliates.description')" />

      <ConsoleTabs
        id="admin-affiliates"
        :label="t('admin.affiliates.title')"
        :model-value="activeTab"
        :items="tabs"
        @update:model-value="selectTab"
      />

      <section
        :id="`admin-affiliates-panel-${activeTab}`"
        class="affiliates-panel"
        role="tabpanel"
        :aria-labelledby="`admin-affiliates-tab-${activeTab}`"
        tabindex="0"
      >
        <AdminAffiliateRecordsTable :key="activeTab" :type="activeTab" />
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import ConsoleTabs from '@/components/common/ConsoleTabs.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/layout/PageHeader.vue'
import AdminAffiliateRecordsTable from './AdminAffiliateRecordsTable.vue'

type AffiliateTab = 'invites' | 'rebates' | 'transfers'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const tabs = computed(() => [
  { key: 'invites', label: t('nav.affiliateInviteRecords') },
  { key: 'rebates', label: t('nav.affiliateRebateRecords') },
  { key: 'transfers', label: t('nav.affiliateTransferRecords') },
])
const activeTab = computed<AffiliateTab>(() => {
  const tab = route.query.tab
  return tab === 'rebates' || tab === 'transfers' ? tab : 'invites'
})

function selectTab(tab: string) {
  if (tab === activeTab.value || !tabs.value.some(item => item.key === tab)) return
  void router.push({
    path: route.path,
    query: { ...route.query, tab: tab === 'invites' ? undefined : tab },
    hash: route.hash,
  })
}
</script>

<style scoped>
.affiliate-records {
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}
.affiliate-records :deep(.console-tabs) {
  display: flex;
  width: max-content;
  max-width: 100%;
  overflow-x: auto;
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--ui-border);
  border-radius: 11px;
  background: var(--ui-bg-muted);
}
.affiliate-records :deep(.console-tabs button) {
  flex: none;
  color: var(--ui-text-toned);
  font-size: 13px;
  font-weight: 500;
  min-height: 32px;
  padding: 5px 14px;
  border-radius: 8px;
  border: none;
}
.affiliate-records :deep(.console-tabs button[aria-selected=true]) {
  background: var(--ui-bg);
  color: var(--ui-text-highlighted);
  box-shadow: 0 0 0 1px var(--ui-border), 0 1px 3px rgb(0 0 0 / 6%);
}
.affiliates-panel :deep(.table-page-layout) {
  height: auto;
  min-height: 26rem;
}

@media (min-width: 1024px) {
  .affiliates-panel :deep(.table-page-layout) {
    height: calc(100dvh - var(--shell-height) - 154px);
  }
}
</style>
