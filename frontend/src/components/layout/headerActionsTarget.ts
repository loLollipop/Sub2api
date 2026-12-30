import type { InjectionKey, ShallowRef } from 'vue'

export const headerActionsKey: InjectionKey<ShallowRef<HTMLElement | null>> = Symbol('tableHeaderActions')

// Local to each mounted console. Public and mobile layouts keep headings inline.
export const panelTargetsKey: InjectionKey<{
  title: ShallowRef<HTMLElement | null>
  actions: ShallowRef<HTMLElement | null>
}> = Symbol('consolePanelTargets')
