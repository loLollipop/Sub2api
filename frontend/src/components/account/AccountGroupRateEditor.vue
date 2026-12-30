<template>
  <section
    v-if="groups.length"
    class="rounded-xl border border-gray-200 dark:border-dark-600"
    data-testid="account-group-rates"
  >
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-t-xl bg-gray-50 px-4 py-3 dark:bg-dark-700/60">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-gray-100">{{ t('admin.accounts.groupRates.title') }}</h3>
      <span class="text-xs text-gray-600 dark:text-gray-300">
        {{ t('admin.accounts.groupRates.cost') }}
        <strong class="ml-1 font-mono tabular-nums">{{ validCost ? formatMultiplier(cost) + '×' : '—' }}</strong>
      </span>
    </div>
    <div class="max-h-72 divide-y divide-gray-100 overflow-y-auto dark:divide-dark-600">
      <div
        v-for="{ group, draft, preview, count, target, suggestion, matches } in rows"
        :key="group.id"
        class="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3"
        :data-testid="`group-rate-row-${group.id}`"
      >
        <div class="min-w-32 flex-1">
          <div class="break-words text-sm font-medium text-gray-900 dark:text-gray-100">
            {{ group.name }} <span class="text-xs font-normal text-gray-400">#{{ group.id }}</span>
          </div>
          <p v-if="count && count > 1" class="mt-0.5 text-xs text-amber-700 dark:text-amber-300">{{ t('admin.accounts.groupRates.shared', { count }) }}</p>
          <div v-if="preview" class="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs tabular-nums" :class="preview.limit !== null ? 'text-amber-700 dark:text-amber-300' : 'text-gray-500 dark:text-gray-400'">
            <span :class="preview.loss ? 'font-medium text-red-600 dark:text-red-400' : ''">
              {{ t('admin.accounts.groupRates.margin', { value: preview.margin }) }}
            </span>
            <span v-if="preview.loss" class="font-medium text-red-600 dark:text-red-400">{{ t('admin.accounts.groupRates.loss') }}</span>
            <span v-if="preview.limit !== null">{{ t('admin.accounts.groupRates.overLimit', { value: formatMultiplier(preview.limit) }) }}</span>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span v-if="draft || group.status !== 'active'" class="font-mono text-sm tabular-nums text-gray-500" :class="{ 'line-through': draft }">{{ formatMultiplier(group.rate_multiplier) }}×</span>
          <label v-if="group.status === 'active'" class="inline-flex items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.groupRates.price') }}
            <input
              type="text" inputmode="decimal" autocomplete="off"
              class="input w-28 py-1.5 text-right font-mono tabular-nums"
              :data-testid="`group-rate-input-${group.id}`"
              :aria-label="t('admin.accounts.groupRates.input', { name: group.name })"
              :value="draft?.value ?? group.rate_multiplier"
              :disabled="disabled"
              @input="edit(group, ($event.target as HTMLInputElement).value)"
            />
            ×
          </label>
          <button
            v-if="draft"
            type="button"
            :disabled="disabled"
            :data-testid="`group-rate-toggle-${group.id}`"
            class="rounded px-2 py-1.5 text-xs font-medium text-primary-600 hover:bg-primary-50 disabled:opacity-50 dark:text-primary-400 dark:hover:bg-primary-900/30"
            @click="undo(group.id)"
          >
            {{ t('admin.accounts.groupRates.undo') }}
          </button>
          <span v-else-if="group.status !== 'active'" class="text-xs text-gray-400">{{ t('admin.accounts.groupRates.inactive') }}</span>
        </div>
        <div
          v-if="group.status === 'active' && validCost && cost > 0"
          class="flex w-full flex-wrap items-center gap-x-4 gap-y-2 text-xs text-gray-600 dark:text-gray-300"
        >
          <label class="inline-flex items-center gap-1.5">
            {{ t('admin.accounts.groupRates.target') }}
            <input
              type="text" inputmode="decimal" autocomplete="off"
              class="input w-20 py-1 text-right font-mono tabular-nums"
              :value="target"
              :disabled="disabled"
              :aria-label="t('admin.accounts.groupRates.targetInput', { name: group.name })"
              :aria-invalid="!validMarginTarget(target)"
              :data-testid="`group-target-${group.id}`"
              @input="targets[targetKey(group.id)] = ($event.target as HTMLInputElement).value"
              @change="persistTarget(group.id, ($event.target as HTMLInputElement).value)"
              @keydown.enter.prevent
            />
            %
          </label>
          <template v-if="suggestion !== null">
            <span class="inline-flex items-baseline gap-1.5" :data-testid="`group-suggestion-${group.id}`">
              {{ t('admin.accounts.groupRates.suggested') }}
              <strong class="font-mono text-sm tabular-nums text-gray-900 dark:text-gray-100">{{ formatMultiplier(suggestion) }}×</strong>
            </span>
            <button
              type="button"
              class="rounded-md bg-primary-50 px-2.5 py-1.5 font-medium text-primary-700 hover:bg-primary-100 disabled:cursor-default disabled:bg-transparent disabled:text-gray-400 dark:bg-primary-900/30 dark:text-primary-300 dark:hover:bg-primary-900/50"
              :disabled="disabled || matches"
              :aria-label="t('admin.accounts.groupRates.applyFor', { name: group.name, value: formatMultiplier(suggestion) })"
              :data-testid="`group-apply-${group.id}`"
              @click="edit(group, String(suggestion), cost)"
            >
              {{ t(matches ? 'admin.accounts.groupRates.matches' : 'admin.accounts.groupRates.apply') }}
            </button>
          </template>
          <span v-else class="text-amber-700 dark:text-amber-300" role="status">
            {{ t(validMarginTarget(target) ? 'admin.accounts.groupRates.unavailable' : 'admin.accounts.groupRates.targetInvalid') }}
          </span>
        </div>
        <p v-if="draft?.suggestedCost != null && draft.suggestedCost !== cost" class="w-full text-xs text-amber-700 dark:text-amber-300" role="alert">
          {{ t('admin.accounts.groupRates.costChanged') }}
        </p>
        <p v-if="draft && !isGroupRateValid(draft.value)" class="w-full text-xs text-red-600 dark:text-red-400" role="alert">
          {{ t('admin.accounts.groupRates.invalid') }}
        </p>
      </div>
    </div>
    <p class="border-t border-gray-100 px-4 py-2 text-xs leading-5 text-gray-500 dark:border-dark-600 dark:text-gray-400">
      {{ t('admin.accounts.groupRates.hint') }}
      <span v-if="validCost && cost > 0">{{ t('admin.accounts.groupRates.targetHint') }}</span>
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useI18n } from 'vue-i18n'
import type { Group, AdminGroup } from '@/types'
import { formatMultiplier } from '@/utils/formatters'
import { groupRatePreview, isGroupRateValid, suggestedGroupRate, validMarginTarget, type GroupRateDrafts } from './accountGroupRates'

