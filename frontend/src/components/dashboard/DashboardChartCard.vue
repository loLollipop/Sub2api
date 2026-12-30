<template>
  <section class="dashboard-chart-card">
    <header class="dashboard-chart-header">
      <div class="dashboard-chart-heading">
        <h2>{{ title }}</h2>
        <p v-if="value !== undefined || $slots.value" class="dashboard-chart-value"><slot name="value">{{ value }}</slot></p>
        <p v-if="$slots.subtitle" class="dashboard-chart-subtitle"><slot name="subtitle" /></p>
      </div>
      <div v-if="$slots.actions" class="dashboard-chart-actions"><slot name="actions" /></div>
    </header>
    <slot />
  </section>
</template>

<script setup lang="ts">
defineProps<{ title: string; value?: string | number }>()
</script>

<style scoped>
.dashboard-chart-card { min-width: 0; overflow: hidden; border: 1px solid var(--ui-border); border-radius: var(--radius-card, 16px); box-shadow: var(--dashboard-shadow); background: var(--ui-bg); }
.dashboard-chart-header { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 10px; padding: 16px 20px; border-bottom: 1px solid var(--ui-border); }
.dashboard-chart-heading { min-width: 0; }
.dashboard-chart-card .dashboard-chart-header .dashboard-chart-heading > h2 { color: var(--ui-text-muted); font-size: 11px; line-height: 17px; font-weight: 500; letter-spacing: .04em; text-transform: uppercase; }
.dashboard-chart-value { margin-top: 6px; color: var(--ui-text-highlighted); font-size: 30px; line-height: 1; font-weight: 600; font-variant-numeric: tabular-nums; letter-spacing: -.5px; }
.dashboard-chart-subtitle { margin-top: 6px; font-size: 12px; line-height: 16px; color: var(--ui-text-muted); font-variant-numeric: tabular-nums; }
.dashboard-chart-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
@media (max-width: 639px) {
  .dashboard-chart-card { border-radius: 12px; }
  .dashboard-chart-header { padding: 14px; }
  .dashboard-chart-value { font-size: 24px; }
}
</style>
