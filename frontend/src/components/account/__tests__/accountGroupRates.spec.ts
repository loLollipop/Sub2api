import { describe, expect, it } from 'vitest'
import type { AdminGroup } from '@/types'
import { changedGroupRates, groupRatePreview, isGroupRateValid, selectedRateGroups, suggestedGroupRate, validMarginTarget } from '../accountGroupRates'

const pro = {
  id: 8, name: 'Pro', status: 'active', rate_multiplier: 0.25, platform: 'openai',
  profit_control_enabled: true, profit_min_margin: 0.3, profit_safety_buffer: 0.02
} as AdminGroup
const stable = { ...pro, id: 9, name: 'Stable', rate_multiplier: 0.15, profit_control_enabled: false }

describe('account editor group pricing', () => {
  it('compares base rates, preserves zero cost and treats the protection limit as inclusive', () => {
    expect(groupRatePreview(pro, 0.25, 0.15)).toEqual({ margin: 40, loss: false, limit: null })
    expect(groupRatePreview(pro, 0.25, 0.17)?.limit).toBeNull()
    expect(groupRatePreview(pro, 0.25, 0.18)?.limit).toBeCloseTo(0.17)
    expect(groupRatePreview(stable, 0.15, 0.18)).toEqual({ margin: -20, loss: true, limit: null })
    expect(groupRatePreview(stable, 0.15, 0)).toEqual({ margin: 100, loss: false, limit: null })
    expect(groupRatePreview(pro, 0, 0.15)).toBeNull()
    expect(groupRatePreview(pro, 0.25, Number.NaN)).toBeNull()
  })
  it('keeps selected groups once and omits unchanged rates', () => {
    const rows = selectedRateGroups([stable, pro], [8, 9, 8, 13])
    expect(rows).toEqual([pro, stable])
    expect(changedGroupRates(rows, {
      8: { previous: 0.25, value: '0.30' },
      9: { previous: 0.15, value: '0.150' },
      13: { previous: 1, value: '2' }
    })).toEqual([{ id: 8, name: 'Pro', previous: 0.25, next: 0.3 }])
    expect(pro.rate_multiplier).toBe(0.25)
  })
  it('rejects invalid values and stale drafts', () => {
    for (const value of ['', '0', '-1', 'NaN', '0.00001', '1.00001', '0x2', 'Infinity', '1000000']) {
      expect(isGroupRateValid(value)).toBe(false)
    }
    expect(isGroupRateValid('0.0001')).toBe(true)
    expect(changedGroupRates([pro], { 8: { previous: 0.21, value: '0.3' } })).toBeNull()
    expect(changedGroupRates([{ ...pro, status: 'inactive' }], { 8: { previous: 0.25, value: '0.3' } })).toBeNull()
  })
})

describe('group price suggestions', () => {
  it('uses gross margin on selling price, including exact decimal boundaries', () => {
    expect(suggestedGroupRate(0.15, '40')).toBe(0.25)
    expect(suggestedGroupRate(0.18, '40.00')).toBe(0.3)
    expect(suggestedGroupRate(0.135, '40')).toBe(0.225)
    expect(suggestedGroupRate(0.1, '40')).toBe(0.1667)
    expect(suggestedGroupRate(0.0001, '99.99')).toBe(1)
    expect(suggestedGroupRate(999999.9999, '0')).toBe(999999.9999)
    expect(suggestedGroupRate(0.15, '37.5')).toBe(0.24)
  })

  it('selects the smallest four-decimal price that meets the target', () => {
    for (const cost of [0.0001, 0.021, 0.13, 0.15, 0.18, 0.2345, 1.29, 23.4567]) {
      for (const target of ['0', '12.5', '33.33', '40', '77.01', '99.99']) {
        const rate = suggestedGroupRate(cost, target)!
        const remaining = 1 - Number(target) / 100
        expect(rate * remaining).toBeGreaterThanOrEqual(cost - 1e-10)
        expect((rate - 0.0001) * remaining).toBeLessThan(cost - 1e-10)
      }
    }
  })

  it('never suggests a free rate or invalid prices', () => {
    for (const cost of [0, -1, 0.00001, 1.12345, 999999, NaN, Infinity]) {
      expect(suggestedGroupRate(cost, '40')).toBeNull()
    }
    for (const input of ['', ' ', '100', '-1', '99.999', '0e1', 'NaN', 'Infinity', '3%']) {
      expect(validMarginTarget(input)).toBe(false)
      expect(suggestedGroupRate(0.15, input)).toBeNull()
    }
  })
})
