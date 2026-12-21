<template>
  <div
    v-if="enabled && groupId"
    class="channel-signal-quality-history mt-3 border-t border-white/70 pt-3 dark:border-dark-700/60"
    data-testid="channel-quality-history"
  >
    <div class="channel-signal-timeline__legend mb-1.5 flex items-center justify-between text-[10px] font-semibold uppercase tracking-widest text-gray-400">
      <span>{{ t('monitorCommon.qualityHistoryTitle', { n: visibleEvents.length }) }}</span>
      <span v-if="degradedCount" class="tabular-nums text-red-500/90 dark:text-red-400/90">
        {{ t('monitorCommon.qualityHistoryDegradedCount', { n: degradedCount }) }}
      </span>
    </div>

    <div v-if="loading && !events.length" class="pb-1 text-[10px] text-gray-400">{{ t('monitorCommon.qualityHistoryLoading') }}</div>
    <div v-else-if="loadFailed" class="pb-1 text-[10px] text-red-500/90 dark:text-red-400/90">{{ t('monitorCommon.qualityHistoryFailed') }}</div>
    <div v-else-if="!events.length" class="pb-1 text-[10px] text-gray-400">{{ t('monitorCommon.qualityHistoryEmpty') }}</div>

    <div ref="strip" class="quality-history-strip" :style="{ '--history-columns': columns }" @mouseleave="clearHover">
      <button
        v-for="event in visibleEvents"
        :key="event.id"
        type="button"
        class="quality-history-chip"
        :class="[event.status === 'degraded' ? 'is-degraded' : 'is-pass', { 'is-active': hoveredId === event.id }]"
        :data-testid="`quality-history-chip-${event.id}`"
        :aria-label="chipLabel(event)"
        @mouseenter="hoverEvent(event, $event)"
        @focus="hoverEvent(event, $event)"
        @click="hoverEvent(event, $event)"
        @blur="clearHover"
        @keydown.esc.stop="clearHover"
      >
        <Icon
          :name="event.status === 'degraded' ? 'xCircle' : 'checkCircleSimple'"
          size="md"
          :stroke-width="2"
          aria-hidden="true"
        />
      </button>
      <span v-for="slot in emptySlots" :key="`empty-${slot}`" class="quality-history-slot" aria-hidden="true">
        <span class="quality-history-dot" />
      </span>
    </div>

    <Teleport to="body">
      <Transition name="v3-timeline-tooltip">
        <div
          v-if="hoveredEvent"
          class="quality-history-popover"
          :style="popoverStyle"
          role="tooltip"
          data-testid="quality-history-popover"
        >
          <div class="quality-history-popover__head">
            <span
              class="font-semibold"
              :class="hoveredEvent.status === 'degraded' ? 'text-red-400' : 'text-emerald-400'"
            >
              {{ hoveredEvent.status === 'degraded' ? t('monitorCommon.qualityHistoryDegraded') : t('monitorCommon.qualityHistoryPass') }}
            </span>
            <span class="font-mono text-amber-300/90" data-testid="quality-history-event-id">#{{ hoveredEvent.id }}</span>
            <span>{{ t(hoveredEvent.quality_provider === 'codex_candy' ? 'monitorCommon.qualityCodexCandy' : hoveredEvent.quality_provider === 'chanshui' ? 'monitorCommon.qualityChanshui' : 'monitorCommon.qualityPelican') }}</span>
            <span class="text-gray-300">{{ formatFullTime(hoveredEvent.created_at) }}</span>
            <span v-if="hoveredEvent.model_id && !['chanshui', 'codex_candy'].includes(hoveredEvent.quality_provider || '')" class="truncate font-mono text-gray-400">{{ hoveredEvent.model_id }}</span>
          </div>
          <div
            v-if="hoveredEvent.status === 'degraded' && hoveredEvent.error_message"
            class="quality-history-popover__reason"
          >
            {{ hoveredEvent.error_message }}
          </div>
          <div v-if="['chanshui', 'codex_candy'].includes(hoveredEvent.quality_provider || '')" class="space-y-2 p-3 text-xs text-gray-200" data-testid="quality-audit-summary">
            <div>{{ t(hoveredEvent.quality_provider === 'codex_candy' ? 'monitorCommon.qualityCandyScore' : 'monitorCommon.qualityAuditTotal') }}: {{ hoveredEvent.audit_summary?.score ?? '—' }} / 100</div>
            <div class="break-all" data-testid="quality-tested-model">{{ t('monitorCommon.qualityAuditTestedModel') }}：{{ hoveredEvent.model_id || '—' }}</div>
            <div class="break-all" data-testid="quality-actual-model">{{ t(hoveredEvent.quality_provider === 'codex_candy' ? 'monitorCommon.qualityAuditCandidate' : 'monitorCommon.qualityAuditActualModel') }}：{{ hoveredEvent.audit_summary?.candidate_model || '—' }}</div>
            <div v-for="section in (hoveredEvent.audit_summary?.sections || []).filter(section => section.name !== 'fingerprint')" :key="section.name" class="flex justify-between gap-3">
              <span>{{ t(`monitorCommon.qualitySections.${section.name}`) }}</span>
              <span class="min-w-0 break-all text-right">
                {{ section.status || '—' }}
                <template v-if="section.score != null"> · {{ section.score }}</template>
              </span>
            </div>
          </div>
          <div v-else class="quality-history-popover__viewport">
            <div v-if="artworkState === 'loading'" class="grid h-full place-items-center text-[10px] text-gray-400">
              {{ t('monitorCommon.qualityArtworkLoading') }}
            </div>
            <div v-else-if="artworkState === 'failed'" class="grid h-full place-items-center text-[10px] text-red-300">
              {{ t('monitorCommon.qualityArtworkFailed') }}
            </div>
            <iframe
              v-else-if="artworkState === 'ready' && artworkHtml"
              class="quality-history-popover__frame"
              :srcdoc="artworkHtml"
              sandbox="allow-scripts"
              title="quality-check artwork"
              data-testid="quality-history-artwork"
            />
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useElementSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getQualityArtwork, getQualityEvents, type MonitorQualityEvent } from '@/api/channelMonitorV2'

