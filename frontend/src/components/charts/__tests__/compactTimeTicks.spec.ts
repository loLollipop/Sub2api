import { describe, expect, it } from 'vitest'
import { compactTimeTicks } from '@/composables/useChartPalette'

describe('compact time ticks', () => {
  it('keeps day boundaries after auto-skip without shifting a timezone', () => {
    const raw = ['2026-12-31 23:30', '2027-01-01 00:00', '2027-01-01T01:00:00+08:00']
    const ticks = compactTimeTicks(raw)
    expect(ticks.callback(0)).toBe('12-31 23:30')
    expect(ticks.callback(2)).toBe('01-01 01:00')
    expect(raw[2]).toBe('2027-01-01T01:00:00+08:00')
    expect(ticks.maxRotation).toBe(0)
  })

  it('preserves existing localized labels and handles incomplete series', () => {
    const ticks = compactTimeTicks(['2026-11-03', '第 2 天', '14:30'])
    expect(ticks.callback('0')).toBe('11-03')
    expect(ticks.callback(1)).toBe('第 2 天')
    expect(ticks.callback(2)).toBe('14:30')
    expect(ticks.callback(5)).toBe('5')
  })
})
