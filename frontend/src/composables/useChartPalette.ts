import { computed, ref } from 'vue'
import { useMutationObserver } from '@vueuse/core'

// Keep the same color order for chart segments and their legends in both themes.
const lightSeries = [
  '#3b82f6', '#10b981', '#6366f1', '#f59e0b', '#06b6d4',
  '#f43f5e', '#8b5cf6', '#f97316', '#14b8a6', '#ec4899',
  '#0ea5e9', '#22c55e', '#a855f7', '#eab308', '#64748b'
]
const darkSeries = [
  '#60a5fa', '#34d399', '#818cf8', '#fbbf24', '#22d3ee',
  '#fb7185', '#a78bfa', '#fb923c', '#2dd4bf', '#f472b6',
  '#38bdf8', '#4ade80', '#c084fc', '#facc15', '#94a3b8'
]

export function useChartPalette() {
  const dark = ref(document.documentElement.classList.contains('dark'))
  useMutationObserver(document.documentElement, () => {
    dark.value = document.documentElement.classList.contains('dark')
  }, { attributes: true, attributeFilter: ['class'] })

  return computed(() => {
    const series = dark.value ? darkSeries : lightSeries
    return {
      isDark: dark.value,
      series,
      accent: series[0],
      blue: series[0],
      green: series[1],
      indigo: series[2],
      amber: series[3],
      cyan: series[4],
      danger: series[5],
      purple: series[6],
      orange: series[7],
      other: dark.value ? '#94a3b8' : '#64748b',
      surface: dark.value ? '#1d2027' : '#ffffff',
      text: dark.value ? '#b4bac6' : '#646c7a',
      grid: dark.value ? '#313640' : '#e2e5eb',
      tooltip: {
        backgroundColor: dark.value ? '#1d2027' : '#ffffff',
        titleColor: dark.value ? '#eceef2' : '#171a21',
        bodyColor: dark.value ? '#a4abb8' : '#5d6573',
        borderColor: dark.value ? '#313640' : '#e2e5eb',
        footerColor: dark.value ? '#b4bac6' : '#5d6573',
        borderWidth: 1,
        padding: 12,
        cornerRadius: 8,
        boxWidth: 8,
        boxHeight: 8,
        boxPadding: 5,
        titleMarginBottom: 6,
        bodySpacing: 4,
        footerMarginTop: 6,
        usePointStyle: true,
        titleFont: { size: 12, weight: 600 as const },
        bodyFont: { size: 12 },
        footerFont: { size: 11 }
      }
    }
  })
}

// Preserve the dashboard timezone and keep the date even if Chart.js skips midnight.
export function compactTimeTicks(labels: readonly string[]) {
  return {
    autoSkip: true,
    autoSkipPadding: 14,
    maxTicksLimit: 8,
    minRotation: 0,
    maxRotation: 0,
    callback(value: string | number) {
      const label = labels[Number(value)] ?? String(value)
      const match = /^\d{4}-(\d{2}-\d{2})(?:[T ](\d{2}:\d{2}))?/.exec(label.trim())
      if (!match) return label
      return match[2] ? match[1] + ' ' + match[2] : match[1]
    }
  }
}
