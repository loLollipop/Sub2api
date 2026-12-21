export function parseScheduledTestInterval(schedule: string): { amount: number; unit: 'm' | 'h' } | null {
  const match = /^@every ([0-9]+)([mh])$/.exec(schedule)
  return match ? { amount: Number(match[1]), unit: match[2] === 'h' ? 'h' : 'm' } : null
}
