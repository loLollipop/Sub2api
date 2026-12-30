import { describe, expect, it } from 'vitest'
import {
  buildMagpieImportDeeplink,
  buildMagpieWebImport,
  type MagpieImportDeeplinkInput,
  type MagpieImportProtocol,
} from '../magpieImport'

const defaultInput: MagpieImportDeeplinkInput = {
  baseUrl: 'https://relay.example.test',
  providerName: '测试网关 & Co.',
  protocols: ['chat'],
}

function desktopParams(input: MagpieImportDeeplinkInput): URLSearchParams {
  return new URL(buildMagpieImportDeeplink(input)).searchParams
}

describe('buildMagpieImportDeeplink', () => {
  it('encodes the site name, selected models and key without introducing new parameters', () => {
    const input: MagpieImportDeeplinkInput = {
      ...defaultInput,
      providerId: ' Relay_123 ',
      apiKey: ' sk-example+&chat=forged#key ',
      models: [' vendor/model+1 ', 'model&new=2', 'vendor/model+1', '  '],
    }
    const url = new URL(buildMagpieImportDeeplink(input))

    expect(url.protocol).toBe('magpie:')
    expect(url.hostname).toBe('import')
    expect(url.hash).toBe('')
    expect(Object.fromEntries(url.searchParams)).toEqual({
      name: '测试网关 & Co.',
      id: 'relay-123',
      chat: 'https://relay.example.test/v1',
      models: 'vendor/model+1,model&new=2',
      key: 'sk-example+&chat=forged#key',
    })
  })

  it.each([
    ['https://relay.example.test', 'https://relay.example.test'],
    ['https://relay.example.test/v1/', 'https://relay.example.test'],
    ['https://relay.example.test/v1beta', 'https://relay.example.test'],
    ['https://relay.example.test:9443/proxy/tenant/v1/v1beta///', 'https://relay.example.test:9443/proxy/tenant'],
    ['https://relay.example.test/proxy/v10', 'https://relay.example.test/proxy/v10'],
    ['https://relay.example.test/proxy/tenant%2D2/%76%31', 'https://relay.example.test/proxy/tenant-2'],
  ])('derives protocol endpoints from %s', (baseUrl, root) => {
    expect(Object.fromEntries(desktopParams({
      ...defaultInput,
      baseUrl,
      protocols: ['responses', 'chat', 'anthropic', 'gemini', 'chat'],
    }))).toEqual({
      name: defaultInput.providerName,
      chat: `${root}/v1`,
      responses: `${root}/v1`,
      anthropic: root,
      gemini: `${root}/v1beta`,
    })
  })

  it('preserves the Antigravity prefix for its native protocols', () => {
    expect(Object.fromEntries(desktopParams({
      ...defaultInput,
      baseUrl: 'https://relay.example.test/prefix/antigravity/v1beta/',
      protocols: ['gemini', 'anthropic'],
    }))).toEqual({
      name: defaultInput.providerName,
      anthropic: 'https://relay.example.test/prefix/antigravity',
      gemini: 'https://relay.example.test/prefix/antigravity/v1beta',
    })
  })

  it('limits the name to 80 Unicode characters and omits blank optional values', () => {
    const name = '站'.repeat(79) + '🕊'
    expect(Object.fromEntries(desktopParams({
      ...defaultInput,
      providerName: ` ${name}外 `,
      protocols: ['gemini'],
      apiKey: '  ',
      models: [],
    }))).toEqual({
      name,
      gemini: 'https://relay.example.test/v1beta',
    })
  })

  it.each([
    'http://relay.example.test',
    'http://localhost:4317/v1',
    'javascript:alert(1)',
    'file:///v1',
    '//relay.example.test/v1',
    'https:///relay.example.test/v1',
    'https://user:fake-secret@relay.example.test/v1',
    'https://@relay.example.test/v1',
    'https://relay.example.test/v1?',
    'https://relay.example.test/v1#',
    'https://relay.example.test/v1?key=fake-secret',
    'https://relay.example.test/v1#fake-secret',
    'https://relay.example.test/v1\r\n',
    'https://relay.example.test\\v1',
    'https://relay.example.test/forward/../v1',
    'https://relay.example.test/%2e%2e/v1',
    'https://relay.example.test/forward//other/v1',
    'https://relay.example.test/forward%2Fother/v1',
    'https://relay.example.test/%2561/v1',
    'https://relay.example.test/%zz/v1',
    'https://relay.example.test/%00/v1',
    'https://relay.example.test/%40user/v1',
    'https://relay.example.test/forward/fake-secret%3Avalue/v1',
    'https://relay.example.test/forward/api_key=fake-secret/v1',
    'https://relay.example.test/forward/secret/fake-value/v1',
    'https://relay.example.test/forward/%73%6B-fake-secret/v1',
    'https://relay.example.test/forward/fake-custom-key/v1',
    'https://relay.example.test/forward/v1/chat/completions',
    'https://localhost/v1',
    'https://machine.local./v1',
    'https://metadata.google.internal/v1',
    'https://127.0.0.1/v1',
    'https://0x7f000001/v1',
    'https://0x08080808/v1',
    'https://%38.8.8.8/v1',
    'https://100.64.0.1/v1',
    'https://169.254.169.254/v1',
    'https://192.168.1.2/v1',
    'https://[::1]/v1',
    'https://[fe80::1]/v1',
    'https://[::ffff:169.254.169.254]/v1',
    'https://[64:ff9b::169.254.169.254]/v1',
  ])('rejects unsafe base URL %s without exposing input in the error', (baseUrl) => {
    expect(() => buildMagpieImportDeeplink({
      ...defaultInput, baseUrl, apiKey: 'fake-custom-key',
    })).toThrow(/^Magpie requires (?:a public HTTPS API base URL without credentials, a query, or a fragment|an API base URL instead of a resource URL)$/)
  })

  it.each(['https://8.8.8.8', 'https://[2606:4700::1111]:8443'])(
    'accepts canonical public IP address %s over HTTPS',
    (baseUrl) => {
      expect(desktopParams({ ...defaultInput, baseUrl }).get('chat')).toBe(`${baseUrl}/v1`)
    },
  )

  it('rejects missing and unknown protocols and the OpenAI protocols on Antigravity', () => {
    expect(() => desktopParams({ ...defaultInput, protocols: [] })).toThrow('at least one supported protocol')
    const unknown = '__proto__' as MagpieImportProtocol
    expect(() => desktopParams({ ...defaultInput, protocols: ['chat', unknown] })).toThrow('unsupported protocol')
    expect(() => desktopParams({
      ...defaultInput,
      baseUrl: 'https://relay.example.test/antigravity/v1',
      protocols: ['responses'],
    })).toThrow('Antigravity supports only Anthropic and Gemini endpoints')
  })

  it('rejects invalid names, IDs, model delimiters and credentials with input-free errors', () => {
    expect(() => desktopParams({ ...defaultInput, providerName: ' \r\n ' })).toThrow('valid provider name')
    expect(() => desktopParams({ ...defaultInput, providerId: 'relay&key=forged' })).toThrow('valid provider ID')
    expect(() => desktopParams({ ...defaultInput, models: ['model,unintended'] })).toThrow('invalid model ID')
    expect(() => desktopParams({ ...defaultInput, apiKey: 'fake\r\nsecret' })).toThrow('invalid API key')
  })
})

describe('buildMagpieWebImport', () => {
  it('places all shared parameters in the fragment and omits the key', () => {
    const input: MagpieImportDeeplinkInput = {
      ...defaultInput,
      baseUrl: 'https://relay.example.test/prefix/v1beta',
      apiKey: 'sk-web-test-must-not-appear',
      models: ['gemini/preview'],
      protocols: ['gemini'],
    }
    const link = buildMagpieWebImport(input)
    const url = new URL(link)

    expect(url.origin + url.pathname).toBe('https://usemagpie.ai/import')
    expect(url.search).toBe('')
    expect(link).not.toContain(input.apiKey)
    expect(Object.fromEntries(new URLSearchParams(url.hash.slice(1)))).toEqual({
      name: defaultInput.providerName,
      gemini: 'https://relay.example.test/prefix/v1beta',
      models: 'gemini/preview',
    })
  })

  it('rejects a supplied key embedded in the base path', () => {
    expect(() => buildMagpieWebImport({
      ...defaultInput,
      baseUrl: 'https://relay.example.test/custom/path-secret-example/v1',
      apiKey: 'path-secret-example',
    })).toThrow('without credentials')
  })
})
