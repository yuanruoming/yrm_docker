<script setup>
// A published port: a link to its page, or the same tag with a database icon when there is none.
import Icon from '../Icon.vue'

defineProps({
  label: { type: String, required: true },
  href: { type: String, default: '' },
  db: Boolean,
})
</script>

<template>
  <a v-if="href" class="port" :href="href" target="_blank" rel="noopener">{{ label }}<Icon name="link" :size="10" /></a>
  <span v-else-if="db" class="port" title="Database port, not a web page">{{ label }}<Icon name="database" :size="10" /></span>
  <span v-else class="port muted">{{ label }}</span>
</template>
