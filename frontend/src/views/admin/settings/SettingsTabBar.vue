<script lang="ts">
export type SettingsTab =
  | "general"
  | "agreement"
  | "features"
  | "security"
  | "users"
  | "gateway"
  | "purchase"
  | "email"
  | "backup";
</script>

<script setup lang="ts">
import { useI18n } from "vue-i18n";
const { t } = useI18n();
const activeTab = defineModel<SettingsTab>({ required: true });
const settingsTabs: SettingsTab[] = [
  "general", "agreement", "features", "security", "users",
  "gateway", "purchase", "email", "backup",
];

const settingsTabKeyboardActions = {
  ArrowLeft: -1,
  ArrowUp: -1,
  ArrowRight: 1,
  ArrowDown: 1,
  Home: "first",
  End: "last",
} as const;

function selectSettingsTab(tab: SettingsTab): void {
  activeTab.value = tab;
}

function focusSettingsTab(tab: SettingsTab): void {
  window.requestAnimationFrame(() => {
    document.getElementById(`settings-tab-${tab}`)?.focus();
  });
}

function handleSettingsTabKeydown(event: KeyboardEvent, tab: SettingsTab): void {
  const action =
    settingsTabKeyboardActions[
      event.key as keyof typeof settingsTabKeyboardActions
    ];
  if (action === undefined) {
    return;
  }

  event.preventDefault();
  const currentIndex = settingsTabs.indexOf(tab);
  let nextIndex = currentIndex < 0 ? 0 : currentIndex;

  if (action === "first") {
    nextIndex = 0;
  } else if (action === "last") {
    nextIndex = settingsTabs.length - 1;
  } else {
    nextIndex =
      (nextIndex + action + settingsTabs.length) % settingsTabs.length;
  }

  const nextTab = settingsTabs[nextIndex];
  if (!nextTab) {
    return;
  }

  selectSettingsTab(nextTab);
  focusSettingsTab(nextTab);
}
</script>

<template>
  <nav
    class="settings-tabs-scroll"
    role="tablist"
    :aria-label="t('admin.settings.title')"
  >
    <button
      v-for="tab in settingsTabs"
      :id="`settings-tab-${tab}`"
      :key="tab"
      type="button"
      role="tab"
      :aria-selected="activeTab === tab"
      :tabindex="activeTab === tab ? 0 : -1"
      class="settings-tab"
      @click="selectSettingsTab(tab)"
      @keydown="handleSettingsTabKeydown($event, tab)"
    >
      {{ t(`admin.settings.tabs.${tab}`) }}
    </button>
  </nav>
</template>

<style scoped>
.settings-tabs-scroll {
  display: flex;
  min-width: 0;
  max-width: 100%;
  gap: var(--space-1);
  overflow-x: auto;
  overscroll-behavior-x: contain;
  scrollbar-width: thin;
  scrollbar-color: var(--scrollbar-thumb) transparent;
}

.settings-tabs-scroll .settings-tab {
  position: relative;
  flex: none;
  min-height: 36px;
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-control) var(--radius-control) 0 0;
  color: var(--ui-text-toned);
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  scroll-margin-inline: var(--space-2);
}

.settings-tabs-scroll .settings-tab:hover {
  background: var(--ui-bg-elevated);
  color: var(--ui-text-highlighted);
}

.settings-tabs-scroll .settings-tab[aria-selected="true"] {
  color: var(--ui-primary);
  box-shadow: inset 0 -2px var(--ui-primary);
}

.settings-tab:focus-visible {
  outline: 2px solid var(--ui-primary);
  outline-offset: -3px;
}
</style>