const props = withDefaults(defineProps<{
  groupId?: number
  enabled?: boolean
}>(), {
  groupId: undefined,
  enabled: false,
})

const { t, locale } = useI18n()
const events = ref<MonitorQualityEvent[]>([])
const loading = ref(false)
const loadFailed = ref(false)
const historyLimit = 30
const historyRows = 3
const slotWidth = 28
const strip = ref<HTMLElement | null>(null)
const { width } = useElementSize(strip)
const maxColumns = historyLimit / historyRows
const columns = computed(() => width.value ? Math.min(maxColumns, Math.max(1, Math.floor(width.value / slotWidth))) : maxColumns)
const capacity = computed(() => columns.value * historyRows)
const visibleEvents = computed(() => events.value.slice(-capacity.value))
const emptySlots = computed(() => capacity.value - visibleEvents.value.length)
const hoveredId = ref<number | null>(null)
const popoverPosition = ref({ left: 0, top: 0, x: '-50%' })
const artworkHtml = ref('')
const artworkState = ref<'idle' | 'loading' | 'ready' | 'failed'>('idle')

const artworkCache = new Map<number, string>()
let artworkAbort: AbortController | null = null
let popoverAnchor: HTMLElement | null = null

const hoveredEvent = computed(() => visibleEvents.value.find(event => event.id === hoveredId.value))
const degradedCount = computed(() => visibleEvents.value.filter((event) => event.status === 'degraded').length)
let loadGeneration = 0

async function load() {
  const generation = ++loadGeneration
  const groupId = props.groupId
  if (!props.enabled || !groupId) return
  loading.value = true
  loadFailed.value = false
  try {
    const list = await getQualityEvents(groupId, historyLimit)
    if (generation !== loadGeneration) return
    // Match the timeline's PAST → NOW direction, regardless of API ordering.
    events.value = Array.isArray(list)
      ? [...list].sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at) || a.id - b.id)
      : []
  } catch {
    if (generation !== loadGeneration) return
    loadFailed.value = true
  } finally {
    if (generation === loadGeneration) loading.value = false
  }
}

watch([() => props.groupId, () => props.enabled], () => {
  events.value = []
  loading.value = false
  loadFailed.value = false
  clearHover()
  artworkCache.clear()
  void load()
}, { immediate: true })
watch(width, clearHover)
watch(visibleEvents, () => {
  if (!popoverAnchor) return
  if (!hoveredEvent.value) {
    clearHover()
    return
  }
  positionPopover(popoverAnchor)
}, { flush: 'post' })

const fullTimeFormatter = computed(() => new Intl.DateTimeFormat(locale.value || undefined, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }))

function formatFullTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return fullTimeFormatter.value.format(date)
}

function chipLabel(event: MonitorQualityEvent) {
  const status = event.status === 'degraded' ? t('monitorCommon.qualityHistoryDegraded') : t('monitorCommon.qualityHistoryPass')
  return `#${event.id} · ${formatFullTime(event.created_at)} · ${status}`
}

function positionPopover(target: HTMLElement) {
  const rect = target.getBoundingClientRect()
  const viewportGutter = 16
  const maxWidth = Math.min(360, window.innerWidth - viewportGutter * 2)
  const center = rect.left + rect.width / 2
  if (center + maxWidth / 2 > window.innerWidth - viewportGutter) {
    popoverPosition.value = { left: window.innerWidth - viewportGutter, top: rect.top - 8, x: '-100%' }
  } else if (center - maxWidth / 2 < viewportGutter) {
    popoverPosition.value = { left: viewportGutter, top: rect.top - 8, x: '0%' }
  } else {
    popoverPosition.value = { left: center, top: rect.top - 8, x: '-50%' }
  }
}

