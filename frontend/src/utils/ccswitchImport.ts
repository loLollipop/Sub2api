import type { GroupPlatform } from '@/types'

export const OPENAI_CC_SWITCH_CODEX_MODEL = 'gpt-5.6-sol'
export const GROK_CC_SWITCH_MODEL = 'grok-4.6'
export const CLAUDE_CC_SWITCH_MODEL = 'claude-sonnet-4-6'
export const GEMINI_CC_SWITCH_MODEL = 'gemini-2.5-pro'

export type CcSwitchApiFormat = 'openai_chat' | 'openai_responses' | 'anthropic' | 'gemini_native'
export type CcSwitchClientType = 'claude' | 'gemini'

// Mirrors farion1231/cc-switch APP_IDS / AppType.
export type CcSwitchApp =
  | 'claude'
  | 'claude-desktop'
  | 'codex'
  | 'gemini'
  | 'grokbuild'
  | 'opencode'
  | 'openclaw'
  | 'hermes'
  | 'pi'
  | 'mcode'
  | 'kimi'
  | 'dsh'
  | 'agy'
  | 'omp'

// Keep the order in step with AppType::all() in CC Switch v4.0.26.
export const CC_SWITCH_APPS: CcSwitchApp[] = [
  'claude',
  'claude-desktop',
  'codex',
  'gemini',
  'grokbuild',
  'opencode',
  'openclaw',
  'hermes',
  'pi',
  'mcode',
  'kimi',
  'dsh',
  'agy',
  'omp'
]

export const CC_SWITCH_APP_LABEL_KEYS: Record<CcSwitchApp, string> = {
  claude: 'claude',
  'claude-desktop': 'claudeDesktop',
  codex: 'codex',
  gemini: 'gemini',
  grokbuild: 'grok',
  opencode: 'opencode',
  openclaw: 'openclaw',
  hermes: 'hermes',
  pi: 'pi',
  mcode: 'mcode',
  kimi: 'kimi',
  dsh: 'dsh',
  agy: 'agy',
  omp: 'omp'
}

// CC Switch v4.0.26 accepts provider deeplinks for every app.
export const CC_SWITCH_PROVIDER_DEEPLINK_APPS: readonly CcSwitchApp[] = CC_SWITCH_APPS

export interface CcSwitchImportConfig {
  app: CcSwitchApp
  endpoint: string
  model?: string
}

export interface CcSwitchImportDeeplinkInput {
  baseUrl: string
  platform?: GroupPlatform | null
  clientType?: CcSwitchClientType
  apiFormat?: CcSwitchApiFormat
  providerName: string
  apiKey: string
  usageScript: string
  app?: CcSwitchApp
  model?: string
}

function withV1Endpoint(baseUrl: string, path = ''): string {
  const url = new URL(baseUrl)
  const pathname = url.pathname.replace(/\/+$/, '')
  url.pathname = `${pathname.endsWith('/v1') ? pathname : `${pathname}/v1`}${path}`
  url.hash = ''
  return url.toString()
}

export function isCcSwitchApp(value: string): value is CcSwitchApp {
  return (CC_SWITCH_APPS as readonly string[]).includes(value)
}

export function ccSwitchProviderDeeplinkSupported(app: CcSwitchApp): boolean {
  return (CC_SWITCH_PROVIDER_DEEPLINK_APPS as readonly string[]).includes(app)
}

// The v4.0.26 provider parser rejects a missing or blank model for Pi-family apps.
export function ccSwitchModelRequired(app: CcSwitchApp): boolean {
  return ['pi', 'mcode', 'kimi', 'dsh', 'omp'].includes(app)
}

export function defaultCcSwitchApp(
  platform: GroupPlatform | undefined | null,
  clientType: CcSwitchClientType = 'claude'
): CcSwitchApp {
  switch (platform || 'anthropic') {
    case 'antigravity':
      return clientType === 'gemini' ? 'gemini' : 'claude'
    case 'openai':
      return 'codex'
    case 'gemini':
      return 'gemini'
    case 'grok':
      return 'grokbuild'
    default:
      return 'claude'
  }
}

