import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useAdminSettingsStore, useAppStore, useAuthStore } from '@/stores'
import AppSidebar from '../AppSidebar.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'

vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({ canUseBatchImage: false, refreshBatchImageAccess: vi.fn() })
}))

let wrapper: VueWrapper | undefined
let dialog: VueWrapper | undefined
async function renderSidebar(role: 'user' | 'admin' = 'user', desktop = true, realVersion = false) {
  vi.spyOn(window, 'matchMedia').mockImplementation(query => ({
    matches: query === '(min-width: 1024px)' && desktop, media: query, onchange: null,
    addListener: vi.fn(), removeListener: vi.fn(), addEventListener: vi.fn(), removeEventListener: vi.fn(), dispatchEvent: vi.fn(),
  }))
  const pinia = createPinia()
  setActivePinia(pinia)
  const app = useAppStore()
  app.publicSettingsLoaded = true
  app.cachedPublicSettings = { risk_control_enabled: true, affiliate_enabled: true } as NonNullable<typeof app.cachedPublicSettings>
  if (realVersion) {
    app.fetchVersion = vi.fn().mockResolvedValue(undefined)
    app.currentVersion = '2.1.32'
    app.versionLoaded = true
    app.upstreamUpdates = [{ repository: 'Wei-Shaw/sub2api', branch: 'main', has_update: false,
      baseline_commit: 'a'.repeat(40), latest_commit: 'a'.repeat(40), release_tag: 'v0.2.17',
      release_url: 'https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.17' }]
  }
  const auth = useAuthStore()
  auth.user = { id: 1, role } as NonNullable<typeof auth.user>
  useAdminSettingsStore().fetch = vi.fn().mockResolvedValue(undefined)
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }] })
  await router.push(role === 'admin' ? '/admin/dashboard' : '/keys')
  await router.isReady()
  wrapper = mount({ components: { AppSidebar }, template: '<div><button id="mobile-navigation-trigger">Menu</button><AppSidebar /></div>' }, {
    attachTo: document.body,
    global: { plugins: [pinia, router, createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false, messages: { en: {} } })], stubs: { VersionBadge: !realVersion, transition: true } },
  })
  return { app, router }
}

afterEach(() => {
  dialog?.unmount()
  dialog = undefined
  wrapper?.unmount()
  wrapper = undefined
  localStorage.clear()
  document.documentElement.classList.remove('dark')
  vi.restoreAllMocks()
})

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AppSidebar.vue')
const componentSource = readFileSync(componentPath, 'utf8')
const stylePath = resolve(dirname(fileURLToPath(import.meta.url)), '../../../style.css')
const styleSource = readFileSync(stylePath, 'utf8')
const navigationSource = readFileSync(resolve(dirname(componentPath), '../../composables/useConsoleNavigation.ts'), 'utf8')

describe('AppSidebar custom SVG styles', () => {
  it('does not override uploaded SVG fill or stroke colors', () => {
    expect(componentSource).toContain('.sidebar-svg-icon {')
    expect(componentSource).toContain('color: currentColor;')
    expect(componentSource).toContain('display: block;')
    expect(componentSource).not.toContain('stroke: currentColor;')
    expect(componentSource).not.toContain('fill: none;')
  })
})

describe('AppSidebar scroll position persistence', () => {
  it('binds a template ref to the sidebar nav element', () => {
    expect(componentSource).toContain('ref="sidebarNavRef"')
    expect(componentSource).toContain('sidebar-nav')
  })

  it('declares sidebarNavRef in script setup', () => {
    expect(componentSource).toContain("const sidebarNavRef = ref<HTMLElement | null>(null)")
  })

  it('saves scroll position on beforeUnmount', () => {
    expect(componentSource).toContain('onBeforeUnmount')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('sidebarNavRef.value.scrollTop')
  })

  it('restores scroll position on mount', () => {
    expect(componentSource).toContain('onMounted')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('nextTick')
  })
})

