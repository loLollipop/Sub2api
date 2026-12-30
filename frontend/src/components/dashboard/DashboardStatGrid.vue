<template><div class="overview-stat-grid"><slot /></div></template>

<style scoped>
.overview-stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--ui-border);
  border-radius: var(--radius-control, 12px);
  background: var(--ui-border);
  box-shadow: var(--dashboard-shadow);
}
/* Simple mode omits the balance, leaving seven readings. */
.overview-stat-grid :deep(> :nth-child(7):last-child) { grid-column: span 2; }
@container dashboard (max-width: 839px) {
  .overview-stat-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: clamp(10px, 2cqi, 16px);
    border: 0;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    overflow: visible;
  }
  .overview-stat-grid :deep(> *) {
    border: 1px solid var(--ui-border);
    border-radius: var(--radius-control, 12px);
    box-shadow: var(--dashboard-shadow);
  }
}
</style>
