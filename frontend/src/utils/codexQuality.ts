import type { CodexQualityConfig } from '@/types'

export const codexEfforts: readonly CodexQualityConfig['effort'][] = ['none', 'minimal', 'low', 'medium', 'high', 'xhigh']

export const defaultCodexConfig = (): CodexQualityConfig => ({ mode: 'candy', effort: 'low', expected_model: '' })

export const completeCodexConfig = (config?: Partial<CodexQualityConfig>): CodexQualityConfig => ({
  mode: config?.mode || 'candy', effort: config?.effort || 'low', expected_model: config?.expected_model || ''
})

export interface CodexSample {
  status: string
  answer?: string
  error?: string
  attempts: number
  usage: { input_tokens: number; output_tokens: number; reasoning_tokens: number }
}

export interface CodexReport {
  provider: 'codex_candy'
  model: string
  config: CodexQualityConfig
  status: string
  reason: string
  candy?: CodexSample[]
  fingerprint_samples?: CodexSample[]
  detector_revision?: string
  fingerprint?: {
    prediction: string
    prediction_name?: string
    family_prediction_name?: string
    probability: number | null
    used_outputs: number
    decision?: string
  }
}

export function parseCodexReport(text: string): CodexReport | null {
  try {
    const data = JSON.parse(text)
    return data && data.provider === 'codex_candy' && typeof data.model === 'string' && typeof data.status === 'string'
      && typeof data.reason === 'string' && data.config && typeof data.config.mode === 'string'
      && (!data.candy || Array.isArray(data.candy)) && (!data.fingerprint_samples || Array.isArray(data.fingerprint_samples)) ? data : null
  } catch { return null }
}
