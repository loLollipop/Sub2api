import { afterEach, describe, expect, it } from 'vitest'
import type { Group, ApiKey } from '@/types'
import {
  agentOptions, apiAddress, ccSwitchRoutes, initialCcApp, keyRoutes, manualAgents, protocols,
  rememberClient, routeRoot, siteRoot, usableKey, validModelId
} from '../quickConnect'

const g = (id: number, platform: Group['platform'], attrs: Partial<Group> = {}) => ({ id, platform, ...attrs } as Group)
afterEach(() => localStorage.clear())

describe('quick connect route and client selection', () => {
  it('honors route order and only uses assigned groups without modifying original rates', () => {
    const groups = [g(1, 'openai', { rate_multiplier: 0.15 }), g(2, 'anthropic'), g(3, 'gemini'), g(4, 'openai')]
    const key = { group_ids: [2, 1, 2, 5], group: groups[1] } as ApiKey
    const before = JSON.stringify([key, groups])
    const routes = keyRoutes(key, groups)
    expect(routes.map(group => group.id)).toEqual([2, 1])
    const options = agentOptions(routes)
    expect(options.get('claude')?.group.id).toBe(2)
    expect(options.get('codex')?.group.id).toBe(1)
    expect(options.has('gemini')).toBe(false)
    expect(JSON.stringify([key, groups])).toBe(before)
  })
  it('checks message support, Claude-only groups and Gemini-only configurations', () => {
    expect(manualAgents(g(1, 'openai'))).not.toContain('claude')
    expect(manualAgents(g(1, 'openai', { allow_messages_dispatch: true }))).toContain('claude')
    expect(manualAgents(g(1, 'openai', { cross_protocol_conversion_enabled: true }))).toContain('claude')
    expect([...agentOptions([g(1, 'anthropic', { claude_code_only: true })]).keys()]).toEqual(['claude'])
    expect(agentOptions([g(1, 'gemini')]).has('hermes')).toBe(false)
    expect(protocols(g(1, 'typesafe'))).toEqual([])
    expect(protocols(g(1, 'composite'))).toEqual(['responses', 'chat', 'anthropic'])
    expect(keyRoutes({ group_id: null } as ApiKey, [g(1, 'openai')])).toEqual([])
  })
  it('matches the first compatible group per CC Switch client and excludes inactive groups', () => {
    const groups = [
      g(1, 'openai'), g(2, 'antigravity'), g(3, 'grok', { status: 'inactive' }), g(4, 'anthropic')
    ]
    const routes = ccSwitchRoutes(keyRoutes({ group_ids: [1, 2, 3, 4] } as ApiKey, groups))
    expect(routes.get('codex')).toEqual({ group: groups[0], apiFormat: 'openai_responses' })
    expect(routes.get('pi')).toEqual({ group: groups[0], apiFormat: 'openai_chat' })
    expect(routes.get('claude')).toEqual({ group: groups[1], apiFormat: 'anthropic' })
    expect(routes.get('gemini')).toEqual({ group: groups[1], apiFormat: 'gemini_native' })
    expect(routes.has('grokbuild')).toBe(false)
    expect(ccSwitchRoutes([g(1, 'openai')]).has('claude')).toBe(false)
    expect(ccSwitchRoutes([g(1, 'openai', { allow_messages_dispatch: true })]).has('claude')).toBe(true)
    expect(ccSwitchRoutes([g(2, 'gemini')]).has('hermes')).toBe(false)
    expect(ccSwitchRoutes([g(3, 'typesafe')]).size).toBe(0)
    expect([...ccSwitchRoutes([g(4, 'anthropic', { claude_code_only: true })]).keys()]).toEqual(['claude'])
  })
  it('keeps a compatible last app and ignores stale or unknown preferences', () => {
    rememberClient('ccs', 'claude')
    expect(initialCcApp('openai', ['codex'])).toBe('codex')
    expect(initialCcApp('openai', ['codex', 'claude'])).toBe('claude')
    localStorage.setItem('quick-connect.ccs', 'invalid-value')
    expect(initialCcApp('gemini', ['gemini'])).toBe('gemini')
  })
  it('preserves gateway prefixes and uses the native API version once', () => {
    const base = siteRoot('https://host.example/proxy/v1/v1/')
    expect(apiAddress(base, 'chat')).toBe('https://host.example/proxy/v1')
    expect(apiAddress(base, 'anthropic')).toBe('https://host.example/proxy')
    const alt = routeRoot(siteRoot('https://host.example/sub/v1beta/'), g(1, 'antigravity'))
    expect(apiAddress(alt, 'gemini')).toBe('https://host.example/sub/antigravity/v1beta')
  })
  it.each(['http://untrusted.example', 'data:text/plain,secret', 'https://user:pass@host.example', 'https://host.example/sk-secret', 'https://host.example/$x', ''])('does not generate a route for %s', value => {
    expect(siteRoot(value)).toBe('')
  })
  it.each(['', 'sk-***', 'sk-••••', 'sk-123...5678', 'a b', 'sk-x\nanything', 'abc"xyz', 'x&calc'])('rejects invalid or redacted key material (%s)', value => {
    expect(usableKey(value)).toBe(false)
  })
  it('disallows command characters in model suggestions', () => {
    expect(validModelId('org/model-2:free')).toBe(true)
    expect(validModelId('a"\nexport X=Y')).toBe(false)
  })
})
