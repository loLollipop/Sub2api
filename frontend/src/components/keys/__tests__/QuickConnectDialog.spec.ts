import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ApiKey, Group } from '@/types'
import QuickConnectDialog from '../QuickConnectDialog.vue'
import UseKeyModal from '../UseKeyModal.vue'
import zh from '@/i18n/locales/zh/dashboard'

const { copy } = vi.hoisted(() => ({ copy: vi.fn() }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({
    t: (key: string, values?: Record<string, string>) => key === 'keys.quick.prompt'
      ? zh.keys.quick.prompt.replace(/\{(\w+)\}/g, (_, name) => values?.[name] || '') : key
  })
}))
const group = { id: 216, name: 'Pro', platform: 'openai', rate_multiplier: 0.25 } as Group
const row = {
  id: 2, key: 'sk-local-test-abcdef', name: 'sensitive-key-name', group_id: 216, group, status: 'active'
} as ApiKey
function open(props = {}) {
  return mount(QuickConnectDialog, {
    props: {
      row, groups: [group], baseUrl: 'https://gateway.example/api/v1/', siteName: 'Test',
      hideCcSwitch: false, ...props
    },
    global: { stubs: {
      BaseDialog: { template: '<section><slot /><slot name="footer" /></section>' },
      Icon: true, QuickAgentIcon: true, UseKeyModal: true
    } }
  })
}
beforeEach(() => {
  vi.spyOn(window, 'open').mockReturnValue(null)
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: ['custom-a', 'custom-b'] }) }))
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  copy.mockReset()
  localStorage.clear()
})

describe('QuickConnectDialog', () => {
  it.each([null, { ...group, status: 'inactive' }])('hides importers without an active route (%o)', assigned => {
    const w = open({ row: { ...row, group: assigned, group_id: assigned?.id ?? null }, groups: [] })
    expect(w.find('[data-testid="quick-ccswitch"]').exists()).toBe(false)
    expect(w.find('[data-testid="quick-magpie"]').exists()).toBe(false)
    expect(fetch).not.toHaveBeenCalled()
    w.unmount()
  })
  it('only creates the native Magpie link at click and omits the key in optional keyless mode', async () => {
    const w = open()
    expect(w.html()).not.toContain(row.key)
    expect(w.html()).not.toContain('magpie://')
    expect(fetch).not.toHaveBeenCalled()
    expect(window.open).not.toHaveBeenCalled()
    await w.get('[data-testid="quick-magpie"]').trigger('click')
    const link = new URL(String(vi.mocked(window.open).mock.calls[0][0]))
    expect(link.protocol).toBe('magpie:')
    expect(link.searchParams.get('responses')).toBe('https://gateway.example/api/v1')
    expect(link.searchParams.get('chat')).toBe('https://gateway.example/api/v1')
    expect(link.searchParams.has('anthropic')).toBe(false)
    expect(link.searchParams.get('key')).toBe(row.key)
    await w.get('[data-testid="advanced"]').trigger('click')
    await w.get('[data-testid="no-key"]').trigger('click')
    expect(new URL(String(vi.mocked(window.open).mock.calls[1][0])).searchParams.has('key')).toBe(false)
    expect(w.html()).not.toContain(row.key)
    w.unmount()
  })
  it('offers only matching routes, respects hidden CC Switch and copies a secret-free AI prompt', async () => {
    const w = open({ hideCcSwitch: true })
    expect(w.find('[data-testid="quick-ccswitch"]').exists()).toBe(false)
    expect(w.find('[data-testid="setup-claude"]').exists()).toBe(false)
    await w.get('[data-testid="setup-ai"]').trigger('click')
    await w.get('[data-testid="copy-ai"]').trigger('click')
    const prompt = copy.mock.calls[0][0]
    expect(prompt).toContain('Codex')
    expect(prompt).toContain('确认')
    for (const text of [row.name, row.key, 'gateway.example', 'sk-local']) expect(prompt).not.toContain(text)
    expect(fetch).not.toHaveBeenCalled()
    w.unmount()
  })
  it.each(['', 'sk-***', 'sk-...abcd'])('never exports a masked or unavailable key (%s)', key => {
    const w = open({ row: { ...row, key } })
    expect(w.find('[data-testid="quick-magpie"]').exists()).toBe(false)
    expect(w.get('[data-testid="copy-secret"]').attributes('disabled')).toBeDefined()
    w.unmount()
  })
  it('supports multiple assigned platforms without writing to account or key data', async () => {
    const groups = [group, { id: 4, name: 'Claude', platform: 'anthropic' }]
    const w = open({ row: { ...row, group_ids: [216, 4] }, groups })
    await w.get('[data-testid="setup-claude"]').trigger('click')
    await flushPromises()
    const dialog = w.getComponent(UseKeyModal)
    expect(dialog.props('platform')).toBe('anthropic')
    expect(dialog.props('initialClient')).toBe('claude')
    expect(dialog.props('models')).toEqual(['custom-a', 'custom-b'])
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(localStorage.getItem('quick-connect.direct')).toBe('claude')
    expect(JSON.stringify(localStorage)).not.toContain(row.key)
    expect(group.rate_multiplier).toBe(0.25)
    w.unmount()
  })
  it('cancels stale discovery when the selected key changes', async () => {
    let resolveFirst!: (value: Response) => void
    vi.mocked(fetch).mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
    const w = open()
    await w.get('[data-testid="setup-codex"]').trigger('click')
    const signal = vi.mocked(fetch).mock.calls[0][1]?.signal
    await w.setProps({ row: { ...row, id: 3, key: 'sk-next-test' } })
    expect(signal?.aborted).toBe(true)
    await w.get('[data-testid="setup-codex"]').trigger('click')
    resolveFirst({ ok: true, json: async () => ({ data: ['obsolete'] }) } as Response)
    await flushPromises()
    expect(w.getComponent(UseKeyModal).props('models')).toEqual(['custom-a', 'custom-b'])
    w.unmount()
  })
  it('only shows manual snippets after choosing an extra agent', async () => {
    const w = open()
    await w.get('[data-testid="more-agents"]').trigger('click')
    await w.get('[data-testid="setup-pi"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('custom-a')
    expect(w.text()).toContain('SUB2API_API_KEY')
    expect(w.html()).not.toContain(row.key)
    w.unmount()
  })
})
