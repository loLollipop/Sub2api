<template>
  <CcSwitchConnect
    v-if="mode === 'ccs' && canCcSwitch && ready"
    :api-key="row.key"
    :base-url="ccsBase"
    :routes="ccsRoutes"
    :site-name="siteName"
    @back="back"
    @close="emit('close')"
  />
  <UseKeyModal
    v-else-if="mode === 'manual' && selected && !isExtra(selected) && route && ready"
    :show="true"
    :api-key="row.key"
    :base-url="root"
    :platform="route.group.platform"
    :initial-client="selected"
    :models="models"
    :models-loading="loading"
    @back="back"
    @close="emit('close')"
  />
  <BaseDialog v-else :show="true" :title="title" width="wide" panel-class="quick-panel" @close="emit('close')">
    <div class="quick">
      <div class="identity">
        <Icon name="key" size="sm" class="text-primary-600 dark:text-primary-400" />
        <strong class="truncate">{{ row.name }}</strong>
        <span class="badge badge-gray ml-auto max-w-[52%] truncate">{{ groupName }}</span>
      </div>

      <p v-if="!ready" role="alert" class="notice">{{ t('keys.quick.unavailable') }}</p>
      <p v-else-if="!primary" class="notice">{{ t('keys.useKeyModal.noGroupDescription') }}</p>

      <template v-if="mode === 'home'">
        <section v-if="ready && (canMagpie || canCcSwitch)">
          <h4>{{ t('keys.quick.import') }}</h4>
          <div class="grid gap-3" :class="canMagpie && canCcSwitch && 'sm:grid-cols-2'">
            <button v-if="canCcSwitch" type="button" data-testid="quick-ccswitch" class="choice tool" @click="mode = 'ccs'">
              <span class="brand"><QuickAgentIcon icon-key="ccswitch" size="lg" /></span>
              <span><strong>CC Switch</strong><small>{{ t('keys.quick.ccHint') }}</small></span>
              <Icon name="chevronRight" size="sm" class="arrow" />
            </button>
            <button v-if="canMagpie" type="button" data-testid="quick-magpie" class="choice tool" @click="launchMagpie(true)">
              <span class="brand"><QuickAgentIcon icon-key="magpie" size="lg" /></span>
              <span><strong>Magpie</strong><small>{{ t('keys.quick.magpieHint') }}</small></span>
              <Icon name="chevronRight" size="sm" class="arrow" />
            </button>
          </div>
          <p v-if="magpieState" class="mt-2 text-xs leading-5" role="status">
            {{ t(magpieState === 'error' ? 'keys.quick.importFailed' : 'keys.quick.confirmClient') }}
            <a class="link" href="https://usemagpie.ai/#get" target="_blank" rel="noreferrer noopener">{{ t('keys.quick.download', { name: 'Magpie' }) }}</a>
          </p>
        </section>

        <section v-if="ready && agents.length">
          <h4>{{ t('keys.quick.manual') }}
            <button v-if="others.length" type="button" data-testid="more-agents" class="link ml-auto inline-flex items-center gap-1" :aria-expanded="expanded" @click="expanded = !expanded">
              {{ t(expanded ? 'keys.quick.less' : 'keys.quick.more') }} <Icon name="chevronDown" size="xs" :class="expanded && 'rotate-180'" />
            </button>
          </h4>
          <div class="grid gap-2" :class="agentGrid">
            <button v-for="agent in visibleAgents" :key="agent" type="button" class="choice agent" :data-testid="'setup-' + agent" @click="openAgent(agent)">
              <QuickAgentIcon :icon-key="agent" :platform="agent === 'gemini' || agent === 'grok' ? agent : undefined" />
              <span>{{ labels[agent] }}</span>
              <span v-if="agent === recent" class="recent">{{ t('keys.quick.recent') }}</span>
            </button>
          </div>
        </section>

        <section class="connector">
          <div v-if="address" class="field">
            <span>{{ t('keys.quick.address') }}</span><code class="truncate" :title="address">{{ address }}</code>
            <button type="button" class="copy" data-testid="copy-address" :aria-label="t('keys.quick.copyAddress')" @click="copyToClipboard(address)"><Icon name="copy" size="sm" />{{ t('keys.useKeyModal.copy') }}</button>
          </div>
          <div class="field">
            <span>API Key</span><code class="truncate">{{ maskApiKey(row.key) }}</code>
            <button type="button" class="copy" data-testid="copy-secret" :disabled="!usableKey(row.key)" :aria-label="t('keys.copyToClipboard')" @click="copyToClipboard(row.key)"><Icon name="copy" size="sm" />{{ t('keys.useKeyModal.copy') }}</button>
          </div>
        </section>

        <div class="flex flex-wrap items-center justify-between gap-3">
          <button v-if="ready && agents.length" type="button" class="link inline-flex items-center gap-1.5" data-testid="setup-ai" @click="mode = 'ai'">
            <Icon name="sparkles" size="sm" />{{ t('keys.quick.ai') }}
          </button>
          <button v-if="ready && canMagpie" type="button" class="secondary inline-flex items-center gap-1" data-testid="advanced" :aria-expanded="advanced" @click="advanced = !advanced">
            {{ t('keys.quick.advanced') }} <Icon name="chevronDown" size="xs" :class="advanced && 'rotate-180'" />
          </button>
        </div>
        <div v-if="advanced && canMagpie && ready" class="connector space-y-3">
          <label class="block">{{ t('keys.quick.protocol') }}
            <select v-model="protocol" class="input mt-2" data-testid="protocol">
              <option v-for="item in supported" :key="item" :value="item">{{ protocolLabel[item] }}</option>
            </select>
          </label>
          <button type="button" class="link" data-testid="no-key" @click="launchMagpie(false)">{{ t('keys.quick.noKey') }}</button>
        </div>
      </template>

      <template v-else-if="mode === 'ai' && ready">
        <label>{{ t('keys.quick.target') }}
          <select v-model="aiAgent" class="input mt-2">
            <option v-for="agent in agents" :key="agent" :value="agent">{{ labels[agent] }}</option>
          </select>
        </label>
        <div class="connector text-sm leading-6" data-testid="ai-text">{{ prompt }}</div>
        <p class="secondary">{{ t('keys.quick.safe') }}</p>
        <button type="button" class="btn btn-primary" data-testid="copy-ai" @click="copyToClipboard(prompt)">{{ t('keys.quick.copyPrompt') }}</button>
      </template>

      <template v-else-if="mode === 'manual' && selected && isExtra(selected) && ready">
        <div class="grid gap-3 sm:grid-cols-2">
          <label>{{ t('keys.ccsImport.model') }}
            <input v-model.trim="model" class="input mt-1" list="quick-models" :placeholder="t('keys.ccsImport.modelPlaceholder')" :disabled="loading" data-testid="manual-model" />
            <datalist id="quick-models"><option v-for="id in models" :key="id" :value="id" /></datalist>
          </label>
          <label>{{ t('keys.quick.system') }}
            <select v-model="os" class="input mt-1"><option value="windows">Windows</option><option value="unix">macOS / Linux</option></select>
          </label>
        </div>
        <p class="secondary">{{ t(loading ? 'keys.ccsImport.modelLoading' : models.length ? 'keys.quick.liveModels' : 'keys.quick.noModels') }}</p>
        <p v-if="model && !validModelId(model)" class="notice">{{ t('keys.quick.invalidModel') }}</p>
        <p v-else-if="!loading && model && !files.length" class="notice">{{ t('keys.quick.importFailed') }}</p>
        <p v-if="files.length" class="text-xs leading-5">{{ t('keys.quick.merge') }}</p>
        <section v-for="file in files" :key="file.path" class="min-w-0 overflow-hidden rounded-xl bg-gray-900 text-white">
          <header class="flex items-center justify-between gap-2 bg-gray-800 px-4 py-2 text-xs">
            <code class="truncate">{{ file.path }}</code>
            <button type="button" class="shrink-0 rounded-md bg-gray-700 px-2 py-1" @click="copyToClipboard(file.content)">{{ t('keys.useKeyModal.copy') }}</button>
          </header>
          <pre class="overflow-x-auto p-4 text-xs leading-5">{{ file.content }}</pre>
        </section>
        <button type="button" class="link text-left" @click="copyToClipboard(row.key)">{{ t('keys.copyToClipboard') }} · {{ maskApiKey(row.key) }}</button>
      </template>
      <button v-if="mode !== 'home'" type="button" class="secondary inline-flex items-center gap-1" data-testid="back" @click="back"><Icon name="arrowLeft" size="sm" />{{ t('keys.quick.back') }}</button>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import CcSwitchConnect from './CcSwitchConnect.vue'