describe('AppSidebar direct navigation and responsive collapse', () => {
  it('moves keyboard focus through the real teleported version panel inside the mobile drawer', async () => {
    vi.spyOn(HTMLElement.prototype, 'getClientRects').mockReturnValue([{ width: 1, height: 1 }] as unknown as DOMRectList)
    const { app } = await renderSidebar('admin', false, true)
    app.setMobileOpen(true)
    await flushPromises()
    const trigger = wrapper!.get<HTMLButtonElement>('.version-trigger')
    trigger.element.focus()
    await flushPromises()
    const panel = document.getElementById(trigger.attributes('aria-controls'))!
    expect(wrapper!.element.contains(panel)).toBe(false)
    const first = panel.querySelector<HTMLButtonElement>('button')!
    const last = panel.querySelector<HTMLAnchorElement>('a')!
    const press = (key: string, shiftKey = false) => document.activeElement?.dispatchEvent(
      new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true }))
    press('Tab')
    expect(document.activeElement).toBe(first)
    press('Tab', true)
    expect(document.activeElement).toBe(trigger.element)
    last.focus()
    press('Tab')
    expect(document.activeElement).toBe(wrapper!.get('.sidebar-nav a').element)
    expect(app.mobileOpen).toBe(true)
    trigger.element.focus()
    await flushPromises()
    press('Escape')
    await flushPromises()
    expect(document.getElementById(panel.id)).toBeNull()
    expect(document.activeElement).toBe(trigger.element)
    expect(app.mobileOpen).toBe(true)
    press('Escape')
    await flushPromises()
    expect(app.mobileOpen).toBe(false)
  })

  it('keeps channel tools reachable and folds commerce links beneath one parent icon', async () => {
    const { app } = await renderSidebar('admin')
    const branch = wrapper!.get('button[data-branch="/admin/redemption-center"]')
    const drawer = wrapper!.get(`#${branch.attributes('aria-controls')}`)
    expect(branch.attributes('aria-expanded')).toBe('false')
    expect(branch.findAll('svg')).toHaveLength(1)
    expect(drawer.attributes('inert')).toBeDefined()
    await branch.trigger('click')
    expect(branch.attributes('aria-expanded')).toBe('true')
    expect(drawer.attributes('inert')).toBeUndefined()
    expect(wrapper!.get('a[href="/admin/redeem"]').classes()).toContain('sidebar-sublink')
    await branch.trigger('click')
    expect(drawer.attributes('inert')).toBeDefined()
    expect(wrapper!.find('.sidebar-nav a[href="/admin/channels"]').exists()).toBe(false)
    expect(wrapper!.get('#sidebar-group-manage').attributes('href')).toBe('/admin/groups')
    expect(wrapper!.get('#sidebar-channel-manage').attributes('href')).toBe('/admin/accounts')
    app.sidebarCollapsed = true
    await flushPromises()
    expect(app.sidebarCollapsed).toBe(true)
    const child = wrapper!.get('#sidebar-group-manage')
    expect(child.attributes('aria-label')).toBe('nav.groups')
    expect(child.classes()).toContain('sidebar-link-collapsed')
    await branch.trigger('click')
    expect(app.sidebarCollapsed).toBe(false)
    expect(branch.attributes('aria-expanded')).toBe('true')
  })

  it('opens the active security branch, retains its state and has only two personal tools', async () => {
    const { app, router } = await renderSidebar('admin')
    const branch = wrapper!.get('button[data-branch="/admin/security-audit"]')
    expect(branch.attributes('aria-expanded')).toBe('false')
    await router.push('/admin/prompt-audit')
    await flushPromises()
    expect(branch.attributes('aria-expanded')).toBe('true')
    expect(wrapper!.get('a[href="/admin/prompt-audit"]').classes()).toContain('sidebar-link-active')
    await router.push('/admin/dashboard')
    expect(branch.attributes('aria-expanded')).toBe('true')
    const personal = wrapper!.findAll('.sidebar-section a').filter(item => ['/admin/keys', '/admin/profile'].includes(item.attributes('href')))
    expect(personal.map(item => item.attributes('href'))).toEqual(['/admin/keys', '/admin/profile'])
    const accountTrigger = wrapper!.get('[data-branch="/admin/personal"]')
    expect(accountTrigger.text()).toBe('nav.myAccount')
    expect(personal[0].element.closest('[inert]')).not.toBeNull()
    await accountTrigger.trigger('click')
    expect(personal[0].element.closest('[inert]')).toBeNull()
    expect(wrapper!.get('a[href="/admin/affiliates"]').exists()).toBe(true)
    expect(wrapper!.find('a[href="/admin/affiliates/invites"]').exists()).toBe(false)
    expect(wrapper!.findAll('.sidebar-section-title').map(title => title.text())).toEqual([
      'nav.managementSection', 'nav.modulesSection'
    ])
    const sections = wrapper!.findAll('.sidebar-section')
    expect(sections).toHaveLength(2)
    expect(sections[0].findAll('a').map(link => link.attributes('href'))).toEqual([
      '/admin/dashboard', '/admin/users', '/admin/groups', '/admin/accounts', '/admin/upstream-monitor', '/admin/usage', '/admin/settings'
    ])
    expect(sections[1].find('[data-branch="/admin/security-audit"]').exists()).toBe(true)
    expect(wrapper!.get('#' + accountTrigger.attributes('aria-controls')).findAll('a').map(link => link.attributes('href'))).toEqual(['/admin/keys', '/admin/profile'])
    app.sidebarCollapsed = true
    await flushPromises()
    expect(branch.attributes('aria-expanded')).toBe('false')
    app.sidebarCollapsed = false
    await flushPromises()
    expect(branch.attributes('aria-expanded')).toBe('true')
  })

  it('reflects the user desktop collapse state and saves its scroll position', async () => {
    const { app } = await renderSidebar()
    expect(wrapper!.get('.sidebar').attributes('inert')).toBeUndefined()
    app.sidebarCollapsed = true
    await flushPromises()
    expect(app.sidebarCollapsed).toBe(true)
    expect(wrapper!.get('.sidebar').classes()).toContain('w-[72px]')
    expect(wrapper!.get('a[data-tour="sidebar-my-keys"]').attributes('aria-label')).toBe('nav.apiKeys')
    const nav = wrapper!.get('.sidebar-nav').element
    nav.scrollTop = 160
    wrapper!.unmount()
    wrapper = undefined
    expect(app.sidebarScrollTop).toBe(160)
  })

  it('disables the closed mobile drawer, contains focus, and closes with Escape', async () => {
    const { app } = await renderSidebar('user', false)
    app.sidebarCollapsed = true
    await flushPromises()
    expect(wrapper!.get('.sidebar').attributes('inert')).toBeDefined()
    expect(wrapper!.get('.sidebar').attributes('aria-hidden')).toBe('true')
    expect(wrapper!.get('.sidebar').classes()).toContain('w-64')
    expect(wrapper!.find('.sidebar-footer').exists()).toBe(false)
    app.setMobileOpen(true)
    await flushPromises()
    expect(wrapper!.get('.sidebar').attributes('inert')).toBeUndefined()
    const first = wrapper!.get('.sidebar a')
    const last = wrapper!.get('.sidebar-nav a[href="/profile"]')
    expect(wrapper!.findAll('.sidebar a').at(-1)?.element).toBe(last.element)
    expect(document.activeElement).toBe(first.element)
    await first.trigger('keydown', { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(last.element)
    await last.trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(first.element)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(app.mobileOpen).toBe(false)
    expect(document.activeElement).toBe(wrapper!.get('#mobile-navigation-trigger').element)
  })

  it('returns to the public home from the mobile site icon, closes the drawer and retains browse destinations', async () => {
    const { app, router } = await renderSidebar('user', false)
    expect(wrapper!.find('.sidebar-nav a[href="/monitor"]').exists()).toBe(true)
    app.setMobileOpen(true)
    await flushPromises()
    expect(wrapper!.get('.sidebar-logo').attributes('href')).toBe('/')
    await wrapper!.get('.sidebar-logo').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/')
    expect(app.mobileOpen).toBe(false)
  })

  it('yields keyboard focus and Escape to a dialog above the mobile drawer', async () => {
    const { app } = await renderSidebar('user', false)
    app.setMobileOpen(true)
    await flushPromises()
    dialog = mount(BaseDialog, {
      attachTo: document.body,
      props: { show: true, title: 'Announcement', showCloseButton: false },
      slots: { default: '<button id="dialog-first">First</button><button id="dialog-last">Last</button>' },
    })
    await flushPromises()
    const press = (key: string, shiftKey = false) => document.activeElement?.dispatchEvent(
      new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true }))
    expect(document.activeElement?.id).toBe('dialog-first')
    press('Tab')
    expect(document.activeElement?.id).toBe('dialog-last')
    press('Tab')
    expect(document.activeElement?.id).toBe('dialog-first')
    press('Tab', true)
    expect(document.activeElement?.id).toBe('dialog-last')
    press('Escape')
    expect(dialog.emitted('close')).toHaveLength(1)
    expect(app.mobileOpen).toBe(true)
    await dialog.setProps({ show: false })
    expect(wrapper!.get('.sidebar').element.contains(document.activeElement)).toBe(true)
    press('Escape')
    await flushPromises()
    expect(app.mobileOpen).toBe(false)
  })
})

