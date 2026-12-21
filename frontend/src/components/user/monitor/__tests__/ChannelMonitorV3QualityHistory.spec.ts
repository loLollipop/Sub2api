import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MonitorQualityEvent } from '@/api/channelMonitorV2'
import ChannelMonitorV3QualityHistory from '../ChannelMonitorV3QualityHistory.vue'
import { getQualityArtwork, getQualityEvents } from '@/api/channelMonitorV2'
import { ref } from 'vue'

const stripWidth = ref(280)
vi.mock('@vueuse/core', () => ({
  useElementSize: () => ({ width: stripWidth }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key,
      locale: { value: 'zh-CN' },
    }),
  }
})

vi.mock('@/api/channelMonitorV2', () => ({
  getQualityEvents: vi.fn(),
  getQualityArtwork: vi.fn(),
}))

const mockedEvents = vi.mocked(getQualityEvents)
const mockedArtwork = vi.mocked(getQualityArtwork)
enableAutoUnmount(afterEach)

function event(id: number, status: 'success' | 'degraded'): MonitorQualityEvent {
  return {
    id,
    group_id: 43,
    model_id: 'claude-sonnet-5',
    status,
    error_message: status === 'degraded' ? 'feet do not plausibly contact crank pedals' : '',
    created_at: '2026-09-28T04:28:14+08:00',
  }
}

function mountHistory(props: Record<string, unknown> = {}) {
  return mount(ChannelMonitorV3QualityHistory, {
    props: { groupId: 43, enabled: true, ...props },
    global: { stubs: { teleport: true } },
  })
}

