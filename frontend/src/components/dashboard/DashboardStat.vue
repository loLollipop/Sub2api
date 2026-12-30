<template>
  <article class="overview-stat" :class="`overview-stat--${tone}`">
    <div class="overview-stat-heading"><span class="overview-stat-icon"><Icon :name="icon" size="md" /></span><p><slot name="label">{{ label }}</slot></p></div>
    <p class="overview-stat-value">
      <span class="overview-stat-number"><slot /></span>
      <span v-if="$slots.badge" class="overview-stat-badge"><slot name="badge" /></span>
    </p>
    <div v-if="$slots.detail" class="overview-stat-detail"><slot name="detail" /></div>
  </article>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
withDefaults(defineProps<{
  label: string
  icon: InstanceType<typeof Icon>['$props']['name']
  tone?: 'neutral' | 'orange' | 'blue' | 'green' | 'violet' | 'purple' | 'red'
}>(), { tone: 'orange' })
</script>

<style scoped>
.overview-stat {
  --metric-color: var(--ui-warning);
  min-width: 0;
  container-type: inline-size;
  padding: clamp(12px, 1.45vw, 22px);
  background: var(--metric-surface, var(--ui-bg));
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.overview-stat--neutral { --metric-color: var(--ui-text-toned); }
.overview-stat--blue { --metric-color: var(--ui-info); }
.overview-stat--green { --metric-color: var(--ui-success); }
.overview-stat--violet { --metric-color: #6553bf; }
.overview-stat--purple { --metric-color: #9147af; }
.overview-stat--red { --metric-color: var(--ui-error); }
.dark .overview-stat--violet { --metric-color: #b6a5ff; }
.dark .overview-stat--purple { --metric-color: #cf9aee; }
.overview-stat-heading {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ui-text);
  font-weight: 500;
  font-size: 13px;
  line-height: 18px;
}
.overview-stat-icon {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 28px;
  height: 28px;
  border: 1px solid color-mix(in oklab, var(--metric-color) 15%, transparent);
  border-radius: 9px;
  background: color-mix(in oklab, var(--metric-color) 9%, transparent);
  color: var(--metric-color);
}
.overview-stat-icon :deep(svg) { width: 16px; height: 16px; }
.overview-stat-value {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  margin-top: 8px;
  color: var(--metric-value, var(--ui-text-highlighted));
  font-size: clamp(20px, 2vw, 28px);
  line-height: 1.25;
  font-weight: 600;
  letter-spacing: -.025em;
}
.overview-stat-number { min-width: 0; }
.overview-stat-value :deep(small) { font-size: 13px; font-weight: 400; letter-spacing: 0; color: var(--ui-text-muted); }
.overview-stat-badge { display: inline-flex; flex-wrap: wrap; gap: 6px; min-width: 0; }
.overview-stat-badge :deep(> span) {
  max-width: 100%;
  padding: 1px 5px;
  border: 1px solid color-mix(in srgb, currentColor 24%, transparent);
  border-radius: 5px;
  background: color-mix(in srgb, currentColor 8%, transparent);
  color: var(--ui-text-muted);
  font-size: 11px;
  line-height: 16px;
  font-weight: 500;
  letter-spacing: 0;
}
.overview-stat-badge :deep(.stat-badge-success) { color: var(--ui-success); }
.overview-stat-badge :deep(.stat-badge-warning) { color: var(--ui-warning); }
.overview-stat-badge :deep(.stat-badge-error) { color: var(--ui-error); }
@media (hover: hover) and (pointer: fine) {
  .overview-stat:hover { background: color-mix(in oklab, var(--ui-bg-muted) 65%, var(--metric-surface, var(--ui-bg))); }
}
@media (prefers-reduced-motion: no-preference) {
  .overview-stat { transition: background-color 150ms; }
}
.overview-stat-detail {
  display: flex;
  flex-wrap: wrap;
  gap: 3px 10px;
  margin-top: 8px;
  font-size: 12px;
  line-height: 19px;
  color: var(--ui-text-muted);
}
.overview-stat-detail :deep(strong) { color: var(--ui-text-highlighted); font-weight: 500; }
@media (max-width: 639px) {
  .overview-stat { padding: 14px 12px; }
  .overview-stat-heading { gap: 6px; font-size: 12px; }
  .overview-stat-icon { width: 26px; height: 26px; }
  .overview-stat-value { font-size: clamp(19px, 5.5vw, 24px); }
  .overview-stat-detail { font-size: 11px; line-height: 17px; }
}
</style>