function hoverEvent(event: MonitorQualityEvent, interaction: Event) {
  if (interaction.currentTarget instanceof HTMLElement) {
    popoverAnchor = interaction.currentTarget
    positionPopover(popoverAnchor)
  }
  if (hoveredId.value === event.id) return
  hoveredId.value = event.id
  void loadArtwork(event)
}

function clearHover() {
  hoveredId.value = null
  popoverAnchor = null
  artworkAbort?.abort()
  artworkAbort = null
  artworkState.value = 'idle'
  artworkHtml.value = ''
}

async function loadArtwork(event: MonitorQualityEvent) {
  if (event.quality_provider === 'chanshui' || event.quality_provider === 'codex_candy') {
    artworkAbort?.abort()
    artworkAbort = null
    artworkState.value = 'idle'
    artworkHtml.value = ''
    return
  }
  if (!props.groupId) return
  const cached = artworkCache.get(event.id)
  if (cached !== undefined) {
    artworkHtml.value = cached
    artworkState.value = cached ? 'ready' : 'failed'
    return
  }
  artworkAbort?.abort()
  const controller = new AbortController()
  artworkAbort = controller
  artworkState.value = 'loading'
  artworkHtml.value = ''
  try {
    const html = await getQualityArtwork(props.groupId, event.id, controller.signal)
    if (artworkAbort !== controller) return
    artworkCache.set(event.id, html)
    if (artworkCache.size > historyLimit) artworkCache.delete(artworkCache.keys().next().value!)
    artworkHtml.value = html
    artworkState.value = html ? 'ready' : 'failed'
  } catch (error) {
    const name = (error as { name?: string } | null)?.name
    if (name === 'CanceledError' || name === 'AbortError') return
    if (artworkAbort !== controller) return
    artworkState.value = 'failed'
  }
}

let refreshTimer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  refreshTimer = setInterval(() => {
    if (props.enabled && !loading.value && document.visibilityState !== 'hidden') void load()
  }, 60000)
})
onBeforeUnmount(() => {
  loadGeneration++
  if (refreshTimer) clearInterval(refreshTimer)
  artworkAbort?.abort()
})

const popoverStyle = computed(() => ({
  '--tooltip-left': `${popoverPosition.value.left}px`,
  '--tooltip-top': `${popoverPosition.value.top}px`,
  '--tooltip-x': popoverPosition.value.x,
}))
</script>

<style scoped>
.quality-history-strip {
  display: grid;
  grid-template-columns: repeat(var(--history-columns), minmax(0, 1fr));
}

.quality-history-chip,
.quality-history-slot {
  display: grid;
  min-width: 0;
  height: 24px;
  place-items: center;
}

.quality-history-chip {
  border-radius: 6px;
  cursor: pointer;
}

.quality-history-dot {
  width: 12px;
  height: 12px;
  border-radius: 999px;
  background: rgb(148 163 184 / 0.3);
}

.quality-history-chip.is-pass {
  color: rgb(5 150 105);
}

.quality-history-chip.is-degraded {
  color: rgb(220 68 68);
}

.dark .quality-history-chip.is-pass {
  color: rgb(52 211 153);
}

.dark .quality-history-chip.is-degraded {
  color: rgb(248 113 113);
}

.quality-history-chip:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: -2px;
}

.quality-history-chip.is-active {
  background: rgb(148 163 184 / 0.15);
}

.quality-history-popover {
  position: fixed;
  left: var(--tooltip-left, 50%);
  top: var(--tooltip-top, 0px);
  z-index: 50;
  width: max-content;
  max-width: min(360px, calc(100vw - 32px));
  transform: translateX(var(--tooltip-x, -50%)) translateY(-100%);
  border: 1px solid rgb(255 255 255 / 0.14);
  border-radius: 10px;
  background: rgb(15 23 42 / 0.96);
  padding: 8px 10px;
  color: rgb(248 250 252);
  box-shadow: 0 14px 30px rgb(15 23 42 / 0.35);
  pointer-events: none;
}

.quality-history-popover__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px;
  font-size: 10px;
  line-height: 1.4;
  white-space: nowrap;
}

.quality-history-popover__reason {
  margin-top: 4px;
  max-width: 320px;
  font-size: 10px;
  line-height: 1.45;
  color: rgb(252 165 165);
}

.quality-history-popover__viewport {
  position: relative;
  width: min(320px, calc(100vw - 54px));
  height: 213px;
  margin-top: 6px;
  overflow: hidden;
  border-radius: 8px;
  background: #fff;
}

.quality-history-popover__frame {
  width: 960px;
  height: 640px;
  border: 0;
  background: #fff;
  transform: scale(0.33333);
  transform-origin: top left;
}
</style>
