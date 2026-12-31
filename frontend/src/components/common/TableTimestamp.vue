<template>
  <span class="table-timestamp" :title="formatted">
    <span>{{ parts.date }}</span>
    <span v-if="parts.time" class="table-timestamp-time">{{ parts.time }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { splitFormattedDateTime } from '@/utils/format'

const props = defineProps<{ formatted: string }>()
const parts = computed(() => splitFormattedDateTime(props.formatted))
</script>

<style scoped>
.table-timestamp {
  display: inline-flex;
  gap: 0.25rem;
  white-space: nowrap;
  font-size: 12px;
  line-height: 1rem;
  font-variant-numeric: tabular-nums;
  vertical-align: middle;
}

@media (min-width: 768px) {
  .table-timestamp { flex-direction: column; gap: 1px; }
  .table-timestamp-time { font-size: 11px; opacity: 0.86; }
}
</style>
