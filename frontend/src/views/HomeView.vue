<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContentUrl"
      class="h-screen w-full border-0"
      sandbox="allow-scripts allow-forms allow-popups"
      referrerpolicy="no-referrer"
      allowfullscreen
    ></iframe>
    <div v-else v-html="safeHomeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="compact-home-theme flex min-h-svh flex-col"
  >
    <GGBondBackdrop variant="home" />
    <header class="compact-home-header px-3 py-3 sm:px-6 sm:py-4">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-2 sm:min-w-36 sm:gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-full object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="ml-auto flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <router-link
            v-if="showChannelStatus"
            to="/monitor"
            class="hidden min-h-10 items-center px-2 sm:inline-flex text-sm text-gray-600 hover:text-primary-600 dark:text-gray-300"
          >{{ t('nav.channelStatus') }}</router-link>
          <router-link v-if="leaderboardEnabled" to="/leaderboard" class="hidden px-2 sm:inline-flex text-sm text-gray-600 hover:text-primary-600 dark:text-gray-300">{{ t('leaderboard.title') }}</router-link>
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="hidden h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 sm:flex dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="btn btn-primary min-h-11 shrink-0 sm:min-h-10"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
      <div
        v-if="showChannelStatus || leaderboardEnabled || docUrl || modelPlazaEnabled"
        class="mt-2 flex flex-wrap items-center justify-center gap-x-3 sm:hidden"
        data-testid="compact-home-mobile-links"
      >
        <router-link v-if="showChannelStatus" to="/monitor" class="compact-mobile-link">{{ t('nav.channelStatus') }}</router-link>
        <router-link v-if="leaderboardEnabled" to="/leaderboard" class="compact-mobile-link">{{ t('leaderboard.title') }}</router-link>
        <router-link v-if="modelPlazaEnabled" to="/model-plaza" class="compact-mobile-link">{{ t('modelPlaza.title') }}</router-link>
        <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="compact-mobile-link">{{ t('home.viewDocs') }}</a>
      </div>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="compact-home-card min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-full object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-semibold tracking-tight md:text-4xl">{{ siteName }}</h1>
        <p v-if="siteSubtitle.trim()" class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="btn btn-primary mt-8 min-h-10"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="compact-home-footer min-w-0 px-4 py-5 text-center text-sm [overflow-wrap:anywhere] sm:px-6">
      <p class="mx-auto max-w-3xl text-xs leading-6">{{ t('home.footer.riskStrip') }}</p>
      <p class="mt-3">&copy; {{ currentYear }} {{ siteName }}</p>
      <div class="mt-3">
        <LegalFooterLinks />
      </div>
    </footer>
  </div>

  <!-- Default landing: settings/auth stay owned by this view. -->
  <HomeLanding
    v-else
    :site-name="siteName"
    :site-logo="siteLogo"
    :site-subtitle="siteSubtitle"
    :doc-url="docUrl"
    :api-base-url="apiBaseUrl"
    :is-dark="isDark"
    :is-authenticated="isAuthenticated"
    :dashboard-path="dashboardPath"
    :show-channel-status="showChannelStatus"
    @toggle-theme="toggleTheme"
  />
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import HomeLanding from '@/components/home/HomeLanding.vue'
import LegalFooterLinks from '@/components/legal/LegalFooterLinks.vue'
import GGBondBackdrop from '@/components/common/GGBondBackdrop.vue'
import { sanitizeUrl } from '@/utils/url'
import { sanitizeHtml } from '@/utils/sanitize'
import { FeatureFlags, isChannelMonitorRouteEnabled, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const leaderboardEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.leaderboard))
const showChannelStatus = computed(() =>
  isChannelMonitorRouteEnabled() && (!appStore.backendModeEnabled || authStore.isAdmin)
)

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle ?? '')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const apiBaseUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.api_base_url || appStore.apiBaseUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const safeHomeContent = computed(() => sanitizeHtml(homeContent.value))
const homeContentUrl = computed(() => sanitizeUrl(homeContent.value))
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => homeContentUrl.value !== '')

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))
useMutationObserver(document.documentElement, () => {
  isDark.value = document.documentElement.classList.contains('dark')
}, { attributes: true, attributeFilter: ['class'] })

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    ((!savedTheme || savedTheme === 'system') && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.compact-mobile-link {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  padding-inline: 4px;
  border-radius: 6px;
  font-size: 0.875rem;
}

.compact-mobile-link:focus-visible {
  outline: 2px solid var(--theme-accent);
  outline-offset: 2px;
}


.compact-home-theme {
  position: relative;
  isolation: isolate;
  background: var(--app-page-bg);
  color: var(--ui-text-highlighted);
}
.compact-home-header, .compact-home-footer { background: var(--ui-bg); }
.compact-home-header { border-bottom: 1px solid var(--ui-border); }
.compact-home-footer {
  border-top: 1px solid var(--ui-border);
  color: var(--ui-text-muted);
}
.compact-home-card {
  width: 100%;
  padding: clamp(24px, 5vw, 54px) 16px;
  border: 1px solid var(--ui-border);
  border-radius: var(--radius-card);
  background: color-mix(in srgb, var(--ui-bg) 90%, transparent);
}
</style>
