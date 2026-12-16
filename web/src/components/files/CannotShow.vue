<script setup>
import Icon from '../Icon.vue'
import { download } from './useFiles'

defineProps({ item: { type: Object, required: true }, icon: { type: String, required: true }, text: { type: String, required: true } })
</script>

<template>
  <div class="cs">
    <Icon :name="icon" :size="40" :stroke="1.4" />
    <p>{{ text }}</p>
    <div class="cs-actions">
      <slot />
      <button class="btn" @click="download([item])"><Icon name="pull" :size="14" /><span>Download</span></button>
    </div>
  </div>
</template>

<style scoped>
.cs { display: flex; flex-direction: column; align-items: center; gap: 14px; max-width: 440px; padding: 0 20px; color: var(--c-text-2); font-size: var(--fs-md); line-height: 1.5; text-align: center; }
.cs-actions { display: flex; gap: 8px; }
</style>
