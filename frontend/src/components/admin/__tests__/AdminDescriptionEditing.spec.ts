import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ErrorPassthroughRulesModal from '../ErrorPassthroughRulesModal.vue'
import TLSFingerprintProfilesModal from '../TLSFingerprintProfilesModal.vue'

const { rules, profiles } = vi.hoisted(() => ({
  rules: { list: vi.fn(), update: vi.fn() },
  profiles: { list: vi.fn(), update: vi.fn() },
}))
vi.mock('@/api/admin', () => ({
  adminAPI: { errorPassthrough: rules, tlsFingerprintProfiles: profiles },
}))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }),
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

describe('admin description editing', () => {
  it.each([
    {
      component: ErrorPassthroughRulesModal,
      api: rules,
      label: 'admin.errorPassthrough',
      entry: { id: 7, name: 'Rule', enabled: true, error_codes: [429], keywords: [], platforms: [] },
    },
    {
      component: TLSFingerprintProfilesModal,
      api: profiles,
      label: 'admin.tlsFingerprintProfiles',
      entry: { id: 7, name: 'Profile', enable_grease: false },
    },
  ])('clears the description when saving $label', async ({ component, api, label, entry }) => {
    api.list.mockResolvedValue([{ ...entry, description: 'Old description' }])
    const wrapper = mount(component, {
      props: { show: false },
      global: { stubs: {
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' },
        ConfirmDialog: true,
        Icon: true,
      } },
    })
    try {
      await wrapper.setProps({ show: true })
      await flushPromises()
      await wrapper.get('button[title="common.edit"]').trigger('click')
      await wrapper.get(`input[placeholder="${label}.form.descriptionPlaceholder"]`).setValue('  ')
      await wrapper.get('form').trigger('submit')
      await flushPromises()

      expect(api.update).toHaveBeenCalledWith(7, expect.objectContaining({ description: '' }))
    } finally {
      wrapper.unmount()
    }
  })
})
