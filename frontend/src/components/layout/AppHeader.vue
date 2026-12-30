<template>
  <div class="top-header-spacer">
    <header class="top-header" :class="{ 'is-compact': compact, 'is-scrolled': scrolled && !browse }">
      <div class="top-header-primary">
        <div class="top-brand-area">
          <button v-if="!hideSidebarToggle && (!browse || !isDesktop)" id="mobile-navigation-trigger" type="button" class="top-sidebar-toggle btn-ghost btn-icon" :aria-label="isDesktop ? (appStore.sidebarCollapsed ? t('nav.expand') : t('nav.collapse')) : t('common.toggleMenu')" :aria-expanded="isDesktop ? !appStore.sidebarCollapsed : appStore.mobileOpen" aria-controls="mobile-console-navigation" @click="isDesktop ? appStore.toggleSidebar() : appStore.toggleMobileSidebar()">
            <PanelIcon :name="appStore.sidebarCollapsed && isDesktop ? 'panel-left-open' : 'panel-left-close'" />
          </button>
          <template v-if="desktopPanel">
            <div ref="panelTitle" class="panel-title"></div>
            <span v-if="routeTitle" class="panel-route-title">{{ routeTitle }}</span>
          </template>
          <router-link v-else to="/" class="top-brand" :title="appStore.siteName">
            <img :src="siteLogo || '/logo.svg'" alt="" class="top-brand-logo" />
            <span class="brand-gradient">{{ appStore.siteName }}</span>
          </router-link>
          <VersionBadge v-if="!desktopPanel && authStore.isAdmin && showHeaderVersion" :version="appStore.siteVersion" placement="header" />
        </div>
        <UserTopNav />
        <div class="top-account-area">
          <div v-if="desktopPanel" ref="panelActions" class="panel-actions"></div>
          <ConsoleNavigationSearch v-else-if="authStore.isAuthenticated" expanded />
          <SubscriptionProgressMini v-if="authStore.isAuthenticated" class="header-subscriptions" />
          <ThemeControls />
          <AnnouncementBell v-if="authStore.isAuthenticated" class="top-announcements" />
          <LocaleSwitcher compact class="top-locale" />
          <AccountMenu compact utilities />
          <router-link v-if="!authStore.isAuthenticated" :to="{ path: '/login', query: { redirect: route.fullPath } }" class="top-browse-link">{{ t('modelPlaza.nav.login') }}</router-link>
        </div>
      </div>
    </header>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAppStore, useAuthStore } from '@/stores'
import { useMediaQuery } from '@vueuse/core'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import VersionBadge from '@/components/common/VersionBadge.vue'
import ConsoleNavigationSearch from './ConsoleNavigationSearch.vue'
import ThemeControls from './ThemeControls.vue'
import { sanitizeUrl } from '@/utils/url'
import AccountMenu from './AccountMenu.vue'
import PanelIcon from './PanelIcon.vue'
import UserTopNav from './UserTopNav.vue'
import { panelTargetsKey } from './headerActionsTarget'

const props = defineProps<{ browse?: boolean; hideSidebarToggle?: boolean }>()
const route = useRoute()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const isDesktop = useMediaQuery('(min-width: 1024px)')
const showHeaderVersion = useMediaQuery('(min-width: 640px)')
const panel = inject(panelTargetsKey, null)
const desktopPanel = computed(() => !!panel && isDesktop.value && !props.browse && !props.hideSidebarToggle)
const routeTitle = computed(() => {
  const key = route.meta?.titleKey
  return typeof key === 'string' ? t(key) : route.meta?.title
})
const panelTitle = panel?.title ?? shallowRef<HTMLElement | null>(null)
const panelActions = panel?.actions ?? shallowRef<HTMLElement | null>(null)
const compact = ref(false)
const scrolled = ref(false)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
let scrollFrame = 0
function updateScrollState() {
  scrolled.value = window.scrollY > 8
  // Separate entry/exit thresholds prevent flicker near the transition.
  compact.value = Boolean(props.browse) && window.scrollY >= (compact.value ? 40 : 88)
}
function updateScroll() {
  if (scrollFrame) return
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0
    updateScrollState()
  })
}
watch(() => props.browse, updateScrollState)
onMounted(() => {
  updateScrollState()
  window.addEventListener('scroll', updateScroll, { passive: true })
})
onBeforeUnmount(() => {
  window.removeEventListener('scroll', updateScroll)
  cancelAnimationFrame(scrollFrame)
})
</script>
