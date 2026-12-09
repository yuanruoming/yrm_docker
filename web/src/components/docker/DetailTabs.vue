<script setup>
// Tab switcher of a detail view; sits at the left of each tab's toolbar row.
defineProps({ tabs: { type: Array, required: true } })
const model = defineModel({ type: String, required: true })
</script>

<template>
  <div class="seg dt-tabs">
    <button v-for="t in tabs" :key="t.key" :class="{ on: model === t.key }" @click="model = t.key">{{ t.label }}</button>
  </div>
</template>
