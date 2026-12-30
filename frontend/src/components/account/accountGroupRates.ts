import type { AdminGroup, Group } from '@/types'

export type GroupRateDrafts = Record<number, { previous: number, value: string, suggestedCost?: number }>
export type GroupRateChange = { id: number, name: string, previous: number, next: number, count?: number }

export function isGroupRateValid(raw: string): boolean {
  return /^(?:\d+(?:\.\d{1,4})?|\.\d{1,4})$/.test(raw) && Number(raw) > 0 && Number(raw) < 1_000_000
}

// Target percentages use basis points. Account and group rates are stored as
// decimal(10,4). The largest numerator is below Number.MAX_SAFE_INTEGER.
export function validMarginTarget(raw: string): boolean {
  return /^(?:\d{1,2}(?:\.\d{1,2})?|\.\d{1,2})$/.test(raw)
}

export function suggestedGroupRate(cost: number, target: string): number | null {
  if (!validMarginTarget(target) || !Number.isFinite(cost) || cost <= 0 || cost >= 1_000_000) return null
  const units = Math.round(cost * 10_000)
  if (units / 10_000 !== cost) return null
  const points = Math.round(Number(target) * 100)
  const priceUnits = Math.ceil(units * 10_000 / (10_000 - points))
  return priceUnits < 10_000_000_000 ? priceUnits / 10_000 : null
}

// This comparison uses the two base multipliers only. The billing path owns
// peak windows, model pricing and personal overrides.
export function groupRatePreview(group: Group, price: number, cost: number) {
  if (!Number.isFinite(price) || price <= 0 || !Number.isFinite(cost) || cost < 0) return null
  const policy: Partial<AdminGroup> = group
  const threshold = price * (1 - (policy.profit_min_margin ?? 0) - (policy.profit_safety_buffer ?? 0))
  const blocked = policy.profit_control_enabled === true && cost - threshold > 1e-9 * Math.max(1, Math.abs(threshold))
  return {
    margin: Number(((price - cost) / price * 100).toFixed(2)),
    loss: cost > price,
    limit: blocked ? threshold : null
  }
}

export function selectedRateGroups(groups: Group[], selected: number[]): Group[] {
  const byID = new Map(groups.map(group => [group.id, group]))
  return Array.from(new Set(selected)).map(id => byID.get(id))
    .filter((group): group is Group => !!group && Number.isFinite(group.rate_multiplier))
}

// Do not write unchanged or deselected groups.
export function changedGroupRates(groups: Group[], drafts: GroupRateDrafts): GroupRateChange[] | null {
  const changes: GroupRateChange[] = []
  for (const group of groups) {
    const draft = drafts[group.id]
    if (!draft || (Number(draft.value) === draft.previous && isGroupRateValid(draft.value))) continue
    if (group.status !== 'active' || !isGroupRateValid(draft.value) || group.rate_multiplier !== draft.previous) return null
    changes.push({ id: group.id, name: group.name, previous: draft.previous, next: Number(draft.value) })
  }
  return changes
}