import UseKeyModal from './UseKeyModal.vue'
import QuickAgentIcon from './QuickAgentIcon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { maskApiKey } from '@/utils/maskApiKey'
import { fetchCcSwitchModels } from '@/utils/ccswitchImport'
import { buildMagpieImportDeeplink } from '@/utils/magpieImport'
import { extraAgentSetup } from '@/utils/extraAgentSetup'
import {
  agentOptions, apiAddress, ccSwitchRoutes, isExtra, isWindowsClient, keyRoutes, labels, lastClient,
  protocols, rememberClient, routeRoot, siteRoot, usableKey, validModelId, type Agent, type Protocol
} from '@/utils/quickConnect'
import type { ApiKey, Group } from '@/types'

const props = defineProps<{
  row: ApiKey
  groups: Group[]
  baseUrl: string
  siteName: string
  hideCcSwitch: boolean
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const mode = ref<'home' | 'ccs' | 'manual' | 'ai'>('home')
const selected = ref<Agent>()
const expanded = ref(false)
const advanced = ref(false)
const routes = computed(() => keyRoutes(props.row, props.groups))
const primary = computed(() => routes.value[0])
const groupName = computed(() => {
  const extra = routes.value.length - 1
  return primary.value ? primary.value.name + (extra ? ' +' + extra : '') : t('keys.useKeyModal.noGroupTitle')
})
const root = computed(() => siteRoot(props.baseUrl || window.location.origin))
const ready = computed(() => !!root.value && usableKey(props.row.key) && props.row.status === 'active')
const ccsRoutes = computed(() => ccSwitchRoutes(routes.value))
const canCcSwitch = computed(() => !props.hideCcSwitch && ccsRoutes.value.size > 0)
const ccsBase = computed(() => {
  // Preserve query-based gateway selection after normalizing the API version.
  return root.value + new URL(props.baseUrl || window.location.origin).search
})
const protocolLabel = { responses: 'OpenAI Responses', chat: 'Chat Completions', anthropic: 'Anthropic Messages', gemini: 'Gemini' }
const supported = computed(() => [...new Set(routes.value.flatMap(protocols))])
const protocol = ref<Protocol>(supported.value[0] || 'chat')
const activeRoute = computed(() => routes.value.find(g => protocols(g).includes(protocol.value)) || primary.value)
const address = computed(() => root.value ? apiAddress(routeRoot(root.value, activeRoute.value), protocol.value) : '')
const options = computed(() => agentOptions(routes.value))
const agents = computed(() => [...options.value.keys()])
const recent = ref(lastClient('direct'))
const main = computed(() => {
  const list = agents.value.filter(id => !isExtra(id) || id === recent.value)
  // Keep the last compatible choice first, then the native clients in routing order.
  const rank = (id: Agent) => id === recent.value ? -1 : id === 'opencode' ? 1 : 0
  return list.sort((a, b) => rank(a) - rank(b))
})
const others = computed(() => agents.value.filter(id => !main.value.includes(id)))
const visibleAgents = computed(() => expanded.value ? [...main.value, ...others.value] : main.value)
const agentGrid = computed(() => {
  const count = visibleAgents.value.length
  if (count === 1) return 'grid-cols-1'
  if (count === 2 || count === 4) return 'grid-cols-2'
  return 'grid-cols-2 sm:grid-cols-3'
})
const route = computed(() => selected.value && options.value.get(selected.value))
const title = computed(() => {
  if (mode.value === 'ai') return t('keys.quick.ai')
  return selected.value ? labels[selected.value] : t('keys.quick.title')
})
const aiAgent = ref<Agent>(agents.value.find(id => id === recent.value) || agents.value[0] || 'codex')
const os = ref(isWindowsClient() ? 'windows' : 'unix')
// Do not include the key, custom URL, user-provided names, or model text in a prompt.
const prompt = computed(() => t('keys.quick.prompt', {
  agent: labels[aiAgent.value],
  system: os.value === 'windows' ? 'Windows' : 'macOS / Linux',
  protocol: protocolLabel[options.value.get(aiAgent.value)?.protocol || 'chat']
}))

const magpieGroup = computed(() => routes.value.find(group => !group.claude_code_only && protocols(group).length))
const canMagpie = computed(() => !!magpieGroup.value)
const magpieState = ref<'opened' | 'error'>()
function launchMagpie(withKey: boolean) {
  if (!ready.value || !canMagpie.value) return
  try {
    const baseUrl = routeRoot(root.value, magpieGroup.value)
    const sameRoot = routes.value.filter(group => !group.claude_code_only && routeRoot(root.value, group) === baseUrl)
    const link = buildMagpieImportDeeplink({
      baseUrl, providerName: props.siteName.trim() || 'Sub2API',
      protocols: [...new Set(sameRoot.flatMap(protocols))],
      ...(withKey ? { apiKey: props.row.key } : {})
    })
    window.open(link, '_self')
    magpieState.value = 'opened'
  } catch {
    magpieState.value = 'error'
  }
}

const loading = ref(false)
const models = ref<string[]>([])
const model = ref('')
let request: AbortController | undefined
function back() {
  request?.abort()
  request = undefined
  selected.value = undefined
  model.value = ''
  models.value = []
  loading.value = false
  magpieState.value = undefined
  mode.value = 'home'
}
watch(() => [props.row.id, props.row.key, props.baseUrl, props.row.status, props.hideCcSwitch,
  ...routes.value.map(g => [g.id, g.platform, g.claude_code_only, ...protocols(g)].join(':'))], back)
watch(agents, list => {
  if (list.length && !list.includes(aiAgent.value)) aiAgent.value = list[0]
  if (selected.value && !list.includes(selected.value)) back()
})
watch(supported, list => {
  if (!list.includes(protocol.value)) protocol.value = list[0] || 'chat'
})
onBeforeUnmount(() => request?.abort())

async function openAgent(id: Agent) {
  if (!ready.value || !options.value.has(id)) return
  selected.value = id
  aiAgent.value = id
  recent.value = id
  rememberClient('direct', id)
  mode.value = 'manual'
  if (id === 'typesafe') return
  const ctrl = new AbortController()
  request = ctrl
  loading.value = true
  const timeout = window.setTimeout(() => ctrl.abort(), 8000)
  try {
    const values = await fetchCcSwitchModels(routeRoot(root.value, route.value?.group), props.row.key, ctrl.signal)
    if (ctrl.signal.aborted || request !== ctrl) return
    models.value = values.filter(validModelId)
    model.value = models.value[0] || ''
  } catch {
    // Keep manual configuration available when the gateway has no model listing.
  } finally {
    window.clearTimeout(timeout)
    if (request === ctrl) loading.value = false
  }
}
const files = computed(() => {
  const id = selected.value
  if (!id || !isExtra(id) || !route.value || !validModelId(model.value)) return []
  try {
    return extraAgentSetup({
      agent: id, protocol: route.value.protocol, model: model.value,
      baseUrl: routeRoot(root.value, route.value.group), windows: os.value === 'windows'
    })
  } catch { return [] }
})
</script>

<style scoped>
:global(.modal-content.quick-panel) { max-width: 39rem; }
.quick { @apply flex flex-col gap-5 text-sm text-gray-800 dark:text-dark-100; }
.identity { @apply flex min-w-0 items-center gap-2; }
.identity strong { @apply font-medium; }
.quick h4 { @apply mb-2.5 flex items-center text-xs font-medium text-gray-500 dark:text-dark-300; }
.choice { @apply flex min-w-0 items-center gap-2 rounded-xl border border-gray-200 bg-white text-left transition-colors hover:border-primary-400 hover:bg-primary-50/50 focus-visible:ring-2 focus-visible:ring-primary-400 dark:border-dark-600 dark:bg-dark-800 dark:hover:border-primary-500 dark:hover:bg-primary-900/20; }
.tool { @apply gap-3 p-3.5; }
.tool strong { @apply block text-sm font-semibold; }
.tool small { @apply mt-0.5 block text-xs leading-4 text-gray-500 dark:text-dark-300; }
.brand { @apply grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-gray-100 dark:bg-dark-700; }
.arrow { @apply ml-auto shrink-0 text-gray-400; }
.agent { @apply min-h-12 px-3 py-2 text-[13px] font-medium; }
.agent :deep(svg[data-brand-icon="anthropic"]) { color: #d97757; }
.recent { @apply ml-auto shrink-0 text-[10px] text-primary-600 dark:text-primary-300; }
.connector { @apply rounded-xl border border-gray-200 bg-gray-50/60 px-4 py-2 dark:border-dark-700 dark:bg-dark-900/40; }
.field { @apply flex min-w-0 items-center gap-2 py-2 text-xs; }
.field + .field { @apply border-t border-gray-200 dark:border-dark-700; }
.field span { @apply w-16 shrink-0 text-gray-500 dark:text-dark-300; }
.copy { @apply ml-auto inline-flex shrink-0 items-center gap-1.5 rounded-md px-1 py-1 font-medium text-gray-600 hover:text-primary-600 disabled:opacity-50 dark:text-dark-200; }
.link { @apply text-xs font-medium text-primary-600 hover:underline dark:text-primary-400; }
.secondary { @apply text-xs leading-5 text-gray-500 dark:text-dark-300; }
.notice { @apply rounded-lg bg-amber-50 p-3 text-xs leading-5 text-amber-800 dark:bg-amber-900/25 dark:text-amber-300; }
@media (max-width: 480px) {
  .field { flex-wrap: wrap; }
  .field code { width: 100%; order: 3; }
  .agent { flex-wrap: wrap; }
}
</style>
