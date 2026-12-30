import { describe, expect, it } from 'vitest'
import { extraAgentSetup, supportsExtraAgent } from '../extraAgentSetup'

const baseUrl = 'https://example.test:8443/tenant/gateway/v1/'
const model = 'gpt-example'
const supported = [
  ['openclaw', 'responses', 'openai-responses', '/v1'],
  ['openclaw', 'chat', 'openai-completions', '/v1'],
  ['openclaw', 'anthropic', 'anthropic-messages', ''],
  ['openclaw', 'gemini', 'google-generative-ai', '/v1beta'],
  ['pi', 'responses', 'openai-responses', '/v1'],
  ['pi', 'chat', 'openai-completions', '/v1'],
  ['pi', 'anthropic', 'anthropic-messages', ''],
  ['pi', 'gemini', 'google-generative-ai', '/v1beta'],
] as const

describe('extraAgentSetup', () => {
  it.each(supported)('configures %s for %s', (agent, protocol, api, suffix) => {
    expect(supportsExtraAgent(agent, protocol)).toBe(true)
    const [fragment] = extraAgentSetup({ agent, baseUrl, protocol, model, windows: false })
    const providers = {
      ['sub2api-' + protocol]: {
        api,
        baseUrl: 'https://example.test:8443/tenant/gateway' + suffix,
        apiKey: agent === 'openclaw' ? '${SUB2API_API_KEY}' : '$SUB2API_API_KEY',
        models: [{ id: model, name: model }],
      },
    }
    const config = agent === 'openclaw' ? { models: { providers } } : { providers }
    expect(JSON.parse(fragment.content)).toEqual(config)
  })

  it.each([
    ['responses', 'codex_responses', '/v1'],
    ['chat', 'chat_completions', '/v1'],
    ['anthropic', 'anthropic_messages', ''],
  ] as const)('configures Hermes for %s', (protocol, transport, suffix) => {
    expect(supportsExtraAgent('hermes', protocol)).toBe(true)
    const [fragment] = extraAgentSetup({ agent: 'hermes', baseUrl, protocol, model, windows: false })
    expect(fragment.content).toBe([
      'providers:',
      `  sub2api-${protocol}:`,
      `    api: "https://example.test:8443/tenant/gateway${suffix}"`,
      '    key_env: SUB2API_API_KEY',
      `    transport: ${transport}`,
      '    default_model: "gpt-example"',
    ].join('\n'))
  })

  it('omits native Gemini for Hermes', () => {
    expect(supportsExtraAgent('hermes', 'gemini')).toBe(false)
    expect(extraAgentSetup({ agent: 'hermes', baseUrl, protocol: 'gemini', model, windows: false })).toEqual([])
  })

  it.each([
    ['openclaw', '~/.openclaw/openclaw.json', '%USERPROFILE%\\.openclaw\\openclaw.json'],
    ['hermes', '~/.hermes/config.yaml', '%LOCALAPPDATA%\\hermes\\config.yaml'],
    ['pi', '~/.pi/agent/models.json', '%USERPROFILE%\\.pi\\agent\\models.json'],
  ] as const)('uses only the default config path for %s', (agent, unixPath, windowsPath) => {
    const input = { agent, baseUrl, protocol: 'chat', model } as const
    expect(extraAgentSetup({ ...input, windows: false }).map(({ path }) => path)).toEqual([unixPath])
    expect(extraAgentSetup({ ...input, windows: true }).map(({ path }) => path)).toEqual([windowsPath])
  })

  it.each([
    ['https://example.test', 'https://example.test/v1'],
    ['https://example.test/v1/v1///', 'https://example.test/v1'],
    ['https://example.test/tenant/v1beta/v1/', 'https://example.test/tenant/v1'],
    ['https://example.test/v1x/ténant/', 'https://example.test/v1x/t%C3%A9nant/v1'],
  ])('normalizes %s as a Chat Completions base URL', (url, expected) => {
    const [fragment] = extraAgentSetup({ agent: 'pi', baseUrl: url, protocol: 'chat', model, windows: false })
    expect(JSON.parse(fragment.content).providers['sub2api-chat'].baseUrl).toBe(expected)
  })

  it.each(['openclaw', 'pi'] as const)('keeps the Gemini base version and normalizes the model resource for %s', (agent) => {
    const [fragment] = extraAgentSetup({
      agent,
      baseUrl: 'https://example.test/antigravity/v1beta/',
      protocol: 'gemini',
      model: 'models/gemini-example',
      windows: false,
    })
    const config = JSON.parse(fragment.content)
    const provider = (agent === 'openclaw' ? config.models : config).providers['sub2api-gemini']
    expect(provider.baseUrl).toBe('https://example.test/antigravity/v1beta')
    expect(provider.models[0].id).toBe('gemini-example')
  })

  it.each([
    'http://example.test',
    'https:/example.test',
    'https:///example.test',
    'https://example.test:bogus',
    '//example.test',
    'javascript:alert(1)',
    'https://user:password@example.test/gateway',
    'https://example.test?api_key=secret',
    'https://example.test#secret',
    'https://example.test\\@other.test',
    'https://exam\tple.test',
  ])('rejects an unsafe or ambiguous URL %s', (url) => {
    expect(extraAgentSetup({ agent: 'pi', baseUrl: url, protocol: 'chat', model, windows: false })).toEqual([])
  })

  it('quotes model IDs as data in JSON and YAML', () => {
    const special = '*模型: #"\\\nnew-key: [true]\u2028; $(command)'
    const input = { baseUrl, protocol: 'chat', model: special, windows: false } as const
    const [pi] = extraAgentSetup({ ...input, agent: 'pi' })
    const [hermes] = extraAgentSetup({ ...input, agent: 'hermes' })
    expect(JSON.parse(pi.content).providers['sub2api-chat'].models[0].id).toBe(special)
    expect(hermes.content.split('\n')).toHaveLength(6)
    expect(hermes.content).toContain('\\u2028')
    const yamlModel = hermes.content.split('default_model: ')[1]
    expect(JSON.parse(yamlModel)).toBe(special)
  })

  it.each([
    ['chat', '  '],
    ['chat', '${HOME}'],
    ['gemini', '../other-model'],
    ['gemini', 'gemini?key=other'],
  ] as const)('rejects an invalid %s model ID %j', (protocol, id) => {
    expect(extraAgentSetup({ agent: 'openclaw', baseUrl, protocol, model: id, windows: false })).toEqual([])
  })
})