describe('AppSidebar header styles', () => {
  it('does not clip the version badge dropdown', () => {
    const sidebarHeaderBlockMatch = styleSource.match(/\.sidebar-header\s*\{[\s\S]*?\n {2}\}/)
    const sidebarBrandBlockMatch = componentSource.match(/\.sidebar-brand\s*\{[\s\S]*?\n\}/)

    expect(sidebarHeaderBlockMatch).not.toBeNull()
    expect(sidebarBrandBlockMatch).not.toBeNull()
    expect(sidebarHeaderBlockMatch?.[0]).not.toContain('@apply overflow-hidden;')
    expect(sidebarBrandBlockMatch?.[0]).not.toContain('overflow: hidden;')
  })
})

describe('AppSidebar user navigation', () => {
  it('hides the legacy subscriptions entry while keeping the route available', () => {
    expect(navigationSource).not.toContain("{ path: '/subscriptions'")
  })

  it('omits the removed canvas and ticket destinations', () => {
    expect(navigationSource).not.toContain("{ path: '/infinite-canvas'")
    expect(navigationSource).not.toContain("t('nav.infiniteCanvas')")
    expect(navigationSource).not.toContain("path: '/tickets'")
    expect(navigationSource).not.toContain("path: '/admin/tickets'")
  })
})