describe('ChannelMonitorV3QualityHistory', () => {
  it('pauses periodic history requests when the page is hidden', async () => {
    vi.useFakeTimers()
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    mockedEvents.mockResolvedValue([])
    const wrapper = mountHistory()
    try {
      await flushPromises()
      expect(mockedEvents).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(120000)
      expect(mockedEvents).toHaveBeenCalledTimes(1)
      visibility.mockReturnValue('visible')
      await vi.advanceTimersByTimeAsync(60000); await flushPromises()
      expect(mockedEvents).toHaveBeenCalledTimes(2)
    } finally { wrapper.unmount(); visibility.mockRestore(); vi.useRealTimers() }
  })
  it('shows tested and actual models without a duplicate fingerprint row or chip provider label', async () => {
    mockedEvents.mockResolvedValue([{ ...event(9, 'degraded'), model_id: 'gpt-6-astra', quality_provider: 'chanshui',
      audit_summary: { score: 0, candidate_model: 'gpt-5.6-luna', sections: [{ name: 'fingerprint', status: '', score: null }] } }])
    const wrapper = mountHistory(); await flushPromises()
    await wrapper.get('[data-testid="quality-history-chip-9"]').trigger('mouseenter'); await flushPromises()
    expect(wrapper.get('[data-testid="quality-tested-model"]').text()).toContain('gpt-6-astra')
    expect(wrapper.get('[data-testid="quality-actual-model"]').text()).toContain('gpt-5.6-luna')
    expect(wrapper.get('[data-testid="quality-audit-summary"]').text()).not.toContain('monitorCommon.qualitySections.fingerprint')
    expect(wrapper.get('[data-testid="quality-history-chip-9"]').text()).not.toContain('monitorCommon.qualityChanshui')
    expect(mockedArtwork).not.toHaveBeenCalled()
  })
  it('shows the local Codex summary without downloading raw answers', async () => {
    mockedEvents.mockResolvedValue([{ ...event(11, 'success'), quality_provider: 'codex_candy', audit_summary: { score: 100, candidate_model: 'gpt-6-astra', sections: [{ name: 'candy', status: 'audit_pass', score: 100 }] } }])
    const wrapper = mountHistory(); await flushPromises()
    await wrapper.get('[data-testid="quality-history-chip-11"]').trigger('mouseenter'); await flushPromises()
    expect(mockedArtwork).not.toHaveBeenCalled()
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.get('[data-testid="quality-audit-summary"]').text()).toContain('monitorCommon.qualityCandyScore')
    expect(wrapper.text()).toContain('monitorCommon.qualityCodexCandy')
    expect(wrapper.get('[data-testid="quality-actual-model"]').text()).toContain('gpt-6-astra')
  })
  it('shows a safe Chanshui summary without requesting artwork', async () => {
    mockedEvents.mockResolvedValue([{ ...event(9, 'success'), quality_provider: 'chanshui',
      audit_summary: { score: 100, candidate_model: 'gpt-6-astra', sections: [{ name: 'fingerprint', status: '', score: null }] } }])
    const wrapper = mountHistory(); await flushPromises()
    await wrapper.get('[data-testid="quality-history-chip-9"]').trigger('mouseenter'); await flushPromises()
    expect(mockedArtwork).not.toHaveBeenCalled()
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.get('[data-testid="quality-audit-summary"]').text()).toContain('gpt-6-astra')
    expect(wrapper.text()).toContain('100')
    wrapper.unmount()
  })
  beforeEach(() => {
    stripWidth.value = 280
    vi.clearAllMocks()
  })

  it('does not fetch or render when detection is disabled', async () => {
    const wrapper = mountHistory({ enabled: false })
    await flushPromises()
    expect(mockedEvents).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="channel-quality-history"]').exists()).toBe(false)
  })

  it('left-aligns completed checks from oldest to newest and marks degraded ones', async () => {
    mockedEvents.mockResolvedValue([
      { ...event(2, 'degraded'), created_at: '2026-11-17T12:00:00Z' },
      { ...event(1, 'success'), created_at: '2026-11-17T11:55:00Z' },
    ])
    const wrapper = mountHistory()
    await flushPromises()
    expect(mockedEvents).toHaveBeenCalledWith(43, 30)
    expect(wrapper.findAll('.quality-history-slot')).toHaveLength(28)
    const chips = wrapper.findAll('.quality-history-chip')
    expect(chips).toHaveLength(2)
    expect(chips.map(chip => chip.attributes('data-testid'))).toEqual(['quality-history-chip-1', 'quality-history-chip-2'])
    expect(chips[0].classes()).toContain('is-pass')
    expect(chips[1].classes()).toContain('is-degraded')
  })

  it('keeps the latest fitting checks and replaces the oldest when a new check arrives', async () => {
    vi.useFakeTimers()
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    const history = Array.from({ length: 30 }, (_, i) => event(i + 1, 'success'))
    mockedEvents.mockResolvedValueOnce(history).mockResolvedValueOnce([event(31, 'degraded'), ...history.slice(1)])
    const wrapper = mountHistory()
    const chips = () => wrapper.findAll('.quality-history-chip')
    try {
      await flushPromises()
      expect(chips()).toHaveLength(30)
      stripWidth.value = 168
      await wrapper.vm.$nextTick()
      expect(chips()).toHaveLength(18)
      expect(chips()[0].attributes('data-testid')).toBe('quality-history-chip-13')
      await vi.advanceTimersByTimeAsync(60000)
      expect(chips()).toHaveLength(18)
      expect(chips()[0].attributes('data-testid')).toBe('quality-history-chip-14')
      expect(chips().at(-1)?.attributes('data-testid')).toBe('quality-history-chip-31')
      expect(chips().at(-1)?.classes()).toContain('is-degraded')
    } finally {
      wrapper.unmount()
      visibility.mockRestore()
      vi.useRealTimers()
    }
  })

  it('shows the empty state when no completed checks exist', async () => {
    mockedEvents.mockResolvedValue([])
    const wrapper = mountHistory()
    await flushPromises()
    expect(wrapper.text()).toContain('monitorCommon.qualityHistoryEmpty')
  })

  it('lazily loads the artwork on hover and renders a sandboxed frame', async () => {
    mockedEvents.mockResolvedValue([event(2, 'degraded')])
    mockedArtwork.mockResolvedValue('<html><svg></svg></html>')
    const wrapper = mountHistory()
    await flushPromises()
    expect(mockedArtwork).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="quality-history-chip-2"]').trigger('mouseenter')
    expect(mockedArtwork).toHaveBeenCalledWith(43, 2, expect.anything())
    await flushPromises()

    const frame = wrapper.find('[data-testid="quality-history-artwork"]')
    expect(frame.exists()).toBe(true)
    expect(frame.attributes('sandbox')).toBe('allow-scripts')
    expect(frame.attributes('srcdoc')).toContain('<svg>')
    expect(wrapper.text()).toContain('feet do not plausibly contact crank pedals')
    expect(wrapper.get('[data-testid="quality-history-event-id"]').text()).toBe('#2')
  })

  it('reuses the cached artwork on a second hover', async () => {
    mockedEvents.mockResolvedValue([event(2, 'success')])
    mockedArtwork.mockResolvedValue('<html></html>')
    const wrapper = mountHistory()
    await flushPromises()
    const chip = wrapper.find('[data-testid="quality-history-chip-2"]')
    await chip.trigger('mouseenter')
    await flushPromises()
    await wrapper.find('.quality-history-strip').trigger('mouseleave')
    await chip.trigger('mouseenter')
    await flushPromises()
    expect(mockedArtwork).toHaveBeenCalledTimes(1)
  })

  it('reports a failed artwork load without breaking the popover', async () => {
    mockedEvents.mockResolvedValue([event(3, 'success')])
    mockedArtwork.mockRejectedValue(new Error('boom'))
    const wrapper = mountHistory()
    await flushPromises()
    await wrapper.find('[data-testid="quality-history-chip-3"]').trigger('mouseenter')
    await flushPromises()
    expect(wrapper.text()).toContain('monitorCommon.qualityArtworkFailed')
    expect(wrapper.find('[data-testid="quality-history-artwork"]').exists()).toBe(false)
  })
})
