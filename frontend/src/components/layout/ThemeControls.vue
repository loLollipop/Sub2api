<template>
  <div ref="root" class="top-theme-controls" role="group" :aria-label="labels.theme"
    @keydown.esc="closeMenu" @focusout="onFocusOut">
    <button ref="trigger" type="button" class="appearance-toggle" :title="labels.theme"
      :aria-label="labels.theme" :aria-expanded="open" :aria-controls="menuId" @click="open = !open">
      <PanelIcon :name="isDark ? 'moon' : 'sun'" />
    </button>
    <div v-show="open" :id="menuId" class="appearance-options">
      <button v-for="choice in choices" :key="choice.mode" type="button" :aria-label="labels[choice.mode]"
        :aria-pressed="selected === choice.mode" @click="selectTheme(choice.mode)">
        <PanelIcon :name="choice.icon" />
        <span>{{ labels[choice.mode] }}</span>
        <span v-if="selected === choice.mode" aria-hidden="true">✓</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import PanelIcon from './PanelIcon.vue'

type Theme = 'light' | 'dark' | 'system'
const choices = [
  { mode: 'light', icon: 'sun' },
  { mode: 'dark', icon: 'moon' },
  { mode: 'system', icon: 'monitor' }
] as const
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const menuId = useId()
const open = ref(false)
const isDark = ref(document.documentElement.classList.contains('dark'))
onClickOutside(root, () => { open.value = false })
function onFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !root.value?.contains(event.relatedTarget)) open.value = false
}
function closeMenu() {
  if (!open.value) return
  open.value = false
  trigger.value?.focus()
}

const { locale } = useI18n()
const saved = localStorage.getItem('theme')
const selected = ref<Theme>(saved === 'light' || saved === 'dark' ? saved : 'system')
const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
const labels = computed(() => locale.value.startsWith('zh')
  ? { theme: '外观', light: '浅色', dark: '深色', system: '跟随系统' }
  : { theme: 'Appearance', light: 'Light', dark: 'Dark', system: 'System' })
function applyTheme() {
  isDark.value = selected.value === 'dark' || (selected.value === 'system' && systemTheme.matches)
  document.documentElement.classList.toggle('dark', isDark.value)
}
function selectTheme(theme: Theme) {
  selected.value = theme
  localStorage.setItem('theme', theme)
  applyTheme()
  closeMenu()
}
function syncPreference(event: StorageEvent) {
  if (event.key !== 'theme' && event.key !== null) return
  const theme = localStorage.getItem('theme')
  selected.value = theme === 'light' || theme === 'dark' ? theme : 'system'
  applyTheme()
}
onMounted(() => {
  applyTheme()
  systemTheme.addEventListener('change', applyTheme)
  window.addEventListener('storage', syncPreference)
})
onBeforeUnmount(() => {
  systemTheme.removeEventListener('change', applyTheme)
  window.removeEventListener('storage', syncPreference)
})
</script>

<style scoped>
.top-theme-controls {
  position: relative;
}
.top-layout .top-theme-controls {
  border: 0;
  padding: 0;
}
.top-theme-controls .appearance-toggle {
  width: 34px;
  height: 34px;
  border-radius: 10px;
}
.top-layout .top-account-area .top-theme-controls .appearance-toggle > svg {
  width: 19px;
  height: 19px;
}
.appearance-options {
  position: absolute;
  inset: calc(100% + 7px) 0 auto auto;
  z-index: 5;
  min-width: 146px;
  padding: 5px;
  border: 1px solid var(--signal-line);
  border-radius: 12px;
  background: var(--signal-surface);
  box-shadow: 0 5px 18px #0001;
}
.top-theme-controls .appearance-options button {
  width: 100%;
  height: 34px;
  padding: 0 9px;
  display: grid;
  align-items: center;
  grid-template-columns: 16px 1fr 14px;
  justify-items: start;
  gap: 9px;
  border-radius: 8px;
  font-size: 13px;
  white-space: nowrap;
}
.top-theme-controls .appearance-options button[aria-pressed=true] {
  background: var(--signal-accent-soft);
  color: var(--signal-accent);
  box-shadow: none;
}
@media (max-width: 640px) {
  .top-theme-controls .appearance-toggle { width: 28px; }
}
</style>
