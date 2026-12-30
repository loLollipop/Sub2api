<template>
  <Teleport :to="target || 'body'" :disabled="!target">
    <slot />
  </Teleport>
</template>

<script setup lang="ts">
import { inject } from 'vue'
import { headerActionsKey } from './headerActionsTarget'

// Without a table heading (e.g. an embedded toolbar), leave the controls in place.
const target = inject(headerActionsKey, null)
</script>
