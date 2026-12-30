const ENDPOINT_SUFFIX = {
  responses: '/v1',
  chat: '/v1',
  anthropic: '',
  gemini: '/v1beta',
} as const

const UNSAFE_TEXT = /[\p{Cc}\\]/u
const INVALID_BASE_URL = 'Magpie requires a public HTTPS API base URL without credentials, a query, or a fragment'
const MAX_PROVIDER_NAME_LENGTH = 80

export type MagpieImportProtocol = keyof typeof ENDPOINT_SUFFIX

export interface MagpieImportDeeplinkInput {
  baseUrl: string
  providerName: string
  apiKey?: string
  models?: string[]
  protocols: MagpieImportProtocol[]
  providerId?: string
}

function isPublicHostname(hostname: string, authority: string): boolean {
  if (hostname.startsWith('[')) {
    const [firstWord, secondWord] = hostname.slice(1, -1).split(':', 2)
    const first = Number.parseInt(firstWord, 16)
    const second = Number.parseInt(secondWord || '0', 16)

    // Require global unicast and exclude special-purpose ranges within it.
    return first >= 0x2000 && first <= 0x3fff &&
      !(first === 0x2001 && (second <= 0x1ff || second === 0xdb8)) &&
      first !== 0x2002 && first !== 0x3fff
  }

  if (/^\d+\.\d+\.\d+\.\d+$/.test(hostname)) {
    // URL canonicalizes legacy IPv4 syntax, which some clients interpret differently.
    if (authority.split(':', 1)[0] !== hostname) return false
    const [first, second, third] = hostname.split('.').map(Number)
    return first !== 0 && first !== 10 && first !== 127 && first < 224 &&
      !(first === 100 && second >= 64 && second <= 127) &&
      !(first === 169 && second === 254) &&
      !(first === 172 && second >= 16 && second <= 31) &&
      !(first === 192 && (second === 168 || (second === 0 && (third === 0 || third === 2)))) &&
      !(first === 198 && (second === 18 || second === 19 || (second === 51 && third === 100))) &&
      !(first === 203 && second === 0 && third === 113)
  }

  const domain = hostname.replace(/\.$/, '')
  const labels = domain.split('.')
  return domain.length <= 253 && labels.length >= 2 &&
    labels.every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label)) &&
    !/\.(?:localhost|local|internal|lan|home\.arpa)$/.test(domain)
}

function normalizeBaseUrl(baseUrl: string, apiKey: string): { origin: string; prefix: string } {
  if (typeof baseUrl !== 'string' || UNSAFE_TEXT.test(baseUrl)) {
    throw new Error(INVALID_BASE_URL)
  }

  const candidate = baseUrl.trim()
  const match = /^https:\/\/([^/@%?#\s]+)(\/[^?#\s]*)?$/iu.exec(candidate)
  if (!match) throw new Error(INVALID_BASE_URL)

  const [, authority, rawPath = ''] = match
  let url: URL
  let segments: string[]
  try {
    url = new URL(candidate)
    // Inspect the original path because URL removes even percent-encoded dot segments.
    const path = rawPath.replace(/\/+$/, '').slice(1)
    segments = path ? path.split('/').map((segment) => decodeURIComponent(segment)) : []
  } catch {
    throw new Error(INVALID_BASE_URL)
  }

  if (!isPublicHostname(url.hostname, authority) || segments.some((segment) =>
    !/^[\p{L}\p{M}\p{N}._~-]+$/u.test(segment) ||
    segment === '.' || segment === '..' ||
    (apiKey !== '' && segment === apiKey) ||
    /^(?:sk[-_]|AIza|eyJ[\w-]+\.[\w-]+\.[\w-]+$)/i.test(segment)
  )) {
    throw new Error(INVALID_BASE_URL)
  }

  if (segments.slice(0, -1).some((segment) =>
    /^(?:key|api[-_]?key|(?:access[-_]?)?token|bearer|authorization|credentials?|secret)$/i.test(segment)
  )) {
    throw new Error(INVALID_BASE_URL)
  }

  const path = segments.length > 0 ? `/${segments.map((segment) => encodeURIComponent(segment)).join('/')}` : ''
  if (/\/(?:v1|v1beta)\/(?:chat\/completions|responses|messages(?:\/count_tokens)?|models(?:\/[^/]+)?)$/i.test(path)) {
    throw new Error('Magpie requires an API base URL instead of a resource URL')
  }

  return {
    origin: url.origin,
    prefix: path.replace(/(?:\/(?:v1beta|v1))+$/i, ''),
  }
}

function buildImportParams(input: MagpieImportDeeplinkInput, includeKey: boolean): URLSearchParams {
  const apiKey = typeof input.apiKey === 'string' ? input.apiKey.trim() : ''
  const { origin, prefix } = normalizeBaseUrl(input.baseUrl, apiKey)

  if (typeof input.providerName !== 'string' || UNSAFE_TEXT.test(input.providerName) || !input.providerName.trim()) {
    throw new Error('Magpie requires a valid provider name')
  }
  const name = Array.from(input.providerName.trim()).slice(0, MAX_PROVIDER_NAME_LENGTH).join('')
  const params = new URLSearchParams({ name })

  if (input.providerId !== undefined) {
    const id = typeof input.providerId === 'string' ? input.providerId.trim().toLowerCase().replace(/_/g, '-') : ''
    if (!/^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/.test(id)) {
      throw new Error('Magpie requires a valid provider ID')
    }
    params.set('id', id)
  }

  if (!Array.isArray(input.protocols) || input.protocols.length === 0) {
    throw new Error('Magpie requires at least one supported protocol')
  }
  for (const protocol of input.protocols) {
    if (!Object.prototype.hasOwnProperty.call(ENDPOINT_SUFFIX, protocol)) {
      throw new Error('Magpie received an unsupported protocol')
    }
    if (/\/antigravity$/i.test(prefix) && (protocol === 'responses' || protocol === 'chat')) {
      throw new Error('Antigravity supports only Anthropic and Gemini endpoints')
    }
    params.set(protocol, `${origin}${prefix}${ENDPOINT_SUFFIX[protocol]}`)
  }

  if (input.models !== undefined) {
    if (!Array.isArray(input.models)) throw new Error('Magpie requires a list of model IDs')
    const models = new Set<string>()
    for (const model of input.models) {
      if (typeof model !== 'string' || UNSAFE_TEXT.test(model) || model.includes(',')) {
        throw new Error('Magpie received an invalid model ID')
      }
      const id = model.trim()
      if (id) models.add(id)
    }
    if (models.size > 0) params.set('models', [...models].join(','))
  }

  if (includeKey && input.apiKey !== undefined) {
    if (typeof input.apiKey !== 'string' || UNSAFE_TEXT.test(input.apiKey) || /\s/u.test(apiKey)) {
      throw new Error('Magpie received an invalid API key')
    }
    if (apiKey) params.set('key', apiKey)
  }

  return params
}

export function buildMagpieImportDeeplink(input: MagpieImportDeeplinkInput): string {
  return `magpie://import?${buildImportParams(input, true).toString()}`
}

export function buildMagpieWebImport(input: MagpieImportDeeplinkInput): string {
  return `https://usemagpie.ai/import#${buildImportParams(input, false).toString()}`
}