export function defaultCcSwitchModel(app: CcSwitchApp): string {
  switch (app) {
    case 'claude':
    case 'claude-desktop':
      return CLAUDE_CC_SWITCH_MODEL
    case 'codex':
    case 'mcode':
    case 'kimi':
    case 'dsh':
    case 'omp':
      return OPENAI_CC_SWITCH_CODEX_MODEL
    case 'gemini':
    case 'agy':
      return GEMINI_CC_SWITCH_MODEL
    case 'grokbuild':
      return GROK_CC_SWITCH_MODEL
    default:
      return CLAUDE_CC_SWITCH_MODEL
  }
}

export function parseCcSwitchModelsList(payload: unknown): string[] {
  if (!payload || typeof payload !== 'object') return []
  const data = (payload as { data?: unknown }).data
  if (!Array.isArray(data)) return []
  const seen = new Set<string>()
  const ids: string[] = []
  for (const item of data) {
    let id = ''
    if (typeof item === 'string') {
      id = item.trim()
    } else if (item && typeof item === 'object') {
      const row = item as { id?: unknown; name?: unknown }
      if (typeof row.id === 'string') id = row.id.trim()
      else if (typeof row.name === 'string') id = row.name.trim()
    }
    if (!id || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}

export function pickCcSwitchModel(preferred: string, available: string[]): string {
  if (preferred && available.includes(preferred)) return preferred
  if (available.length > 0) return available[0]
  return preferred
}

export async function fetchCcSwitchModels(
  baseUrl: string,
  apiKey: string,
  signal?: AbortSignal
): Promise<string[]> {
  const response = await fetch(withV1Endpoint(baseUrl, '/models'), {
    headers: { Authorization: `Bearer ${apiKey}` },
    redirect: 'error',
    credentials: 'omit',
    referrerPolicy: 'no-referrer',
    cache: 'no-store',
    signal
  })
  if (!response.ok) {
    throw new Error(`models ${response.status}`)
  }
  return parseCcSwitchModelsList(await response.json())
}

export function resolveCcSwitchEndpoint(
  platform: GroupPlatform | undefined | null,
  app: CcSwitchApp,
  baseUrl: string,
  apiFormat?: CcSwitchApiFormat
): string {
  const url = new URL(baseUrl)
  let path = url.pathname.replace(/\/+$/, '').replace(/\/v1(?:beta)?$/i, '')
  if (platform === 'antigravity' && !path.endsWith('/antigravity')) path += '/antigravity'
  if (app === 'grokbuild' || apiFormat === 'openai_chat' || apiFormat === 'openai_responses' ||
      (app === 'opencode' && apiFormat === 'anthropic')) {
    path += '/v1'
  } else if (apiFormat === 'gemini_native' && app !== 'gemini' && app !== 'agy') {
    path += '/v1beta'
  }
  return url.origin + path + url.search
}

export function resolveCcSwitchImportConfig(
  platform: GroupPlatform | undefined | null,
  clientType: CcSwitchClientType,
  baseUrl: string,
  selectedApp?: CcSwitchApp
): CcSwitchImportConfig {
  const app = selectedApp ?? defaultCcSwitchApp(platform, clientType)
  const config: CcSwitchImportConfig = {
    app,
    endpoint: resolveCcSwitchEndpoint(platform, app, baseUrl)
  }
  const model = defaultCcSwitchModel(app)
  if (model) {
    config.model = model
  }
  return config
}

export function buildCcSwitchImportDeeplink(input: CcSwitchImportDeeplinkInput): string {
  const clientType = input.clientType ?? 'claude'
  const app = input.app ?? defaultCcSwitchApp(input.platform, clientType)
  const model =
    input.model !== undefined ? input.model.trim() : defaultCcSwitchModel(app)
  if (ccSwitchModelRequired(app) && !model) {
    throw new Error(`${app} providers require a model`)
  }
  const endpoint = resolveCcSwitchEndpoint(input.platform, app, input.baseUrl, input.apiFormat)
  const entries: [string, string][] = [
    ['resource', 'provider'],
    ['app', app],
    ['name', input.providerName],
    ['homepage', input.baseUrl],
    ['endpoint', endpoint],
    ['apiKey', input.apiKey],
    ['configFormat', 'json'],
    ['enabled', 'false'],
    ['usageEnabled', 'true'],
    ['usageScript', btoa(input.usageScript)],
    ['usageAutoInterval', '30']
  ]

  if (input.apiFormat) entries.push(['apiFormat', input.apiFormat])
  if (model) {
    entries.splice(2, 0, ['model', model])
  }

  return `ccswitch://v1/import?${new URLSearchParams(entries).toString()}`
}
