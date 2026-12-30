const modelApis = {
  responses: 'openai-responses',
  chat: 'openai-completions',
  anthropic: 'anthropic-messages',
  gemini: 'google-generative-ai',
} as const

const hermesTransports = {
  responses: 'codex_responses',
  chat: 'chat_completions',
  anthropic: 'anthropic_messages',
  gemini: null,
} as const

type ExtraAgent = 'openclaw' | 'hermes' | 'pi'
type Protocol = keyof typeof modelApis

interface ExtraAgentSetupInput {
  agent: ExtraAgent
  baseUrl: string
  protocol: Protocol
  model: string
  windows: boolean
}

const apiKeyEnv = 'SUB2API_API_KEY'

export function supportsExtraAgent(agent: ExtraAgent, protocol: Protocol): boolean {
  return agent !== 'hermes' || hermesTransports[protocol] !== null
}

function providerBaseUrl(baseUrl: string, protocol: Protocol): string {
  const value = baseUrl.trim()
  if (!/^https:\/\/[^/]/i.test(value) || /[\s\\?#]/u.test(value)) return ''

  let url: URL
  try {
    url = new URL(value)
  } catch {
    return ''
  }
  if (url.username || url.password) return ''

  // Only remove terminal protocol-version segments. Keep the gateway's path prefix.
  const prefix = url.pathname.replace(/(?:\/+v1(?:beta)?)+\/*$/i, '').replace(/\/+$/, '')
  const root = url.origin + prefix

  // The Anthropic SDK appends /v1/messages itself.
  if (protocol === 'anthropic') return root
  return root + (protocol === 'gemini' ? '/v1beta' : '/v1')
}

function quoteYaml(value: string): string {
  // Escape YAML 1.1 line separators and control characters that JSON permits unescaped.
  return JSON.stringify(value).replace(/[\u007f-\u009f\u2028\u2029]/gu,
    (char) => '\\u' + char.charCodeAt(0).toString(16).padStart(4, '0'))
}

/** Configuration fragments to merge into the named files before selecting the new provider. */
export function extraAgentSetup(input: ExtraAgentSetupInput): { path: string, content: string }[] {
  const { agent, protocol, windows } = input
  if (!supportsExtraAgent(agent, protocol)) return []

  const baseUrl = providerBaseUrl(input.baseUrl, protocol)
  let model = input.model.trim()
  // These strings may be interpreted as local environment references by the clients.
  if (!baseUrl || !model || baseUrl.includes('${') || model.includes('${')) return []

  if (protocol === 'gemini') {
    // Gemini puts the model ID in the request path.
    model = model.replace(/^models\//, '')
    if (!/^[a-z0-9][a-z0-9._-]*$/i.test(model)) return []
  }

  const providerId = 'sub2api-' + protocol
  if (agent === 'hermes') {
    const content = [
      'providers:',
      `  ${providerId}:`,
      `    api: ${quoteYaml(baseUrl)}`,
      `    key_env: ${apiKeyEnv}`,
      `    transport: ${hermesTransports[protocol]}`,
      `    default_model: ${quoteYaml(model)}`,
    ].join('\n')
    return [{
      path: windows ? '%LOCALAPPDATA%\\hermes\\config.yaml' : '~/.hermes/config.yaml',
      content,
    }]
  }

  const providers = {
    [providerId]: {
      baseUrl,
      api: modelApis[protocol],
      apiKey: agent === 'openclaw' ? '${' + apiKeyEnv + '}' : '$' + apiKeyEnv,
      models: [{ id: model, name: model }],
    },
  }

  if (agent === 'openclaw') {
    return [{
      path: windows ? '%USERPROFILE%\\.openclaw\\openclaw.json' : '~/.openclaw/openclaw.json',
      content: JSON.stringify({ models: { providers } }, null, 2),
    }]
  }

  return [{
    path: windows ? '%USERPROFILE%\\.pi\\agent\\models.json' : '~/.pi/agent/models.json',
    content: JSON.stringify({ providers }, null, 2),
  }]
}