const props = defineProps<{
  groups: Group[]
  cost: number
  modelValue: GroupRateDrafts
  disabled: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [drafts: GroupRateDrafts] }>()
const { t } = useI18n()
const auth = useAuthStore()
const targets = reactive<Record<string, string>>({})
const targetKey = (id: number) => `sub2api:margin-target:${auth.user?.id ?? 'admin'}:${id}`

function targetFor(id: number): string {
  const key = targetKey(id)
  if (targets[key] !== undefined) return targets[key]
  try {
    const saved = localStorage.getItem(key)
    if (saved !== null && validMarginTarget(saved)) return saved
  } catch {
    // The calculator also works when storage is blocked.
  }
  return '40'
}

function persistTarget(id: number, raw: string) {
  const key = targetKey(id)
  if (!validMarginTarget(raw)) return
  try {
    localStorage.setItem(key, raw)
  } catch {
    // Keep the current edit in memory.
  }
}

const validCost = computed(() => Number.isFinite(props.cost) && props.cost >= 0)
const rows = computed(() => props.groups.map(group => {
  const draft = props.modelValue[group.id]
  const price = draft ? (isGroupRateValid(draft.value) ? Number(draft.value) : NaN) : group.rate_multiplier
  const count = (group as AdminGroup).account_count
  const target = targetFor(group.id)
  const suggestion = suggestedGroupRate(props.cost, target)
  const matches = suggestion === price && (draft?.suggestedCost == null || draft.suggestedCost === props.cost)
  return { group, draft, count, target, suggestion, matches, preview: groupRatePreview(group, price, props.cost) }
}))

function edit(group: Group, value: string, suggestedCost?: number) {
  const previous = props.modelValue[group.id]?.previous ?? group.rate_multiplier
  if (value === String(previous)) return undo(group.id)
  emit('update:modelValue', { ...props.modelValue, [group.id]: { previous, value, suggestedCost } })
}

function undo(id: number) {
  const next = { ...props.modelValue }
  delete next[id]
  emit('update:modelValue', next)
}
</script>
