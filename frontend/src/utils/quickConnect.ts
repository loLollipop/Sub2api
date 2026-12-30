import type { ApiKey, Group, GroupPlatform } from '@/types'
import { apiSiteRoot } from './apiBaseUrl'
import { CC_SWITCH_APPS, defaultCcSwitchApp, isCcSwitchApp, type CcSwitchApp, type CcSwitchApiFormat } from './ccswitchImport'
import { supportsExtraAgent } from './extraAgentSetup'

export type Protocol = 'responses' | 'chat' | 'anthropic' | 'gemini'
export type ExtraAgent = 'openclaw' | 'hermes' | 'pi'
export type ManualAgent = 'codex' | 'claude' | 'gemini' | 'opencode' | 'grok' | 'typesafe'
export const labels = {
  codex: 'Codex', claude: 'Claude Code', gemini: 'Gemini CLI', opencode: 'OpenCode',
  grok: 'Grok', typesafe: 'TypeSafe', openclaw: 'OpenClaw', hermes: 'Hermes', pi: 'pi'
}
export type Agent = keyof typeof labels
export const isExtra = (id: Agent): id is ExtraAgent => id === 'openclaw' || id === 'hermes' || id === 'pi'

export function keyRoutes(row: ApiKey, groups: Group[]): Group[] {
  const ids = row.group_ids?.length ? row.group_ids : [row.group_id ?? row.group?.id]
  return [...new Set(ids)].flatMap(id => {
    const group = groups.find(g => g.id === id) ?? (row.group?.id === id ? row.group : undefined)
    return group && group.status !== 'inactive' ? [group] : []
  })
}

export function usableKey(value: string): boolean {
  return /^[a-zA-Z0-9_.:+/=-]+$/.test(value) && !!value && !value.includes('...')
}

// A configured API may live behind a gateway prefix. Never turn arbitrary
// credentials, shell metacharacters or redirected model requests into examples.
export function siteRoot(value: string): string {
  try {
    const url = new URL(value)
    if (url.username || url.password || !/^https?:$/.test(url.protocol)) return ''
    if (url.protocol !== 'https:' && !['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)) return ''
    if (!/^[/a-zA-Z0-9._~-]*$/.test(url.pathname) || /\/sk-[^/]+/i.test(url.pathname)) return ''
    return apiSiteRoot(url.origin + url.pathname.replace(/\/v1beta\/*$/i, ''))
  } catch {
    return ''
  }
}

export function routeRoot(root: string, group?: Group): string {
  return group?.platform === 'antigravity' && !root.endsWith('/antigravity') ? root + '/antigravity' : root
}

export function protocols(group: Group): Protocol[] {
  const cross = group.cross_protocol_conversion_enabled
  if (group.claude_code_only) return ['anthropic']
  switch (group.platform) {
    case 'typesafe': return []
    case 'openai': return group.allow_messages_dispatch || cross ? ['responses', 'chat', 'anthropic'] : ['responses', 'chat']
    case 'anthropic': return cross ? ['anthropic', 'responses', 'chat'] : ['anthropic']
    case 'gemini': return ['gemini']
    case 'antigravity': return ['anthropic', 'gemini']
    case 'grok': return ['chat', 'responses', 'anthropic']
    case 'composite': return ['responses', 'chat', 'anthropic']
    default: return ['anthropic', 'responses', 'chat']
  }
}

export function manualAgents(group: Group): ManualAgent[] {
  if (group.claude_code_only) return ['claude']
  if (group.platform === 'typesafe') return ['typesafe']
  const result: ManualAgent[] = []
  if (group.platform === 'grok') result.push('grok')
  for (const protocol of protocols(group)) {
    if (protocol === 'responses') result.push('codex')
    if (protocol === 'anthropic') result.push('claude')
    if (protocol === 'gemini') result.push('gemini')
  }
  // Keep the existing routed Codex instructions for the dedicated native gateways.
  if (['gemini', 'antigravity'].includes(group.platform)) result.push('codex')
  return [...result, 'opencode']
}

export function agentOptions(groups: Group[]) {
  const options = new Map<Agent, { group: Group, protocol: Protocol }>()
  for (const group of groups) {
    for (const agent of manualAgents(group)) {
      const protocol = agent === 'codex' ? 'responses' : agent === 'claude' ? 'anthropic'
        : agent === 'gemini' ? 'gemini' : protocols(group)[0] || 'chat'
      if (!options.has(agent)) options.set(agent, { group, protocol })
    }
  }
  for (const agent of ['openclaw', 'hermes', 'pi'] as const) {
    for (const group of groups) {
      if (group.claude_code_only) continue
      const protocol = protocols(group).find(p => supportsExtraAgent(agent, p))
      if (protocol) {
        options.set(agent, { group, protocol })
        break
      }
    }
  }
  return options
}

export function apiAddress(root: string, protocol: Protocol): string {
  if (!root) return ''
  return root + (protocol === 'anthropic' ? '' : protocol === 'gemini' ? '/v1beta' : '/v1')
}

// Store only validated client identifiers, never key material, URLs, or model lists.
export function rememberClient(kind: 'ccs' | 'direct', id: Agent | CcSwitchApp) {
  try { localStorage.setItem('quick-connect.' + kind, id) } catch { /* optional preference */ }
}

export function lastClient(kind: 'ccs' | 'direct') {
  try { return localStorage.getItem('quick-connect.' + kind) } catch { return null }
}

// Only offer formats a client can use directly, without enabling a separate local proxy.
const chatFormats: Protocol[] = ['chat', 'responses', 'anthropic']
const allFormats: Protocol[] = [...chatFormats, 'gemini']
const ccSwitchProtocols: Record<CcSwitchApp, Protocol[]> = {
  claude: ['anthropic'], 'claude-desktop': ['anthropic'], codex: ['responses'],
  gemini: ['gemini'], agy: ['gemini'], grokbuild: ['responses'],
  opencode: allFormats, openclaw: allFormats, pi: allFormats, kimi: allFormats, omp: allFormats,
  hermes: chatFormats, mcode: chatFormats, dsh: chatFormats
}
const ccSwitchFormats: Record<Protocol, CcSwitchApiFormat> = {
  chat: 'openai_chat', responses: 'openai_responses', anthropic: 'anthropic', gemini: 'gemini_native'
}

export function ccSwitchRoutes(groups: Group[]) {
  const routes = new Map<CcSwitchApp, { group: Group, apiFormat: CcSwitchApiFormat }>()
  for (const group of groups) {
    const available = protocols(group)
    for (const app of CC_SWITCH_APPS) {
      if (routes.has(app) || (group.claude_code_only && app !== 'claude')) continue
      if (app === 'grokbuild' && group.platform !== 'grok') continue
      const protocol = ccSwitchProtocols[app].find(p => available.includes(p))
      if (protocol) routes.set(app, { group, apiFormat: ccSwitchFormats[protocol] })
    }
  }
  return routes
}

export function initialCcApp(platform: GroupPlatform | undefined, apps: CcSwitchApp[]): CcSwitchApp {
  const saved = lastClient('ccs')
  if (saved && isCcSwitchApp(saved) && apps.includes(saved)) return saved
  const preferred = platform === 'composite' ? 'codex' : defaultCcSwitchApp(platform)
  return apps.includes(preferred) ? preferred : apps[0] ?? preferred
}

export function isWindowsClient() {
  return typeof navigator !== 'undefined' && /Windows|Win32|Win64/i.test(navigator.userAgent + ' ' + navigator.platform)
}

export const validModelId = (id: string) => /^[a-zA-Z0-9][a-zA-Z0-9._/:@+-]{0,199}$/.test(id)
