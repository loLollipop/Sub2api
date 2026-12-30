import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import TablePageLayout from '../TablePageLayout.vue'
import HeaderActions from '../HeaderActions.vue'

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../TablePageLayout.vue')
const componentSource = readFileSync(componentPath, 'utf8')

describe('TablePageLayout responsive table scrolling', () => {
  it('does not disable the table horizontal scroll container in mobile mode', () => {
    const tableWrapperBlocks = Array.from(
      componentSource.matchAll(/([^{}]*:deep\(\.table-wrapper\)[^{}]*)\{([^{}]*)\}/g)
    )

    expect(tableWrapperBlocks.length).toBeGreaterThan(0)

    const baseBlock = tableWrapperBlocks.find(([selector]) => !selector.includes('.mobile-mode'))
    const mobileBlocks = tableWrapperBlocks.filter(([selector]) => selector.includes('.mobile-mode'))

    expect(baseBlock?.[2]).toContain('overflow-x-auto')
    expect(mobileBlocks.every(([, , declarations]) => !declarations.includes('overflow-visible'))).toBe(
      true
    )
  })
})

describe('TablePageLayout primary actions', () => {
  it('keeps each action with its own table and leaves other filters in place', async () => {
    const onCreate = vi.fn()
    const wrapper = mount(defineComponent({
      components: { TablePageLayout, HeaderActions },
      setup: () => ({ onCreate }),
      template: `
        <div>
          <TablePageLayout v-for="label in ['accounts', 'users']" :key="label">
            <template #header><h1>{{ label }}</h1></template>
            <template #filters>
              <input :aria-label="label" />
              <HeaderActions><button @click="onCreate(label)">new {{ label }}</button></HeaderActions>
            </template>
          </TablePageLayout>
        </div>
      `
    }))
    await nextTick()
    const tables = wrapper.findAll('.table-page-layout')
    expect(tables.map(table => table.get('.layout-heading button').text())).toEqual(['new accounts', 'new users'])
    expect(wrapper.findAll('.layout-filters input')).toHaveLength(2)
    expect(wrapper.findAll('button')).toHaveLength(2)
    await tables[1].get('button').trigger('click')
    expect(onCreate).toHaveBeenCalledOnce()
    expect(onCreate).toHaveBeenCalledWith('users')
    wrapper.unmount()
  })

  it('renders inline without a heading', async () => {
    const wrapper = mount(defineComponent({
      components: { TablePageLayout, HeaderActions },
      template: '<TablePageLayout><template #filters><HeaderActions><button>Create</button></HeaderActions></template></TablePageLayout>'
    }))
    await nextTick()
    expect(wrapper.get('.layout-filters button').text()).toBe('Create')
    wrapper.unmount()
  })
})
