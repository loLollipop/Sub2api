import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import GroupCodexPlanDialog from '../GroupCodexPlanDialog.vue'

const { createGroupCodexPlans, getModelAllowlistCandidates, listGroupCodexSchedules } = vi.hoisted(() => ({
  createGroupCodexPlans: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  listGroupCodexSchedules: vi.fn(),
}))
vi.mock('@/api/admin/scheduledTests', () => ({ createGroupCodexPlans, listGroupCodexSchedules }))
vi.mock('@/api/admin/groups', () => ({ getModelAllowlistCandidates }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

enableAutoUnmount(afterEach)
beforeEach(() => {
  createGroupCodexPlans.mockReset()
  getModelAllowlistCandidates.mockReset().mockResolvedValue(['gpt-6.3-astra'])
  listGroupCodexSchedules.mockReset().mockResolvedValue([])
})

function openDialog() {
  return mount(GroupCodexPlanDialog, {
    props: { groupId: 43, groupName: 'Stable group' },
    global: { stubs: {
      BaseDialog: { template: '<section><slot /><slot name="footer" /></section>' },
      CodexQualityConfig: true,
      Select: {
        props: ['options', 'modelValue'],
        emits: ['update:modelValue'],
        template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>',
      },
    } },
  })
}

describe('group quality plan setup', () => {
  it('previews the eligible scope before creating anything', async () => {
    createGroupCodexPlans
      .mockResolvedValueOnce({ eligible: 3, existing: 1, created: 0, unsupported: 2, confirmation: 'preview-scope' })
      .mockResolvedValueOnce({ eligible: 3, existing: 1, created: 2, unsupported: 2 })
    const wrapper = openDialog()
    await flushPromises()
    expect(getModelAllowlistCandidates).toHaveBeenCalledWith(43)
    await wrapper.get('select[aria-label="admin.scheduledTests.model"]').setValue('gpt-6.3-astra')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="status"]').text()).toContain('qualityBatch.preview')
    expect(createGroupCodexPlans).toHaveBeenCalledTimes(1)
    expect(createGroupCodexPlans).toHaveBeenCalledWith(43, {
      model_id: 'gpt-6.3-astra',
      cron_expression: '@every 30m',
      codex_config: { mode: 'candy', effort: 'low', expected_model: '' },
      preview: true,
    })

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, expect.objectContaining({ preview: false, confirmation: 'preview-scope' }))
    expect(wrapper.get('[role="status"]').text()).toContain('qualityBatch.result')
    expect(wrapper.find('button[type="submit"]').exists()).toBe(false)
  })

  it('requires a new preview after editing the schedule', async () => {
    createGroupCodexPlans.mockResolvedValue({ eligible: 3, existing: 1, created: 0, unsupported: 0 })
    const wrapper = openDialog()
    await flushPromises()
    await wrapper.get('select[aria-label="admin.scheduledTests.model"]').setValue('gpt-6.3-astra')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('select[aria-label="admin.scheduledTests.intervalUnit"]').setValue('h')
    await wrapper.get('input[type="number"]').setValue(2)
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, expect.objectContaining({
      cron_expression: '@every 2h',
      preview: true,
    }))
  })

  it('rejects a fractional interval before preview', async () => {
    const wrapper = openDialog()
    await flushPromises()
    await wrapper.get('select[aria-label="admin.scheduledTests.model"]').setValue('gpt-6.3-astra')
    await wrapper.get('input[type="number"]').setValue('1.5')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(createGroupCodexPlans).not.toHaveBeenCalled()
  })

  it('offers an in-place interval update when all matching plans already exist', async () => {
    listGroupCodexSchedules.mockResolvedValue([{ model_id: 'gpt-6.3-astra', cron_expression: '@every 30m', plan_count: 127, candy_plan_count: 127, candy_effort: 'low' }])
    createGroupCodexPlans
      .mockResolvedValueOnce({ eligible: 127, existing: 127, created: 0, unsupported: 1, confirmation: 'create-scope' })
      .mockResolvedValueOnce({ eligible: 128, existing: 127, updatable: 127, created: 0, unsupported: 0, confirmation: 'update-scope' })
      .mockResolvedValueOnce({ eligible: 128, existing: 127, updated: 127, created: 0, unsupported: 0 })
    const wrapper = openDialog()
    await flushPromises()
    await wrapper.get('select[aria-label="admin.scheduledTests.model"]').setValue('gpt-6.3-astra')
    await wrapper.get('select[aria-label="admin.scheduledTests.intervalUnit"]').setValue('h')
    await wrapper.get('input[type="number"]').setValue(2)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()

    await wrapper.get('button.me-auto').trigger('click')
    await flushPromises()
    expect(wrapper.get('input[type="number"]').element.value).toBe('30')
    await wrapper.get('select[aria-label="admin.scheduledTests.intervalUnit"]').setValue('h')
    await wrapper.get('input[type="number"]').setValue(2)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="status"]').text()).toContain('qualityBatch.updatePreview')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, {
      model_id: 'gpt-6.3-astra', cron_expression: '@every 2h', update_existing: true, preview: true,
    })

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, {
      model_id: 'gpt-6.3-astra', cron_expression: '@every 2h', update_existing: true, preview: false, confirmation: 'update-scope',
    })
    expect(wrapper.get('[role="status"]').text()).toContain('qualityBatch.updateResult')
  })

  it('reopens the editor with the saved model and two-hour interval', async () => {
    listGroupCodexSchedules.mockResolvedValue([{ model_id: 'stored-model', cron_expression: '@every 2h', plan_count: 127, candy_plan_count: 127, candy_effort: 'medium' }])
    const wrapper = openDialog()
    await wrapper.get('input[value="update"]').setValue(true)
    await flushPromises()
    expect(listGroupCodexSchedules).toHaveBeenCalledWith(43, expect.any(AbortSignal))
    expect(wrapper.get('select[aria-label="admin.scheduledTests.model"]').element.value).toBe('stored-model')
    expect(wrapper.get('input[type="number"]').element.value).toBe('2')
    expect(wrapper.get('select[aria-label="admin.scheduledTests.intervalUnit"]').element.value).toBe('h')
    expect(wrapper.text()).toContain('qualityBatch.currentSchedule')
    expect(wrapper.text()).toContain('qualityBatch.currentEffort')
    expect(wrapper.get('select[aria-label="admin.scheduledTests.codexEffort"]').element.value).toBe('')
    expect(createGroupCodexPlans).not.toHaveBeenCalled()
  })

  it('leaves mixed and legacy schedules empty until a new interval is entered', async () => {
    listGroupCodexSchedules.mockResolvedValue([
      { model_id: 'mixed', cron_expression: '@every 2h', plan_count: 12, candy_plan_count: 12, candy_effort: 'medium' },
      { model_id: 'mixed', cron_expression: '@every 30m', plan_count: 5, candy_plan_count: 5, candy_effort: 'low' },
      { model_id: 'legacy', cron_expression: '35 9 * * *', plan_count: 1, candy_plan_count: 0 },
      { model_id: 'fixed', cron_expression: '@every 5h', plan_count: 1, candy_plan_count: 1, candy_effort: 'low' },
    ])
    const wrapper = openDialog()
    await wrapper.get('input[value="update"]').setValue(true)
    await flushPromises()
    const model = wrapper.get('select[aria-label="admin.scheduledTests.model"]')
    await model.setValue('mixed')
    expect(wrapper.text()).toContain('qualityBatch.mixedSchedules')
    expect(wrapper.get('input[type="number"]').element.value).toBe('')
    expect(wrapper.text()).toContain('qualityBatch.mixedEffort')
    await model.setValue('fixed')
    expect(wrapper.get('input[type="number"]').element.value).toBe('5')
    await model.setValue('legacy')
    expect(wrapper.get('input[type="number"]').element.value).toBe('')
    expect(wrapper.get('select[aria-label="admin.scheduledTests.codexEffort"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })

  it('changes reasoning effort independently and requires a fresh preview when it changes', async () => {
    listGroupCodexSchedules.mockResolvedValue([
      { model_id: 'stored-model', cron_expression: '@every 2h', plan_count: 3, candy_plan_count: 2, candy_effort: 'low' },
    ])
    createGroupCodexPlans
      .mockResolvedValueOnce({ eligible: 3, existing: 3, created: 0, updatable: 2, effort_updatable: 2, effort_skipped: 1, confirmation: 'first-effort' })
      .mockResolvedValueOnce({ eligible: 3, existing: 3, created: 0, updatable: 2, effort_updatable: 2, effort_skipped: 1, confirmation: 'new-effort' })
      .mockResolvedValueOnce({ eligible: 3, existing: 3, created: 0, updated: 2 })
    const wrapper = openDialog()
    await wrapper.get('input[value="update"]').setValue(true)
    await flushPromises()
    const effort = wrapper.get('select[aria-label="admin.scheduledTests.codexEffort"]')
    await effort.setValue('high')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, {
      model_id: 'stored-model', cron_expression: '', update_existing: true, effort: 'high', preview: true,
    })
    expect(wrapper.text()).toContain('qualityBatch.effortSkipped')

    await effort.setValue('xhigh')
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, {
      model_id: 'stored-model', cron_expression: '', update_existing: true, effort: 'xhigh', preview: false, confirmation: 'new-effort',
    })
    expect(wrapper.get('[role="status"]').text()).toContain('qualityBatch.updateResult')
  })

  it('requires another preview after the confirmed scope changes on the server', async () => {
    createGroupCodexPlans
      .mockResolvedValueOnce({ eligible: 1, existing: 0, created: 0, unsupported: 0, confirmation: 'old-scope' })
      .mockRejectedValueOnce({ status: 409, reason: 'GROUP_CODEX_PREVIEW_CHANGED' })
      .mockResolvedValueOnce({ eligible: 1, existing: 0, created: 0, unsupported: 0, confirmation: 'new-scope' })
    const wrapper = openDialog()
    await flushPromises()
    await wrapper.get('select[aria-label="admin.scheduledTests.model"]').setValue('gpt-6.3-astra')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('qualityBatch.scopeChanged')
    expect(wrapper.get('button[type="submit"]').text()).toContain('qualityBatch.previewButton')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createGroupCodexPlans).toHaveBeenLastCalledWith(43, expect.objectContaining({ preview: true }))
  })
})
